package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/se0wtf/filescan/internal/scanner"
)

type Choice struct {
	Library string `json:"library_id,omitempty"`
	ID      string `json:"snapshot_id,omitempty"`
}

var ErrSelection = errors.New("invalid selection")

// Selection holds one WAL read snapshot from resolution through streaming.
// BEGIN DEFERRED avoids taking the writer lock used for catalog mutations.
type Selection struct {
	conn  *sql.Conn
	Sides [2][]Snapshot
}

func (s *Store) Select(ctx context.Context, source, target []Choice) (*Selection, error) {
	if len(source) == 0 || len(target) == 0 {
		return nil, fmt.Errorf("%w: choose a source and target", ErrSelection)
	}
	c, err := s.db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	sel := &Selection{conn: c}
	if _, err = c.ExecContext(ctx, "BEGIN DEFERRED"); err != nil {
		c.Close()
		return nil, err
	}
	seen := map[string]bool{}
	for side, choices := range [][]Choice{source, target} {
		libs := map[string]bool{}
		for _, choice := range choices {
			snap, err := sel.resolve(ctx, choice)
			if err != nil {
				sel.Close()
				return nil, err
			}
			if libs[snap.Library.ID] {
				sel.Close()
				return nil, fmt.Errorf("%w: repeated library %s, choose one snapshot per side", ErrSelection, snap.Library.ID)
			}
			if seen[snap.ID] {
				sel.Close()
				return nil, fmt.Errorf("%w: shared snapshot %s", ErrSelection, snap.ID)
			}
			libs[snap.Library.ID] = true
			seen[snap.ID] = true
			sel.Sides[side] = append(sel.Sides[side], snap)
		}
	}
	return sel, nil
}

func (s *Selection) resolve(ctx context.Context, c Choice) (Snapshot, error) {
	stmt, arg := "id=?", c.ID
	if arg == "" || arg == "latest" {
		stmt, arg = "library=? ORDER BY seq DESC LIMIT 1", c.Library
	}
	_, snap, err := readSnapshot(s.conn.QueryRowContext(ctx, "SELECT seq,header,completed,pinned,totals FROM snapshots WHERE "+stmt, arg))
	if errors.Is(err, sql.ErrNoRows) || err == nil && c.Library != "" && c.Library != snap.Library.ID {
		return Snapshot{}, fmt.Errorf("%w: no matching completed snapshot for %q", ErrSelection, arg)
	}
	return snap, err
}

func (s *Selection) Close() {
	s.conn.ExecContext(context.Background(), "ROLLBACK")
	s.conn.Close()
}

func (s *Selection) Stream(ctx context.Context, emit func(int, Snapshot, scanner.Record) error) error {
	for side, snaps := range s.Sides {
		for _, h := range snaps {
			var seq int64
			if err := s.conn.QueryRowContext(ctx, "SELECT seq FROM snapshots WHERE id=?", h.ID).Scan(&seq); err != nil {
				return err
			}
			if err := streamView(ctx, s.conn, seq, h, func(r scanner.Record, _ string) error { return emit(side, h, r) }); err != nil {
				return err
			}
		}
	}
	return nil
}
