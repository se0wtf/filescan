package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"path"
	"time"
	"unicode/utf8"

	"github.com/se0wtf/filescan/internal/scanner"
)

type Location struct {
	Path string `json:"path"`
	Raw  []byte `json:"path_bytes,omitempty"`
	Name string `json:"name"`
}

func Locate(raw string) Location {
	l := Location{Path: raw, Name: path.Base(raw)}
	if raw == "" {
		l.Name = "/"
	}
	if !utf8.ValidString(raw) {
		l.Raw = []byte(raw)
	}
	return l
}

type Child struct {
	Location
	Type     string    `json:"type"`
	Files    int64     `json:"files"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"mtime"`
}

// Split the next path component in bytes, including for non-UTF8 names.
// The BLOB range [dir/,dir0) excludes siblings with a common string prefix.
const directoryQuery = `WITH scoped AS (
 SELECT e.path,e.size,e.modified,instr(substr(e.path,?2+1),x'2f') slash
 FROM snapshots s JOIN entries e ON e.library=s.library
 JOIN versions v ON v.library=e.library AND v.path=e.path AND v.start=e.start
 WHERE s.id=?1 AND e.start<=s.seq AND (v.stop IS NULL OR v.stop>s.seq)
 %s
), children AS (
 SELECT *,CASE WHEN slash=0 THEN path ELSE substr(path,1,?2+slash-1) END child FROM scoped
)
SELECT child,slash>0 folder,count(*) files,sum(size) bytes,max(modified) latest
 FROM children GROUP BY child,folder ORDER BY `

func (s *Store) Directory(ctx context.Context, id, dir, sort string, desc, foldersOnly bool, limit, offset int) ([]Child, error) {
	column := map[string]string{"": "child", "name": "child", "size": "bytes", "files": "files", "mtime": "latest"}[sort]
	if column == "" {
		return nil, ErrSelection
	}
	if desc {
		column += " DESC"
	}
	bounds := ""
	args := []any{id, 0}
	if dir != "" {
		bounds = "AND e.path>=?3 AND e.path<?4"
		args = []any{id, len(dir) + 1, []byte(dir + "/"), []byte(dir + "0")}
	}
	if foldersOnly {
		bounds += " AND instr(substr(e.path,?2+1),x'2f')>0"
	}
	query := fmt.Sprintf(directoryQuery, bounds)
	rows, err := s.db.QueryContext(ctx, query+column+",child,folder LIMIT ? OFFSET ?", append(args, limit, offset)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Child{}
	for rows.Next() {
		var c Child
		var raw []byte
		var folder bool
		var mtime int64
		if err = rows.Scan(&raw, &folder, &c.Files, &c.Size, &mtime); err != nil {
			return nil, err
		}
		c.Location = Locate(string(raw))
		c.Type = "entry"
		if folder {
			c.Type = "directory"
		}
		c.Modified = time.Unix(mtime, 0).UTC()
		items = append(items, c)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if len(items) == 0 && offset == 0 {
		if dir != "" && !foldersOnly {
			return nil, sql.ErrNoRows
		}
		var found int
		err = s.db.QueryRowContext(ctx, "SELECT 1 FROM snapshots WHERE id=?", id).Scan(&found)
	}
	return items, err
}

func (s *Store) Entry(ctx context.Context, id, raw string) (Observation, error) {
	return readObservation(s.db.QueryRowContext(ctx, "SELECT s.seq,"+observationFields+`
 FROM snapshots s JOIN libraries l ON l.id=s.library
 JOIN versions v ON v.library=s.library AND v.start<=s.seq AND (v.stop IS NULL OR v.stop>s.seq)
 LEFT JOIN `+proofJoin+` WHERE s.id=? AND v.path=?`, id, []byte(raw)))
}

type PathEvent struct {
	ID       string    `json:"snapshot_id"`
	Captured string    `json:"captured_at"`
	Change   string    `json:"change"`
	From     *Location `json:"from,omitempty"`
	To       *Location `json:"to,omitempty"`
}

func (s *Store) PathHistory(ctx context.Context, lib, raw string, limit, offset int) ([]PathEvent, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT s.id,json_extract(s.header,'$.captured_at'),coalesce(c.kind,m.kind,'observed'),c.origin,m.path
 FROM snapshots s LEFT JOIN changes c ON c.seq=s.seq AND c.path=?2
 LEFT JOIN changes m ON m.seq=s.seq AND m.origin=?2
 LEFT JOIN versions v ON v.library=s.library AND v.path=?2 AND v.start<=s.seq AND (v.stop IS NULL OR v.stop>s.seq)
 WHERE s.library=?1 AND (v.record IS NOT NULL OR c.kind IS NOT NULL OR m.path IS NOT NULL)
 ORDER BY s.seq DESC LIMIT ? OFFSET ?`, lib, []byte(raw), limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := []PathEvent{}
	for rows.Next() {
		var e PathEvent
		var from, to []byte
		if err = rows.Scan(&e.ID, &e.Captured, &e.Change, &from, &to); err != nil {
			return nil, err
		}
		if from != nil {
			l := Locate(string(from))
			e.From = &l
		}
		if to != nil {
			l := Locate(string(to))
			e.To = &l
		}
		events = append(events, e)
	}
	return events, rows.Err()
}

func (s *Store) ScanErrors(ctx context.Context, id string, limit, offset int) ([]scanner.Record, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT v.record FROM snapshots s
 JOIN versions v ON v.library=s.library AND v.start<=s.seq AND (v.stop IS NULL OR v.stop>s.seq)
 WHERE s.id=? AND json_extract(v.record,'$.error') IS NOT NULL ORDER BY v.path LIMIT ? OFFSET ?`, id, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []scanner.Record{}
	for rows.Next() {
		var raw string
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		var record scanner.Record
		if err = json.Unmarshal([]byte(raw), &record); err != nil {
			return nil, err
		}
		items = append(items, record)
	}
	return items, rows.Err()
}

func (s *Store) Snapshot(ctx context.Context, id string) (Snapshot, error) {
	_, snap, err := readSnapshot(s.db.QueryRowContext(ctx, "SELECT seq,header,completed,pinned,totals FROM snapshots WHERE id=?", id))
	return snap, err
}
