package catalog

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/se0wtf/filescan/internal/library"
	"github.com/se0wtf/filescan/internal/scanner"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

var ErrInventory = errors.New("invalid or incomplete inventory")
var ErrConflict = errors.New("conflicting inventory identity")

type manifest struct {
	Header
	Finished  time.Time
	Summary   scanner.Summary
	Confirmed bool
}

type consume func(manifest, *sql.Conn) error

// The portable format is closed. Re-encoding rejects duplicate keys, aliases
// and unknown fields. Uploaded DDL is compared as data and never executed.
func canonical(raw string, v any) bool {
	if json.Unmarshal([]byte(raw), v) != nil {
		return false
	}
	b, err := json.Marshal(v)
	return err == nil && string(b) == raw
}

func validID(s string) bool {
	id, err := uuid.Parse(s)
	return err == nil && id != uuid.Nil && id.String() == s
}

func validHex(s string, n int) bool {
	if len(s) != n {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil && strings.ToLower(s) == s
}

func readInventory(ctx context.Context, file string, fn consume) error {
	st, err := os.Lstat(file)
	if err != nil || !st.Mode().IsRegular() || st.Size() < 4096 || st.Size() > MaxInventory {
		return ErrInventory
	}
	db, err := connect(file, "ro&immutable=1&_pragma=query_only(1)&_pragma=cell_size_check(1)")
	if err != nil {
		return ErrInventory
	}
	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		return ErrInventory
	}
	defer conn.Close()
	// Use the driver's default extension-free connection. Bound each SQLite
	// value before reading the schema or decoding any external record.
	if _, err = sqlite.Limit(conn, sqlite3.SQLITE_LIMIT_LENGTH, 2<<20); err != nil {
		return ErrInventory
	}
	var ok bool
	err = conn.QueryRowContext(ctx, `SELECT application_id=1179861840 AND user_version=1 AND page_size*page_count=?
 FROM pragma_application_id,pragma_user_version,pragma_page_size,pragma_page_count`, st.Size()).Scan(&ok)
	if err != nil || !ok {
		return ErrInventory
	}
	err = conn.QueryRowContext(ctx, `SELECT count(*)=2 AND sum(type='table' AND name='manifest' AND sql=?)=1
 AND sum(type='table' AND name='entries' AND sql=?)=1 FROM sqlite_schema`, manifestDDL, entriesDDL).Scan(&ok)
	if err != nil || !ok {
		return ErrInventory
	}
	var integrity string
	if err = conn.QueryRowContext(ctx, "PRAGMA integrity_check(1)").Scan(&integrity); err != nil || integrity != "ok" {
		return ErrInventory
	}
	var m manifest
	var h, t, finished string
	var confirmed, completed int
	err = conn.QueryRowContext(ctx, "SELECT header,finished,totals,confirmed,completed FROM manifest WHERE (SELECT count(*) FROM manifest)=1").Scan(&h, &finished, &t, &confirmed, &completed)
	if err != nil || completed != 1 || confirmed < 0 || confirmed > 1 || !canonical(h, &m.Header) || !canonical(t, &m.Summary) {
		return ErrInventory
	}
	m.Confirmed = confirmed == 1
	m.Finished, err = time.Parse(time.RFC3339Nano, finished)
	l := m.Library
	scope, e := m.Scope.Resolve(l.Kind)
	if err != nil || e != nil || scope.Mode != m.Mode || m.Workers < 1 || m.Type != "scope" || !validID(m.ID) || !validID(l.ID) || l.Name == "" ||
		l.S3 != nil || m.Delivered != nil || l.Root.FS == "" || !filepath.IsAbs(l.Root.Path) || filepath.Clean(l.Root.Path) != l.Root.Path || !filepath.IsAbs(l.Root.Relative) ||
		m.Captured.IsZero() || m.Finished.Before(m.Captured) || m.Summary.Files < 0 || m.Summary.Errors < 0 || m.Summary.Excluded < 0 ||
		(m.Summary.Files == 0 && m.Summary.Errors > 0) || library.ValidatePatterns(l.Exclusions) != nil {
		return ErrInventory
	}
	return fn(m, conn)
}

func (m manifest) validate(key []byte, data string, proof sql.NullString, fresh int, seen *scanner.Summary) bool {
	var r scanner.Record
	if len(key) > 1<<20 || !filepath.IsLocal(string(key)) || path.Clean(string(key)) != string(key) || string(key) == "." ||
		bytes.IndexByte(key, 0) >= 0 || !canonical(data, &r) || fresh < 0 || fresh > 1 {
		return false
	}
	if utf8.Valid(key) {
		if r.Path != string(key) || r.RawPath != nil {
			return false
		}
	} else if !bytes.Equal(key, r.RawPath) || r.Path != string([]rune(string(key))) {
		return false
	}
	switch r.Type {
	case "entry":
		f := r.File
		if f == nil || f.Object != nil || f.Name != path.Base(r.Path) || f.Extension != path.Ext(r.Path) || f.Verification != (scanner.Verification{}) ||
			r.Error != "" || r.Retryable || r.Scope != "" || r.Reason != "" || f.Size > 1<<63-1 || seen.Bytes+f.Size < seen.Bytes {
			return false
		}
		seen.Files++
		seen.Bytes += f.Size
		if m.Mode == "quick" {
			return !proof.Valid && fresh == 0
		}
		var p scanner.Evidence
		return proof.Valid && canonical(proof.String, &p) && validHex(p.BLAKE3, 64) && validHex(p.MD5, 32) && p.Verified != nil && !p.Verified.IsZero() && (m.Mode != "full" || fresh == 1)
	case "error":
		if !r.Retryable || r.Error == "" || (r.Scope != "file" && r.Scope != "subtree") || r.Reason != "" {
			return false
		}
		seen.Errors++
	case "excluded":
		if r.Reason == "" || r.Error != "" || r.Retryable || r.Scope != "" {
			return false
		}
		seen.Excluded++
	default:
		return false
	}
	return r.File == nil && !proof.Valid && fresh == 0
}
