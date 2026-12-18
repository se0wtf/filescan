package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"unicode/utf8"
)

// Compare the completed staging set against the still-current intervals.
// A changed verification date by itself is not a content change.
func (j *Job) changes(ctx context.Context, tx *sql.Tx, seq int64) error {
	lib := j.Library.ID
	for _, stmt := range []string{
		`INSERT INTO changes(seq,path,kind,previous)
 SELECT ?2,s.path,
 CASE WHEN json_extract(s.record,'$.type')!='entry' THEN json_extract(s.record,'$.type')
 WHEN v.record IS NULL OR json_extract(v.record,'$.type')!='entry' THEN 'added'
 WHEN p.proof IS NOT NULL AND s.proof IS NOT NULL
 AND json_extract(p.proof,'$.blake3')!=json_extract(s.proof,'$.blake3')
 AND json_extract(v.record,'$.file.size')=json_extract(s.record,'$.file.size')
 AND json_extract(v.record,'$.file.mtime')=json_extract(s.record,'$.file.mtime') THEN 'unexpected'
 ELSE 'changed' END,p.proof
 FROM staged s LEFT JOIN versions v ON v.library=s.library AND v.path=s.path AND v.stop IS NULL
 LEFT JOIN proofs p ON p.library=s.library AND p.path=s.path AND p.stop IS NULL
 WHERE s.library=?1 AND (v.record IS NOT s.record OR (p.proof IS NOT NULL AND s.proof IS NOT NULL
 AND (json_extract(p.proof,'$.blake3')!=json_extract(s.proof,'$.blake3') OR json_extract(p.proof,'$.md5')!=json_extract(s.proof,'$.md5'))))`,
		// A quick scan can observe changed ctime and end the active proof
		// before the next verification. Compare against the last retained
		// proof in the same uninterrupted observation of this path.
		`INSERT INTO changes(seq,path,kind,previous)
 SELECT ?2,s.path,'unexpected',p.proof
 FROM staged s JOIN versions v ON v.library=s.library AND v.path=s.path AND v.stop IS NULL
 JOIN proofs p ON p.library=s.library AND p.path=s.path AND p.start=(
 SELECT max(start) FROM proofs WHERE library=s.library AND path=s.path)
 JOIN versions prior ON prior.library=p.library AND prior.path=p.path AND prior.start<=p.start AND prior.stop=p.stop
 WHERE s.library=?1 AND s.fresh=1 AND p.stop IS NOT NULL AND prior.first_seen=v.first_seen
 AND json_extract(p.proof,'$.blake3')!=json_extract(s.proof,'$.blake3')
 AND json_extract(prior.record,'$.file.size')=json_extract(s.record,'$.file.size')
 AND json_extract(prior.record,'$.file.mtime')=json_extract(s.record,'$.file.mtime')
 ON CONFLICT(seq,path) DO UPDATE SET kind=excluded.kind,previous=excluded.previous`,
		`INSERT INTO changes(seq,path,kind,previous)
 SELECT ?2,v.path,'removed',p.proof FROM versions v
 LEFT JOIN proofs p ON p.library=v.library AND p.path=v.path AND p.stop IS NULL
 WHERE v.library=?1 AND v.stop IS NULL AND json_extract(v.record,'$.type')='entry'
 AND NOT EXISTS (SELECT 1 FROM staged s WHERE s.library=v.library AND s.path=v.path)`,
	} {
		if _, err := tx.ExecContext(ctx, stmt, lib, seq); err != nil {
			return err
		}
	}
	var missing bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM changes WHERE seq=? AND kind='removed')", seq).Scan(&missing); err != nil || !missing {
		return err
	}
	// An excluded or unreadable subtree cannot establish any deletions.
	// In byte order, descendants of x lie in [x/, x0).
	rows, err := tx.QueryContext(ctx, "SELECT path FROM staged WHERE library=? AND json_extract(record,'$.type')!='entry'", lib)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var path []byte
		if err = rows.Scan(&path); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "DELETE FROM changes WHERE seq=? AND kind='removed' AND path>=? AND path<?", seq, append(path, '/'), append([]byte(string(path)), '0')); err != nil {
			return err
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}

	// A path may be absent from the traversal entirely when its new
	// exclusion coincides with a rename or removal outside FileScan.
	if !j.IncludeHidden || len(j.Exclude)+len(j.Library.Exclusions) > 0 {
		if err = j.filterMissing(ctx, tx, seq); err != nil {
			return err
		}
	}

	// Objects have no inodes.
	if j.Library.S3 != nil {
		return nil
	}
	// Only pair unique removals and additions with the same inode and
	// compatible content evidence. Ambiguous hard links remain separate.
	_, err = tx.ExecContext(ctx, `WITH candidates AS (
 SELECT c.path,c.kind, json_extract(coalesce(s.record,v.record),'$.file.inode') inode,
 json_extract(coalesce(s.proof,c.previous),'$.blake3') digest,
 json_extract(coalesce(s.record,v.record),'$.file.size') size,
 json_extract(coalesce(s.record,v.record),'$.file.mtime') mtime
 FROM changes c
 LEFT JOIN versions v ON v.library=?1 AND v.path=c.path AND v.stop IS NULL
 LEFT JOIN staged s ON s.library=?1 AND s.path=c.path
 WHERE c.seq=?2 AND c.kind IN ('added','removed')
 ), pairs AS (
 SELECT max(path) FILTER(WHERE kind='removed') origin,max(path) FILTER(WHERE kind='added') dest
 FROM candidates GROUP BY inode,size,mtime
 HAVING count(*)=2 AND count(DISTINCT digest)<=1 AND count(DISTINCT kind)=2
 )
 UPDATE changes AS c SET kind='moved',origin=pairs.origin FROM pairs WHERE c.seq=?2 AND c.path=pairs.dest`, lib, seq)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM changes WHERE seq=?1 AND kind='removed' AND path IN
 (SELECT origin FROM changes WHERE seq=?1 AND kind='moved')`, seq)
	return err
}

type Change struct {
	Path     string          `json:"path"`
	Raw      []byte          `json:"path_bytes,omitempty"`
	Kind     string          `json:"kind"`
	From     string          `json:"from,omitempty"`
	FromRaw  []byte          `json:"from_bytes,omitempty"`
	Previous json.RawMessage `json:"previous,omitempty"`
	Current  json.RawMessage `json:"current,omitempty"`
}

func (s *Store) Changes(ctx context.Context, id string, emit func(any) error) error {
	var seq int64
	if err := s.db.QueryRowContext(ctx, "SELECT seq FROM snapshots WHERE id=?", id).Scan(&seq); err != nil {
		return err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT c.path,c.kind,c.origin,c.previous,p.proof FROM changes c
 JOIN snapshots h ON h.seq=c.seq LEFT JOIN proofs p ON p.library=h.library AND p.path=c.path AND p.start<=h.seq
 AND (p.stop IS NULL OR p.stop>h.seq) AND json_extract(h.header,'$.mode')!='quick'
 WHERE c.seq=? AND h.id=? ORDER BY c.path`, seq, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var c Change
		var path, from, prior, current []byte
		if err = rows.Scan(&path, &c.Kind, &from, &prior, &current); err != nil {
			return err
		}
		c.Path, c.From = string(path), string(from)
		if !utf8.Valid(path) {
			c.Raw = path
		}
		if !utf8.Valid(from) {
			c.FromRaw = from
		}
		c.Previous, c.Current = prior, current
		if err = emit(c); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (j *Job) filterMissing(ctx context.Context, tx *sql.Tx, seq int64) error {
	after := []byte{}
	for {
		rows, err := tx.QueryContext(ctx, "SELECT path FROM changes WHERE seq=? AND kind='removed' AND path>? ORDER BY path LIMIT 512", seq, after)
		if err != nil {
			return err
		}
		var batch [][]byte
		for rows.Next() {
			var path []byte
			if err = rows.Scan(&path); err != nil {
				rows.Close()
				return err
			}
			batch = append(batch, path)
		}
		if err = rows.Err(); err != nil {
			return err
		}
		for _, path := range batch {
			if j.Scope.Excluded(string(path), j.Library.Exclusions) {
				if _, err = tx.ExecContext(ctx, "UPDATE changes SET kind='excluded',previous=NULL WHERE seq=? AND path=?", seq, path); err != nil {
					return err
				}
			}
			after = path
		}
		if len(batch) < 512 {
			return nil
		}
	}
}
