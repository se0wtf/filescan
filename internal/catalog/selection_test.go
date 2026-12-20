package catalog_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/se0wtf/filescan/internal/catalog"
	"github.com/se0wtf/filescan/internal/library"
	"github.com/se0wtf/filescan/internal/scanner"
)

// Hold the comparison precisely between selection and extraction. A writer
// must be able to publish and prune without invalidating the selected view.
func TestSelectedSnapshotSurvivesPruning(t *testing.T) {
	ctx := t.Context()
	state := t.TempDir()
	file := filepath.Join(state, "db")
	store, err := catalog.Open(file, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	scan := func(dir string) catalog.Choice {
		writer, err := catalog.Open(file, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer writer.Close()
		root, err := library.Inspect(dir)
		if err != nil {
			t.Fatal(err)
		}
		lib, err := writer.Register(ctx, library.Library{Root: root})
		if err != nil {
			t.Fatal(err)
		}
		scope := scanner.Scope{Mode: "quick", Workers: 1}
		j, err := writer.Start(ctx, lib, scope, state, true)
		if err != nil {
			t.Fatal(err)
		}
		summary, err := scanner.Scan(ctx, lib, scope, j.Stage)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = j.Finalize(ctx, summary, 1, true); err != nil {
			t.Fatal(err)
		}
		return catalog.Choice{Library: lib.ID, ID: j.ID}
	}
	drive := t.TempDir()
	if err = os.WriteFile(filepath.Join(drive, "original"), []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	src := scan(drive)
	target := scan(t.TempDir())
	sel, err := store.Select(ctx, []catalog.Choice{{Library: src.Library}}, []catalog.Choice{target})
	if err != nil {
		t.Fatal(err)
	}
	defer sel.Close()
	if err = os.Rename(filepath.Join(drive, "original"), filepath.Join(drive, "changed")); err != nil {
		t.Fatal(err)
	}
	scan(drive)
	if err = store.View(ctx, src.ID, func(any) error { return nil }); err == nil {
		t.Fatal("expected pruning")
	}
	n := 0
	err = sel.Stream(ctx, func(side int, h catalog.Snapshot, _ string, r scanner.Record) error {
		if side != 0 || h.ID != src.ID || r.Path != "original" {
			t.Fatal(side, h.ID, r.Path)
		}
		n++
		return nil
	})
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
}
