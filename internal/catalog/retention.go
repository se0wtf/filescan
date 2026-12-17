package catalog

import (
	"context"
	"database/sql"
	"errors"
)

// Keep the newest N snapshots plus all pins. A predecessor stays alive as
// long as at least one retained snapshot falls inside its half-open interval.
func prune(ctx context.Context, tx *sql.Tx, lib string, keep int) error {
	var override sql.NullInt64
	if err := tx.QueryRowContext(ctx, "SELECT (SELECT retention FROM policies WHERE library=?)", lib).Scan(&override); err != nil {
		return err
	}
	if override.Valid {
		keep = int(override.Int64)
	}
	if keep == -1 {
		return nil
	}
	if keep < 1 {
		return errors.New("retention must be positive or -1")
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM snapshots WHERE library=?1 AND pinned=0 AND seq IN
 (SELECT seq FROM snapshots WHERE library=?1 ORDER BY seq DESC LIMIT -1 OFFSET ?2)`, lib, keep)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	for _, table := range []string{"versions", "proofs"} {
		if _, err = tx.ExecContext(ctx, "DELETE FROM "+table+` AS v WHERE library=? AND stop IS NOT NULL AND NOT EXISTS
 (SELECT 1 FROM snapshots s WHERE s.library=v.library AND s.seq>=v.start AND s.seq<v.stop)`, lib); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) Pin(ctx context.Context, id string, pin bool, keep int) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var lib string
	if err = tx.QueryRowContext(ctx, "UPDATE snapshots SET pinned=? WHERE id=? RETURNING library", pin, id).Scan(&lib); err != nil {
		return err
	}
	if !pin {
		if err = prune(ctx, tx, lib, keep); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// A nil override inherits the effective global policy.
func (s *Store) Retain(ctx context.Context, lib string, override *int, keep int) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `INSERT INTO policies(library,retention) VALUES(?,?)
 ON CONFLICT(library) DO UPDATE SET retention=excluded.retention`, lib, override); err != nil {
		return err
	}
	if err = prune(ctx, tx, lib, keep); err != nil {
		return err
	}
	return tx.Commit()
}
