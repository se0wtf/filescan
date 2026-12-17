// Package catalog owns the local SQLite database. The process lock excludes
// offline restores while serving or exporting a snapshot.
package catalog

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"syscall"

	_ "modernc.org/sqlite"
)

//go:embed migrations/001.sql
var initialSchema string

type Store struct {
	db      *sql.DB
	lock    *os.File
	waiting chan struct{}
	writer  chan struct{}
}

func connect(path, mode string) (*sql.DB, error) {
	u := url.URL{Scheme: "file", Path: path}
	db, err := sql.Open("sqlite", u.String()+"?mode="+mode+"&_pragma=busy_timeout(5000)&_pragma=trusted_schema(0)")
	if err == nil {
		db.SetMaxOpenConns(5)
	}
	return db, err
}

var reservedSuffixes = [...]string{"", "-wal", "-shm", "-journal", ".lock", ".token"}

func lockCatalog(file string, roots []string, exclusive bool) (*os.File, error) {
	for _, suffix := range reservedSuffixes {
		if err := protect(file+suffix, roots); err != nil {
			return nil, err
		}
	}
	f, err := os.OpenFile(file+".lock", os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	kind := syscall.LOCK_SH
	if exclusive {
		kind = syscall.LOCK_EX
	}
	if err = syscall.Flock(int(f.Fd()), kind|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("catalog is in use: %w", err)
	}
	return f, nil
}

func Open(path string, roots []string) (*Store, error) {
	lock, err := lockCatalog(path, roots, false)
	if err != nil {
		return nil, err
	}
	db, err := connect(path, "rwc")
	if err != nil {
		lock.Close()
		return nil, err
	}
	s := &Store{db, lock, make(chan struct{}, 32), make(chan struct{}, 1)}
	if err = s.init(); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) init() error {
	var version, objects int
	err := s.db.QueryRow("SELECT user_version,(SELECT count(*) FROM sqlite_schema) FROM pragma_user_version").Scan(&version, &objects)
	if err != nil {
		return err
	}
	if version == 0 && objects == 0 {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err = tx.Exec(initialSchema); err != nil {
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
	}
	if err = checkSchema(s.db); err != nil {
		return err
	}
	var mode string
	if err = s.db.QueryRow("PRAGMA journal_mode=WAL").Scan(&mode); err != nil {
		return err
	}
	if mode != "wal" {
		return errors.New("catalog requires WAL support")
	}
	return nil
}

func checkSchema(db *sql.DB) error {
	var id, version, count int
	var ddl string
	err := db.QueryRow(`SELECT application_id,user_version,(SELECT count(*) FROM sqlite_schema),
 (SELECT sql FROM sqlite_schema WHERE name='settings' AND type='table')
 FROM pragma_application_id,pragma_user_version`).Scan(&id, &version, &count, &ddl)
	expected, _, _ := strings.Cut(initialSchema, ";")
	if err != nil || id != 1179861838 || version != 1 || count != 1 || ddl != expected {
		return errors.New("invalid or unsupported FileScan schema")
	}
	return nil
}

func (s *Store) Close() error { return errors.Join(s.db.Close(), s.lock.Close()) }

func (s *Store) Retention(ctx context.Context) (int, error) {
	var value int
	err := s.db.QueryRowContext(ctx, "SELECT retention FROM settings WHERE id=1").Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return value, err
}

var ErrBusy = errors.New("catalog write queue full")

func (s *Store) SetRetention(ctx context.Context, value int) error {
	select {
	case s.waiting <- struct{}{}:
		defer func() { <-s.waiting }()
	default:
		return ErrBusy
	}
	select {
	case s.writer <- struct{}{}:
		defer func() { <-s.writer }()
	case <-ctx.Done():
		return ctx.Err()
	}
	_, err := s.db.ExecContext(ctx, "INSERT INTO settings VALUES (1,?) ON CONFLICT(id) DO UPDATE SET retention=excluded.retention", value)
	return err
}
