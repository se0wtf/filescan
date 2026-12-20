package catalog

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/se0wtf/filescan/internal/scanner"
)

var ErrEmpty = errors.New("empty replacement needs confirmation")

// PublishServer commits directly without creating a portable CLI inventory.
func (j *Job) PublishServer(ctx context.Context, summary scanner.Summary, keep int, confirmed bool) error {
	return j.publish(ctx, summary, keep, confirmed, time.Now().UTC(), "", Delivery{})
}

// Metadata and verification intervals are independent. An unchanged full
// verification advances the evidence without copying the entry. Quick views
// never join historical proofs into their current observations.
func (j *Job) publish(ctx context.Context, summary scanner.Summary, keep int, confirmed bool, finished time.Time, tmp string, d Delivery) error {
	if err := j.FlushContext(ctx); err != nil {
		return err
	}
	tx, release, err := j.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer release()
	defer tx.Rollback()
	lib := j.Library.ID
	if err = j.apply(ctx, tx, summary, confirmed, finished); err != nil {
		return err
	}
	if err = prune(ctx, tx, lib, keep); err != nil {
		return err
	}
	if err = refreshStats(ctx, tx, lib); err != nil {
		return err
	}
	if j.Library.S3 == nil {
		if err = j.Library.Root.Check(); err != nil {
			return err
		}
	}
	if tmp != "" {
		if err = queue(ctx, tx, tmp, d, j.Captured); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type Snapshot struct {
	Folders        FolderPaths      `json:"folders,omitempty"`
	SelectedTotals *scanner.Summary `json:"selected_totals,omitempty"`
	Header
	Completed time.Time       `json:"completed_at"`
	Pinned    bool            `json:"pinned"`
	Totals    scanner.Summary `json:"totals"`
}

func (s *Store) View(ctx context.Context, id string, emit func(any) error) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	seq, h, err := readSnapshot(tx.QueryRowContext(ctx, "SELECT seq,header,completed,pinned,totals FROM snapshots WHERE id=?", id))
	if err != nil {
		return err
	}
	if err = emit(h); err != nil {
		return err
	}
	return streamView(ctx, tx, seq, h, nil, func(r scanner.Record, first string) error {
		return emit(struct {
			scanner.Record
			First string    `json:"first_seen"`
			Last  time.Time `json:"last_seen"`
		}{r, first, h.Completed})
	})
}

// A subtree uses the same component-bounded BLOB range as directory browsing.
// Ancestor markers are looked up separately so a failed subtree read outside
// the range can still prevent an unjustified absence claim.
type viewRange struct {
	root      string
	ancestors []string
}

func streamView(ctx context.Context, tx reader, seq int64, h Snapshot, scope *viewRange, emit func(scanner.Record, string) error) error {
	args := []any{h.Library.ID, seq, h.Mode}
	bounds := ""
	if scope != nil {
		if scope.root != "" {
			bounds = " AND v.path>=?4 AND v.path<?5"
			args = append(args, []byte(scope.root+"/"), []byte(scope.root+"0"))
		} else {
			// JSON strings cannot round-trip arbitrary filesystem bytes.
			for i, dir := range scope.ancestors {
				scope.ancestors[i] = hex.EncodeToString([]byte(dir))
			}
			keys, err := json.Marshal(scope.ancestors)
			if err != nil {
				return err
			}
			bounds = ` AND v.path IN (SELECT unhex(value) FROM json_each(?4)) AND json_extract(v.record,'$.type') IN ('excluded','error')`
			args = append(args, string(keys))
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT v.record,p.proof,p.start,v.first_seen FROM versions v
 LEFT JOIN proofs p ON ?3!='quick' AND p.library=v.library AND p.path=v.path AND p.start<=?2 AND (p.stop IS NULL OR p.stop>?2)
 WHERE v.library=?1 AND v.start<=?2 AND (v.stop IS NULL OR v.stop>?2)`+bounds+" ORDER BY v.path", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var record, first string
		var proof sql.NullString
		var start sql.NullInt64
		if err = rows.Scan(&record, &proof, &start, &first); err != nil {
			return err
		}
		r, err := decodeRecord(record, proof, start, seq)
		if err != nil {
			return err
		}
		if err = emit(r, first); err != nil {
			return err
		}
	}
	return rows.Err()
}

func readSnapshot(row interface{ Scan(...any) error }) (int64, Snapshot, error) {
	var seq int64
	var h Snapshot
	var raw, completed, totals string
	err := row.Scan(&seq, &raw, &completed, &h.Pinned, &totals)
	if err == nil {
		err = json.Unmarshal([]byte(raw), &h.Header)
	}
	if err == nil {
		h.Completed, err = time.Parse(time.RFC3339Nano, completed)
	}
	if err == nil {
		err = json.Unmarshal([]byte(totals), &h.Totals)
	}
	return seq, h, err
}

func (s *Store) History(ctx context.Context, lib string, emit func(any) error) error {
	rows, err := s.db.QueryContext(ctx, "SELECT seq,header,completed,pinned,totals FROM snapshots WHERE library=? ORDER BY seq DESC", lib)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		_, h, err := readSnapshot(rows)
		if err != nil {
			return err
		}
		if err = emit(h); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (j *Job) apply(ctx context.Context, tx *sql.Tx, summary scanner.Summary, confirmed bool, finished time.Time) error {
	lib := j.Library.ID
	if summary.Files == 0 {
		if summary.Errors > 0 {
			return errors.New("incomplete enumeration, refusing an empty snapshot")
		}
		var populated bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM versions WHERE library=? AND stop IS NULL AND json_extract(record,'$.type')='entry')`, lib).Scan(&populated); err != nil {
			return err
		}
		if populated && !confirmed {
			return fmt.Errorf("%w: filescan resume %s --yes or filescan cancel %s", ErrEmpty, j.ID, j.ID)
		}
	}
	totals, err := json.Marshal(summary)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO snapshots(library,id,header,completed,totals)
 SELECT library,id,header,?,? FROM jobs WHERE id=? AND attempt=? AND control=''`, finished.Format(time.RFC3339Nano), string(totals), j.ID, j.attempt)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return errors.New("scan no longer active")
	}
	seq, err := result.LastInsertId()
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM staged WHERE library=? AND attempt<>?", lib, j.attempt); err != nil {
		return err
	}
	// An unchanged remote checksum carries no new verification timestamp.
	// Reuse its interval only when both the evidence and metadata agree.
	if j.Library.S3 != nil {
		_, err = tx.ExecContext(ctx, `UPDATE staged AS s SET fresh=0 WHERE s.library=? AND s.fresh=1
 AND EXISTS(SELECT 1 FROM versions v JOIN proofs p USING(library,path)
 WHERE v.library=s.library AND v.path=s.path AND v.stop IS NULL AND p.stop IS NULL
 AND s.record=v.record AND s.proof=p.proof)`, lib)
		if err != nil {
			return err
		}
	}
	if err = j.changes(ctx, tx, seq); err != nil {
		return err
	}
	for _, stmt := range []string{
		`UPDATE proofs AS p SET stop=?2 WHERE p.library=?1 AND p.stop IS NULL AND NOT EXISTS (
 SELECT 1 FROM staged s JOIN versions v USING(library,path)
 WHERE s.library=p.library AND s.path=p.path AND v.stop IS NULL AND s.record=v.record AND s.fresh=0)`,
		`UPDATE versions AS v SET stop=?2 WHERE v.library=?1 AND v.stop IS NULL AND NOT EXISTS (
 SELECT 1 FROM staged s WHERE s.library=v.library AND s.path=v.path AND s.record=v.record)`,
		`INSERT INTO versions(library,path,start,record,first_seen)
 SELECT s.library,s.path,?2,s.record,coalesce(v.first_seen, (SELECT completed FROM snapshots WHERE seq=?2))
 FROM staged s LEFT JOIN versions v ON v.library=s.library AND v.path=s.path AND v.stop=?2
 WHERE s.library=?1 AND NOT EXISTS(SELECT 1 FROM versions a WHERE a.library=s.library AND a.path=s.path AND a.stop IS NULL)`,
		`INSERT INTO proofs(library,path,start,proof) SELECT library,path,?2,proof FROM staged WHERE library=?1 AND fresh!=0`,
	} {
		if _, err = tx.ExecContext(ctx, stmt, lib, seq); err != nil {
			return err
		}
	}
	if err = indexVersions(ctx, tx, lib, seq); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM jobs WHERE id=?", j.ID); err != nil {
		return err
	}
	return nil
}

func decodeRecord(record string, proof sql.NullString, start sql.NullInt64, seq int64) (scanner.Record, error) {
	var err error
	var r scanner.Record
	if err = json.Unmarshal([]byte(record), &r); err != nil {
		return r, err
	}
	if proof.Valid && r.File != nil {
		if err = json.Unmarshal([]byte(proof.String), &r.File.Verification); err != nil {
			return r, err
		}
		r.File.Reused = r.File.Reused || start.Int64 != seq
	}
	return r, nil
}
