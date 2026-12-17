package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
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
		query += " WHERE id NOT IN (SELECT library FROM imports)"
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
	l, err := resolveLibrary(all, req)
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

func resolveLibrary(all []library.Library, req library.Library) (library.Library, error) {
	var found *library.Library
	for _, old := range all {
		a, b := old.Root, req.Root
		if a.FS == b.FS && a.Relative == b.Relative && a.Inode == b.Inode {
			if found != nil {
				return req, errors.New("ambiguous root identity")
			}
			if a.Path != b.Path && req.ID != old.ID {
				return req, fmt.Errorf("possible remount of %q, confirm with --library %s", old.Name, old.ID)
			}
			found = &old
		} else if a.Contains(b) || b.Contains(a) {
			return req, fmt.Errorf("root overlaps or replaces library %q (%s)", old.Name, old.ID)
		}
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
	if req.ID != "" {
		return req, errors.New("selected library does not match this filesystem and root")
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
