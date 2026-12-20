package catalog

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/se0wtf/filescan/internal/library"
	"github.com/se0wtf/filescan/internal/scanner"
)

func TestScanWriteTimeout(t *testing.T) {
	for _, phase := range []string{"checkpoint", "publication"} {
		t.Run(phase, func(t *testing.T) {
			ctx := t.Context()
			path := filepath.Join(t.TempDir(), "catalog.db")
			root, err := library.Inspect(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			open := func() *Store {
				s, err := Open(path, nil)
				if err != nil {
					t.Fatal(err)
				}
				s.db.SetMaxOpenConns(1)
				return s
			}
			s := open()
			defer func() { s.Close() }()
			l, err := s.Register(ctx, library.Library{Name: "drive", Kind: "external", Root: root})
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			j, err := s.Start(ctx, l, scanner.Scope{Mode: "full", Workers: 1}, dir, true)
			if err != nil {
				t.Fatal(err)
			}
			j.WaitForWrites(nil)
			if j.writeBudget != 120*time.Second {
				t.Fatal(j.writeBudget)
			}
			j.writeBudget = 100 * time.Millisecond
			for _, name := range []string{"changed", "stable"} {
				if err = os.WriteFile(filepath.Join(root.Path, name), []byte("original"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			run := func() scanner.Summary {
				totals, err := scanner.Run(ctx, l, j.Scope, j.Lookup, &scanner.Progress{}, j.Stage)
				if err != nil {
					t.Fatal(err)
				}
				if err = j.Flush(); err != nil {
					t.Fatal(err)
				}
				return totals
			}
			totals := run()
			other, err := connect(path, "rw")
			if err != nil {
				t.Fatal(err)
			}
			defer other.Close()
			lock, err := other.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer lock.Rollback()
			start := time.Now()
			if phase == "checkpoint" {
				j.lastFlush = time.Time{}
				err = j.Stage(scanner.Record{Type: "excluded", Path: "pending"})
			} else {
				_, err = j.Finalize(ctx, totals, 10, false)
			}
			elapsed := time.Since(start)
			if err == nil || !strings.Contains(err.Error(), "filescan resume "+j.ID) || elapsed < j.writeBudget || elapsed > time.Second {
				t.Fatalf("after %v: %v", elapsed, err)
			}
			if err = lock.Rollback(); err != nil {
				t.Fatal(err)
			}
			var timeout, staged, snapshots, queued int
			if err = s.db.QueryRow("PRAGMA busy_timeout").Scan(&timeout); err != nil || timeout != 5000 {
				t.Fatal(timeout, err)
			}
			if err = s.db.QueryRow("SELECT (SELECT count(*) FROM staged),(SELECT count(*) FROM snapshots),(SELECT count(*) FROM outbox)").Scan(&staged, &snapshots, &queued); err != nil || staged != 2 || snapshots != 0 || queued != 0 {
				t.Fatal(staged, snapshots, queued, err)
			}
			if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
				t.Fatal(files, err)
			}
			if err = s.Close(); err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(root.Path, "changed"), []byte("edited"), 0600); err != nil {
				t.Fatal(err)
			}
			s = open()
			j, err = s.Resume(ctx, j.ID, -1, -1)
			if err != nil {
				t.Fatal(err)
			}
			j.WaitForWrites(nil)
			totals = run()
			if totals.Files != 2 || totals.BytesRead != 6 {
				t.Fatal(totals)
			}
			if _, err = j.Finalize(ctx, totals, 10, false); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestScanWriteNonBusyFailure(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.db.SetMaxOpenConns(1)
	if _, err = s.db.Exec("PRAGMA query_only=ON"); err != nil {
		t.Fatal(err)
	}
	j := &Job{store: s}
	j.WaitForWrites(nil)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	err = j.StageContext(ctx, scanner.Record{Path: "file"})
	if err == nil || !strings.Contains(err.Error(), "readonly") {
		t.Fatal(err)
	}
	if _, err = s.db.Exec("PRAGMA query_only=OFF"); err != nil {
		t.Fatal(err)
	}
	if err = j.FlushContext(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	var timeout int
	if err = s.db.QueryRow("PRAGMA busy_timeout").Scan(&timeout); err != nil || timeout != 5000 {
		t.Fatal(timeout, err)
	}
}

// Rollback journaling lets an independent reader block COMMIT specifically.
// A retry loop around the whole checkpoint would wait until the context expires.
func TestBusyCommitIsNotRetried(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.db")
	s, err := Open(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	root, err := library.Inspect(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	l, err := s.Register(t.Context(), library.Library{Name: "drive", Kind: "external", Root: root})
	if err != nil {
		t.Fatal(err)
	}
	j, err := s.Start(t.Context(), l, scanner.Scope{Mode: "full", Workers: 1}, t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	j.WaitForWrites(nil)
	if _, err = s.db.Exec("PRAGMA journal_mode=DELETE"); err != nil {
		t.Fatal(err)
	}
	reader, err := connect(path, "ro")
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	rows, err := reader.Query("SELECT id FROM jobs")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if !rows.Next() {
		t.Fatal("missing job", rows.Err())
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	err = j.StageContext(ctx, scanner.Record{Type: "excluded", Path: "pending"})
	if err == nil || !strings.Contains(err.Error(), "SQLITE_BUSY") || ctx.Err() != nil {
		t.Fatal(err, ctx.Err())
	}
	if err = rows.Close(); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = s.db.QueryRow("SELECT count(*) FROM staged").Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
}
