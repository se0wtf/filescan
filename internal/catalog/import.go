package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/se0wtf/filescan/internal/scanner"
)

// Import never resolves a client path on the server. Receipts outlive
// retention and commit in the same transaction as the differential history.
func (s *Store) Import(ctx context.Context, file string, d Delivery, keep int) (Delivery, error) {
	err := readInventory(ctx, file, func(m manifest, conn *sql.Conn) error {
		if d.ID != m.ID {
			return ErrInventory
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		var taken bool
		if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM jobs WHERE id=?1 UNION ALL SELECT 1 FROM snapshots WHERE id=?1)", d.ID).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return ErrConflict
		}
		now := time.Now().UTC()
		m.Delivered = &now
		d.Accepted = now.Format(time.RFC3339Nano)
		if err = registerImport(ctx, tx, m); err != nil {
			return err
		}
		if err = insertInOrder(ctx, tx, m, conn); err != nil {
			return err
		}
		if err = prune(ctx, tx, m.Library.ID, keep); err != nil {
			return err
		}
		if err = refreshStats(ctx, tx, m.Library.ID); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO receipts VALUES(?,?,?,?)", d.ID, d.Digest, d.Size, d.Accepted); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "DELETE FROM incoming WHERE id=?", d.ID); err != nil {
			return err
		}
		return tx.Commit()
	})
	return d, err
}

func registerImport(ctx context.Context, tx *sql.Tx, m manifest) error {
	l := m.Library
	var known, allowed bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM libraries WHERE id=?1),
 EXISTS(SELECT 1 FROM libraries JOIN imports ON library=id
 WHERE id=?1 AND kind=?2 AND filesystem=?3 AND relative=?4 AND inode=?5
 AND NOT EXISTS(SELECT 1 FROM policies WHERE library=?1 AND disabled=1))`,
		l.ID, l.Kind, l.Root.FS, l.Root.Relative, fmt.Sprint(l.Root.Inode)).Scan(&known, &allowed)
	if err != nil {
		return err
	}
	if known {
		if !allowed {
			return ErrConflict
		}
		return nil
	}
	patterns, err := json.Marshal(l.Exclusions)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO libraries VALUES(?,?,?,?,?,?,?,?)`, l.ID, l.Name, l.Kind, l.Root.Path, l.Root.FS, l.Root.Relative, fmt.Sprint(l.Root.Inode), string(patterns)); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO imports VALUES(?)", l.ID)
	return err
}

func stageInventory(ctx context.Context, tx *sql.Tx, conn *sql.Conn, m manifest) error {
	rows, err := conn.QueryContext(ctx, "SELECT path,record,proof,fresh FROM entries ORDER BY path")
	if err != nil {
		return ErrInventory
	}
	defer rows.Close()
	stmt, err := tx.PrepareContext(ctx, "INSERT INTO staged VALUES(?,?,1,?,?,?)")
	if err != nil {
		return err
	}
	defer stmt.Close()
	var seen scanner.Summary
	for rows.Next() {
		var key []byte
		var record string
		var proof sql.NullString
		var fresh int
		if err = rows.Scan(&key, &record, &proof, &fresh); err != nil || !m.validate(key, record, proof, fresh, &seen) {
			return ErrInventory
		}
		if _, err = stmt.ExecContext(ctx, m.Library.ID, key, record, proof, fresh); err != nil {
			return err
		}
	}
	seen.BytesRead = m.Summary.BytesRead
	if rows.Err() != nil || seen != m.Summary {
		return ErrInventory
	}
	return nil
}

func applyImport(ctx context.Context, tx *sql.Tx, h Snapshot, fill func() error, confirmed bool) error {
	lib := h.Library.ID
	raw, err := json.Marshal(h.Header)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO jobs(library,id,header,attempt) VALUES(?,?,?,1)", lib, h.ID, string(raw)); err != nil {
		return err
	}
	if err = fill(); err != nil {
		return err
	}
	// A reused proof may arrive before its original verification. Keep it
	// independently until a matching predecessor is available.
	_, err = tx.ExecContext(ctx, `UPDATE staged AS s SET fresh=2,proof=json_set(proof,'$.reused',json('true'))
 WHERE library=? AND fresh=0 AND proof IS NOT NULL AND NOT EXISTS(
 SELECT 1 FROM versions v JOIN proofs p USING(library,path)
 WHERE v.library=s.library AND v.path=s.path AND v.stop IS NULL AND p.stop IS NULL
 AND s.record=v.record AND json_remove(p.proof,'$.reused')=s.proof)`, lib)
	if err != nil {
		return err
	}
	j := Job{Header: h.Header, attempt: 1}
	if err = j.apply(ctx, tx, h.Totals, confirmed, h.Completed); err != nil {
		return err
	}
	if h.Pinned {
		_, err = tx.ExecContext(ctx, "UPDATE snapshots SET pinned=1 WHERE id=?", h.ID)
	}
	return err
}

const readNext = `SELECT seq,header,completed,pinned,totals FROM snapshots WHERE library=? AND seq>? ORDER BY seq LIMIT 1`

func earlier(a, b Header) bool {
	return a.Captured.Before(b.Captured) || a.Captured.Equal(b.Captured) && a.ID < b.ID
}

// The common case appends directly. For a late arrival, keep the old
// intervals under a transaction-local identity and stream the retained
// views back through the same delta writer in capture order, one at a time.
func insertInOrder(ctx context.Context, tx *sql.Tx, m manifest, conn *sql.Conn) error {
	lib := m.Library.ID
	appendIncoming := func() error {
		h := Snapshot{Header: m.Header, Completed: m.Finished, Totals: m.Summary}
		return applyImport(ctx, tx, h, func() error { return stageInventory(ctx, tx, conn, m) }, m.Confirmed)
	}
	_, last, err := readSnapshot(tx.QueryRowContext(ctx, "SELECT seq,header,completed,pinned,totals FROM snapshots WHERE library=? ORDER BY seq DESC LIMIT 1", lib))
	if errors.Is(err, sql.ErrNoRows) || err == nil && earlier(last.Header, m.Header) {
		return appendIncoming()
	}
	if err != nil {
		return err
	}
	shadow := uuid.NewString()
	for _, stmt := range []string{
		`INSERT INTO libraries SELECT ?1,name,kind,root,filesystem,relative,inode,exclusions FROM libraries WHERE id=?2`,
		`UPDATE snapshots SET library=?1,id='old-'||id WHERE library=?2`,
		`UPDATE versions SET library=?1 WHERE library=?2`,
		`UPDATE proofs SET library=?1 WHERE library=?2`,
	} {
		if _, err = tx.ExecContext(ctx, stmt, shadow, lib); err != nil {
			return err
		}
	}
	var cursor int64
	inserted := false
	for {
		seq, h, err := readSnapshot(tx.QueryRowContext(ctx, readNext, shadow, cursor))
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return err
		}
		cursor = seq
		if !inserted && earlier(m.Header, h.Header) {
			if err = appendIncoming(); err != nil {
				return err
			}
			inserted = true
		}
		err = applyImport(ctx, tx, h, func() error {
			_, e := tx.ExecContext(ctx, `INSERT INTO staged
 SELECT ?1,v.path,1,v.record,json_remove(p.proof,'$.reused'),
 CASE WHEN p.start=?2 AND json_extract(p.proof,'$.reused') IS NULL THEN 1 ELSE 0 END
 FROM versions v LEFT JOIN proofs p ON ?4!='quick' AND p.library=v.library AND p.path=v.path
 AND p.start<=?2 AND (p.stop IS NULL OR p.stop>?2)
 WHERE v.library=?3 AND v.start<=?2 AND (v.stop IS NULL OR v.stop>?2)`, lib, seq, shadow, h.Mode)
			return e
		}, true)
		if err != nil {
			return err
		}
	}
	if !inserted {
		return ErrConflict
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM libraries WHERE id=?", shadow)
	return err
}
