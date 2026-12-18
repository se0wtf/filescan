package catalog

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/se0wtf/filescan/internal/library"
	"github.com/se0wtf/filescan/internal/scanner"
)

// Materialize only the current digest counts. Run once after a whole replay,
// in the same transaction as the inventory. Quick views have no verified rows.
func refreshStats(ctx context.Context, tx *sql.Tx, lib string) error {
	where := ""
	var args []any
	if lib != "" {
		if _, err := tx.ExecContext(ctx, "DELETE FROM coverage_stats WHERE library=?", lib); err != nil {
			return err
		}
		where = " AND p.library=?"
		args = append(args, lib)
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO coverage_stats
 SELECT library,sum(copies),count(*),sum(size) FROM (
 SELECT p.library,e.size,count(*) copies FROM proofs p
 JOIN versions v ON v.library=p.library AND v.path=p.path AND v.stop IS NULL
 JOIN entries e ON e.library=v.library AND e.path=v.path AND e.start=v.start
 JOIN snapshots s ON s.seq=(SELECT max(seq) FROM snapshots WHERE library=p.library)
 WHERE p.stop IS NULL AND json_extract(p.proof,'$.blake3') IS NOT NULL AND json_extract(s.header,'$.mode')!='quick'`+where+`
 GROUP BY p.library,json_extract(p.proof,'$.blake3'),e.size
 ) GROUP BY library`, args...)
	return err
}

type Overview struct {
	library.Library
	scanner.Summary
	Status      string  `json:"status"`
	Imported    bool    `json:"imported"`
	Disabled    bool    `json:"disabled"`
	Retention   *int    `json:"retention"`
	Snapshot    string  `json:"snapshot_id,omitempty"`
	LastScan    *string `json:"last_scan"`
	Delivered   *string `json:"delivered_at,omitempty"`
	UniqueBytes int64   `json:"unique_verified_bytes"`
	Duplicates  int64   `json:"duplicates"`
	Unhashed    int64   `json:"unhashed"`
	Job         string  `json:"scan_id,omitempty"`
}

func (s *Store) Overview(ctx context.Context, lib string, limit, offset int) ([]Overview, error) {
	query := `SELECT l.id,l.name,l.kind,l.root,l.filesystem,l.relative,l.inode,l.exclusions,
 i.library IS NOT NULL,coalesce(d.disabled,0),d.retention,coalesce(s.id,''),
 json_extract(s.header,'$.captured_at'),json_extract(s.header,'$.delivered_at'),coalesce(s.totals,'{}'),
 coalesce(c.unique_bytes,0),coalesce(c.verified-c.distinct_content,0),coalesce(c.verified,0),coalesce(j.id,''),
 coalesce(bkt.connection,''),coalesce(bkt.endpoint,''),coalesce(bkt.bucket,''),coalesce(bkt.prefix,'')
 FROM libraries l LEFT JOIN s3_roots bkt ON bkt.library=l.id LEFT JOIN imports i ON i.library=l.id LEFT JOIN policies d ON d.library=l.id
 LEFT JOIN snapshots s ON s.seq=(SELECT max(seq) FROM snapshots WHERE library=l.id)
 LEFT JOIN coverage_stats c ON c.library=l.id
 LEFT JOIN server_jobs b ON b.library=l.id LEFT JOIN jobs j ON j.library=b.library`
	var args []any
	if lib != "" {
		query += " WHERE l.id=?"
		args = append(args, lib)
	}
	rows, err := s.db.QueryContext(ctx, query+" ORDER BY l.id LIMIT ? OFFSET ?", append(args, limit, offset)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Overview{}
	for rows.Next() {
		var o Overview
		var remote library.S3Root
		var totals, exclusions string
		var verified int64
		if err = rows.Scan(&o.ID, &o.Name, &o.Kind, &o.Root.Path, &o.Root.FS, &o.Root.Relative, &o.Root.Inode, &exclusions,
			&o.Imported, &o.Disabled, &o.Retention, &o.Snapshot, &o.LastScan, &o.Delivered, &totals, &o.UniqueBytes, &o.Duplicates, &verified, &o.Job,
			&remote.Connection, &remote.Endpoint, &remote.Bucket, &remote.Prefix); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(totals), &o.Summary); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(exclusions), &o.Exclusions); err != nil {
			return nil, err
		}
		if o.Kind == "s3" {
			o.S3 = &remote
		}
		o.Unhashed = o.Files - verified - o.Checksums
		switch {
		case o.Disabled:
			o.Status = "disabled"
		case o.Job != "":
			o.Status = "paused"
		case o.LastScan == nil:
			o.Status = "never_scanned"
		case o.Errors > 0:
			o.Status = "partial"
		default:
			o.Status = "complete"
		}
		items = append(items, o)
	}
	return items, rows.Err()
}

func (s *Store) Snapshots(ctx context.Context, lib string, limit, offset int) ([]Snapshot, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT seq,header,completed,pinned,totals FROM snapshots WHERE library=? ORDER BY seq DESC LIMIT ? OFFSET ?", lib, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Snapshot{}
	for rows.Next() {
		_, h, err := readSnapshot(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, h)
	}
	return items, rows.Err()
}
