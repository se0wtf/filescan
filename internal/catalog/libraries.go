package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/google/uuid"
	"github.com/se0wtf/filescan/internal/library"
)

type reader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func libraries(ctx context.Context, db reader, version int) ([]library.Library, error) {
	query := "SELECT id,name,kind,root,filesystem,relative,inode,exclusions FROM libraries"
	if version >= 4 {
		query += " WHERE kind!='s3' AND id NOT IN (SELECT library FROM imports)"
	}
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []library.Library
	for rows.Next() {
		var l library.Library
		var patterns string
		if err = rows.Scan(&l.ID, &l.Name, &l.Kind, &l.Root.Path, &l.Root.FS, &l.Root.Relative, &l.Root.Inode, &patterns); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(patterns), &l.Exclusions); err != nil {
			return nil, err
		}
		result = append(result, l)
	}
	return result, rows.Err()
}

// Register serializes validation and registration, including between CLI processes.
func (s *Store) Register(ctx context.Context, req library.Library) (library.Library, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return req, err
	}
	defer tx.Rollback()
	all, err := libraries(ctx, tx, len(migrations))
	if err != nil {
		return req, err
	}
	// Archived (disabled) libraries keep their history but must not participate
	// in root-based resolution, otherwise a linked replacement sharing the same
	// root identity would be ambiguous. Explicit ID lookup still finds them so
	// the caller can report the disabled state.
	archived := make(map[string]bool)
	rows, err := tx.QueryContext(ctx, "SELECT library FROM policies WHERE disabled=1")
	if err != nil {
		return req, err
	}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return req, err
		}
		archived[id] = true
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return req, err
	}
	l, err := resolveLibrary(all, archived, req)
	if err != nil {
		return req, err
	}
	var pending sql.NullString
	var disabled bool
	err = tx.QueryRowContext(ctx, "SELECT (SELECT id FROM jobs WHERE library=?), EXISTS(SELECT 1 FROM policies WHERE library=? AND disabled=1)", l.ID, l.ID).Scan(&pending, &disabled)
	if err != nil {
		return req, err
	}
	if disabled {
		return req, fmt.Errorf("library %s disabled", l.ID)
	}
	if pending.Valid {
		return req, fmt.Errorf("unfinished scan %s, resume or cancel it first", pending.String)
	}
	if err = library.ValidatePatterns(l.Exclusions); err != nil {
		return req, err
	}
	patterns, err := json.Marshal(l.Exclusions)
	if err != nil {
		return req, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO libraries(id,name,kind,root,filesystem,relative,inode,exclusions)
 VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET root=excluded.root,exclusions=excluded.exclusions`,
		l.ID, l.Name, l.Kind, l.Root.Path, l.Root.FS, l.Root.Relative, fmt.Sprint(l.Root.Inode), string(patterns))
	if err != nil {
		return req, err
	}
	return l, tx.Commit()
}

func resolveLibrary(all []library.Library, archived map[string]bool, req library.Library) (library.Library, error) {
	if req.ID != "" {
		known := false
		for _, l := range all {
			if l.ID == req.ID {
				known = true
				if l.Root.FS != req.Root.FS || l.Root.Relative != req.Root.Relative || l.Root.Inode != req.Root.Inode {
					return req, fmt.Errorf("library %q (%s) belongs to a different filesystem or root. Check the mount and run filescan libraries", l.Name, l.ID)
				}
			}
		}
		if !known {
			return req, errors.New("unknown library ID in this local catalog. For a new drive, omit --library. For an existing drive, check --database and run filescan libraries")
		}
	}
	var found *library.Library
	var foundArchived *library.Library
	for _, old := range all {
		a, b := old.Root, req.Root
		sameIdentity := a.FS == b.FS && a.Relative == b.Relative && a.Inode == b.Inode
		if !sameIdentity && (a.Contains(b) || b.Contains(a)) {
			return req, fmt.Errorf("root overlaps or replaces library %q (%s)", old.Name, old.ID)
		}
		// When an explicit ID is given, only that library participates in
		// root identity resolution; other libraries at the same root
		// (including archived ones) must not cause ambiguity.
		if req.ID != "" && old.ID != req.ID {
			continue
		}
		if sameIdentity {
			// Archived (disabled) libraries are tracked separately so an
			// active linked replacement at the same root takes precedence.
			// When no active library exists, the archived one is returned so
			// the caller can report the disabled state.
			if req.ID == "" && archived[old.ID] {
				if foundArchived == nil {
					foundArchived = &old
				}
				continue
			}
			if found != nil {
				return req, errors.New("ambiguous root identity")
			}
			if a.Path != b.Path && req.ID != old.ID {
				return req, fmt.Errorf("possible remount of %q, confirm with --library %s", old.Name, old.ID)
			}
			found = &old
		}
	}
	if found == nil {
		found = foundArchived
	}
	if found != nil {
		if req.ID != "" && req.ID != found.ID || req.Kind != "" && req.Kind != found.Kind || req.Name != "" && req.Name != found.Name {
			return req, fmt.Errorf("registration conflicts with %q (%s)", found.Name, found.ID)
		}
		found.Root = req.Root
		if req.Exclusions != nil {
			found.Exclusions = req.Exclusions
		}
		return *found, nil
	}

	if req.Kind == "" {
		req.Kind = "local"
	}
	if req.Name == "" {
		req.Name = filepath.Base(req.Root.Path)
	}
	req.ID = uuid.NewString()
	return req, nil
}

func (s *Store) Disable(ctx context.Context, lib string, disabled bool) error {
	result, err := s.db.ExecContext(ctx, `INSERT INTO policies(library,disabled)
 SELECT id,? FROM libraries WHERE id=? AND NOT EXISTS(SELECT 1 FROM jobs WHERE library=libraries.id)
 ON CONFLICT(library) DO UPDATE SET disabled=excluded.disabled`, disabled, lib)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return errors.New("unknown library or unfinished scan")
	}
	return nil
}

func (s *Store) Remove(ctx context.Context, lib string, confirmed bool) error {
	if !confirmed {
		return errors.New("confirm removal of library history with --yes")
	}
	result, err := s.db.ExecContext(ctx, "DELETE FROM libraries WHERE id=? AND NOT EXISTS(SELECT 1 FROM jobs WHERE library=?)", lib, lib)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return errors.New("unknown library or unfinished scan")
	}
	return nil
}

// RegisterS3 compares normalized slash-terminated prefixes while holding the
// writer lock. Two connection aliases for one endpoint share a namespace.
func (s *Store) RegisterS3(ctx context.Context, name string, root library.S3Root, exclude []string) (library.Library, error) {
	if name == "" {
		name = root.Bucket + "/" + root.Prefix
	}
	l := library.Library{ID: uuid.NewString(), Name: name, Kind: "s3", S3: &root, Exclusions: exclude}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return l, err
	}
	defer tx.Rollback()
	var overlap bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM s3_roots WHERE endpoint=?1 AND bucket=?2
 AND (instr(prefix,?3)=1 OR instr(?3,prefix)=1))`, root.Endpoint, root.Bucket, root.Prefix).Scan(&overlap)
	if err != nil {
		return l, err
	}
	if overlap {
		return l, ErrConflict
	}
	patterns, err := json.Marshal(exclude)
	if err != nil {
		return l, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO libraries VALUES(?,?,'s3','','','','0',?)", l.ID, l.Name, string(patterns)); err != nil {
		return l, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO s3_roots VALUES(?,?,?,?,?)", l.ID, root.Connection, root.Endpoint, root.Bucket, root.Prefix); err != nil {
		return l, err
	}
	return l, tx.Commit()
}

type LocalLibrary struct {
	library.Library
	Latest Snapshot
}

// LocalLibraries reads registered filesystem roots without creating a catalog
// or migrating an existing one. SQLite needs its WAL when a writer is live.
func LocalLibraries(ctx context.Context, path string, roots []string) ([]LocalLibrary, error) {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	for _, suffix := range reservedSuffixes {
		if err := protect(path+suffix, roots); err != nil {
			return nil, err
		}
	}
	mode := "ro"
	if _, err := os.Stat(path + "-wal"); errors.Is(err, os.ErrNotExist) {
		mode += "&immutable=1"
	}
	db, err := connect(path, mode)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	var version int
	if err = db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return nil, err
	}
	all, err := libraries(ctx, db, version)
	if err != nil {
		return nil, err
	}
	result := make([]LocalLibrary, 0, len(all))
	for _, l := range all {
		last, err := latest(ctx, db, l.ID)
		if err != nil {
			return nil, err
		}
		result = append(result, LocalLibrary{l, last})
	}
	return result, nil
}

func (s *Store) Latest(ctx context.Context, id string) (Snapshot, error) {
	return latest(ctx, s.db, id)
}
func latest(ctx context.Context, db *sql.DB, id string) (Snapshot, error) {
	_, snap, err := readSnapshot(db.QueryRowContext(ctx, "SELECT seq,header,completed,pinned,totals FROM snapshots WHERE library=? ORDER BY seq DESC LIMIT 1", id))
	if errors.Is(err, sql.ErrNoRows) {
		return Snapshot{}, nil
	}
	return snap, err
}
func (j *Job) Resumed() bool { return j.attempt > 1 }
