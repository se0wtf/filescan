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

//go:embed migrations/002.sql
var librarySchema string

//go:embed migrations/003.sql
var snapshotSchema string

//go:embed migrations/004.sql
var transferSchema string

//go:embed migrations/005.sql
var explorationSchema string

//go:embed migrations/006.sql
var objectSchema string

//go:embed migrations/007.sql
var linkingSchema string

//go:embed migrations/008.sql
var scopeSchema string

var migrations = []string{initialSchema, librarySchema, snapshotSchema, transferSchema, explorationSchema, objectSchema, linkingSchema, scopeSchema}

type Store struct {
	db      *sql.DB
	lock    *os.File
	claims  *os.File
	waiting chan struct{}
	writer  chan struct{}
}

func connect(path, mode string) (*sql.DB, error) {
	u := url.URL{Scheme: "file", Path: path}
	db, err := sql.Open("sqlite", u.String()+"?mode="+mode+"&_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=trusted_schema(0)&_pragma=temp_store(2)&_pragma=foreign_keys(1)")
	if err == nil {
		db.SetMaxOpenConns(5)
	}
	return db, err
}

var reservedSuffixes = [...]string{"", "-wal", "-shm", "-journal", ".lock", ".token", ".claims"}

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
	s := &Store{db: db, lock: lock, waiting: make(chan struct{}, 32), writer: make(chan struct{}, 1)}
	if err = s.openClaims(path); err != nil {
		s.Close()
		return nil, err
	}
	if err = s.init(); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) init() error {
	// Read the version under the same immediate transaction as the DDL.
	// Two CLI processes can open a fresh or outdated catalog together.
	// Migration 6 widens the libraries CHECK constraint. Keep referencing
	// rows intact during the table swap, then validate them before commit.
	ctx := context.Background()
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err = conn.ExecContext(ctx, "PRAGMA foreign_keys=OFF"); err != nil {
		return err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version, objects int
	err = tx.QueryRow("SELECT user_version,(SELECT count(*) FROM sqlite_schema) FROM pragma_user_version").Scan(&version, &objects)
	if err != nil {
		return err
	}
	if version != 0 || objects != 0 {
		if err = checkSchema(tx); err != nil {
			return err
		}
	}

	for _, migration := range migrations[version:] {
		if _, err = tx.Exec(migration); err != nil {
			return err
		}
	}
	if version < 5 {
		if err = indexVersions(context.Background(), tx, "", 0); err != nil {
			return err
		}
		if err = refreshStats(context.Background(), tx, ""); err != nil {
			return err
		}
	}
	if version < len(migrations) {
		var invalid bool
		if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM pragma_foreign_key_check)").Scan(&invalid); err != nil {
			return err
		}
		if invalid {
			return errors.New("catalog migration violated a foreign key")
		}
		if err = checkSchema(tx); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if _, err = conn.ExecContext(ctx, "PRAGMA foreign_keys=ON"); err != nil {
		return err
	}
	var mode string
	if err = conn.QueryRowContext(ctx, "PRAGMA journal_mode=WAL").Scan(&mode); err != nil {
		return err
	}
	if mode != "wal" {
		return errors.New("catalog requires WAL support")
	}
	return nil
}

func checkSchema(db interface{ QueryRow(string, ...any) *sql.Row }) error {
	var id, version, count int
	err := db.QueryRow("SELECT application_id,user_version,(SELECT count(*) FROM sqlite_schema) FROM pragma_application_id,pragma_user_version").Scan(&id, &version, &count)
	if err != nil || id != 1179861838 || version < 1 || version > len(migrations) {
		return errors.New("invalid or unsupported FileScan schema")
	}
	for i, migration := range migrations[:version] {
		// Migration 6 replaces the libraries table created by migration 2.
		if i == 1 && version >= 6 {
			continue
		}
		for _, stmt := range strings.Split(migration, ";") {
			ddl := strings.TrimSpace(stmt)
			if !strings.HasPrefix(ddl, "CREATE ") || strings.HasPrefix(ddl, "CREATE TEMP ") {
				continue
			}
			var n int
			if err = db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE sql=?", ddl).Scan(&n); err != nil || n != 1 {
				return errors.New("invalid FileScan schema")
			}
			count--
		}
	}
	if count != 0 {
		return errors.New("unexpected FileScan schema objects")
	}
	return nil
}

func (s *Store) Close() error {
	err := s.db.Close()
	if s.claims != nil {
		err = errors.Join(err, s.claims.Close())
	}
	return errors.Join(err, s.lock.Close())
}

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
