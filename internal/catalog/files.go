package catalog

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"github.com/se0wtf/filescan/internal/library"
)

// Reject aliases before creating directories, SQLite sidecars or temporary files.
// FileScan state lives in a private directory controlled by the local operator.
func protect(file string, roots []string) error {
	if !filepath.IsAbs(file) || filepath.Clean(file) != file {
		return errors.New("expected a clean absolute path")
	}
	for _, root := range roots {
		r, err := library.Inspect(root)
		if err != nil {
			return err
		}
		if covered, err := r.CoversOutput(file); err != nil {
			return err
		} else if covered {
			return errors.New("refusing output inside a library")
		}
	}
	for p := file; p != "/"; p = filepath.Dir(p) {
		st, err := os.Lstat(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return errors.New("refusing symlink in output path")
		}
		if p == file && (!st.Mode().IsRegular() || st.Sys().(*syscall.Stat_t).Nlink != 1) {
			return errors.New("expected a private regular file")
		}
	}
	return os.MkdirAll(filepath.Dir(file), 0700)
}

// EnsureToken provisions a separate private credential, never part of a backup.
func EnsureToken(db string, roots []string) error {
	path := db + ".token"
	if err := protect(path, roots); err != nil {
		return err
	}
	if st, err := os.Stat(path); err == nil {
		if st.Mode().Perm()&0077 != 0 || st.Size() < 32 {
			return errors.New("invalid or insecure ingest token file")
		}
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".token-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = fmt.Fprintln(f, rand.Text()+rand.Text())
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Link(f.Name(), path)
}

func verify(path string) error {
	db, err := connect(path, "ro&immutable=1")
	if err != nil {
		return err
	}
	defer db.Close()
	if err = checkSchema(db); err != nil {
		return err
	}
	var result string
	if err = db.QueryRow("PRAGMA integrity_check").Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return errors.New("catalog integrity check failed")
	}
	return nil
}

// CheckDestination protects registered roots, including disconnected paths.
func (s *Store) CheckDestination(dst string) error {
	return checkDestination(s.db, dst)
}

func checkDestination(db *sql.DB, dst string) error {
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version >= 2 {
		all, err := libraries(context.Background(), db, version)
		if err != nil {
			return err
		}
		for _, l := range all {
			if covered, e := l.Root.CoversOutput(dst); e != nil {
				return e
			} else if covered {
				return fmt.Errorf("output inside library %q", l.Name)
			}
		}
	}
	return nil
}

func Backup(dbPath, dst string, roots []string) error {
	for _, suffix := range reservedSuffixes {
		if dst == dbPath+suffix {
			return errors.New("backup destination reserved by catalog")
		}
	}
	if _, err := os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
		return errors.New("backup destination exists or is inaccessible")
	}
	lock, err := lockCatalog(dbPath, roots, false)
	if err != nil {
		return err
	}
	defer lock.Close()
	// A read-only WAL connection leaves sidecars behind after offline exports.
	// Let SQLite checkpoint on final close. VACUUM INTO leaves source rows intact.
	db, err := connect(dbPath, "rw")
	if err != nil {
		return err
	}
	defer db.Close()
	if err = checkSchema(db); err != nil {
		return err
	}
	if err = checkDestination(db, dst); err != nil {
		return err
	}
	if err = protect(dst, roots); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".backup-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err = tmp.Close(); err != nil {
		return err
	}
	if _, err = db.Exec("VACUUM INTO ?", tmp.Name()); err != nil {
		return err
	}
	if err = verify(tmp.Name()); err != nil {
		return err
	}
	return os.Link(tmp.Name(), dst)
}

func Restore(dst, src string, roots []string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return errors.New("expected a regular backup file")
	}
	// Check the source catalog before even creating the destination lock.
	backup, err := connect(src, "ro&immutable=1")
	if err != nil {
		return err
	}
	defer backup.Close()
	if err = checkSchema(backup); err != nil {
		return err
	}
	if err = checkDestination(backup, dst); err != nil {
		return err
	}
	lock, err := lockCatalog(dst, roots, true)
	if err != nil {
		return err
	}
	defer lock.Close()
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if _, err = os.Lstat(dst + suffix); !errors.Is(err, os.ErrNotExist) {
			return errors.New("existing journal present, cleanly stop FileScan first")
		}
	}
	if current, e := os.Stat(dst); e == nil {
		if os.SameFile(current, st) {
			return errors.New("cannot restore from the live database")
		}
		if err = verify(dst); err != nil {
			return fmt.Errorf("refusing to overwrite unknown database: %w", err)
		}
	} else if !errors.Is(e, os.ErrNotExist) {
		return e
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".restore-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, in)
	if err = errors.Join(err, tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	if err = verify(tmp.Name()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), dst)
}
