package catalog

import (
	"context"
	"database/sql"

	"github.com/se0wtf/filescan/internal/hide"
)

type DuplicateGroup struct {
	Example string `json:"example"`
	Hash    string `json:"hash"`
	Size    int64  `json:"size"`
	Paths   int64  `json:"paths"`
}

type DuplicatePath struct {
	Location
	Shared bool   `json:"shared_inode,omitempty"`
	Inode  string `json:"inode,omitempty"`
}

// Use the metadata and proof intervals for the requested scan, even if a
// later scan rehashed or removed a path. Quick snapshots have no proofs.
const verifiedPaths = ` FROM snapshots s
 JOIN versions v ON v.library=s.library AND v.start<=s.seq AND (v.stop IS NULL OR v.stop>s.seq)
 JOIN entries e ON e.library=v.library AND e.path=v.path AND e.start=v.start
 JOIN ` + proofJoin + `
 WHERE s.id=? AND json_extract(p.proof,'$.blake3') IS NOT NULL`

func (s *Store) DuplicateGroups(ctx context.Context, id string, limit, offset int, filter hide.Filter) ([]DuplicateGroup, error) {
	where, args := visiblePaths(id, filter)
	rows, err := s.db.QueryContext(ctx, `SELECT json_extract(p.proof,'$.blake3') digest,e.size,count(*) copies,min(v.path)`+where+
		` GROUP BY digest,e.size HAVING count(*)>1 ORDER BY copies DESC,e.size DESC,digest LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []DuplicateGroup{}
	for rows.Next() {
		var g DuplicateGroup
		if err = rows.Scan(&g.Hash, &g.Size, &g.Paths, &g.Example); err != nil {
			return nil, err
		}
		items = append(items, g)
	}
	if err = rows.Err(); err == nil && len(items) == 0 {
		var found int
		err = s.db.QueryRowContext(ctx, "SELECT 1 FROM snapshots WHERE id=?", id).Scan(&found)
	}
	return items, err
}

func (s *Store) DuplicatePaths(ctx context.Context, id, hash string, size int64, limit, offset int, filter hide.Filter) ([]DuplicatePath, error) {
	where, args := visiblePaths(id, filter)
	rows, err := s.db.QueryContext(ctx, `SELECT v.path,coalesce(json_extract(v.record,'$.file.inode'),''),count(*) OVER (PARTITION BY json_extract(v.record,'$.file.inode'))`+where+
		` AND json_extract(p.proof,'$.blake3')=? AND e.size=? ORDER BY v.path LIMIT ? OFFSET ?`, append(args, hash, size, limit, offset)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []DuplicatePath{}
	for rows.Next() {
		var raw []byte
		var inode string
		var n int
		if err = rows.Scan(&raw, &inode, &n); err != nil {
			return nil, err
		}
		items = append(items, DuplicatePath{Locate(string(raw)), n > 1 && inode != "" && inode != "0", inode})
	}
	if err = rows.Err(); err == nil && len(items) == 0 {
		return nil, sql.ErrNoRows
	}
	return items, err
}

func visiblePaths(id string, filter hide.Filter) (string, []any) {
	if filter == 0 {
		return verifiedPaths, []any{id}
	}
	return verifiedPaths + " AND path_visible(?,s.library,v.path)", []any{id, int64(filter)}
}
