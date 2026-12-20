package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/se0wtf/filescan/internal/library"
	"github.com/se0wtf/filescan/internal/scanner"
)

type Header struct {
	Delivered *time.Time      `json:"delivered_at,omitempty"`
	Type      string          `json:"type"`
	ID        string          `json:"scan_id"`
	Library   library.Library `json:"library"`
	Captured  time.Time       `json:"captured_at"`
	scanner.Scope
}

type Job struct {
	Directory string
	Offline   bool
	Header
	store       *Store
	attempt     int
	batch       []scanner.Record
	lastFlush   time.Time
	writeBudget time.Duration
	onWait      func()
}

func (s *Store) Start(ctx context.Context, l library.Library, scope scanner.Scope, directory string, offline bool) (*Job, error) {
	return s.start(ctx, l, scope, directory, offline, false)
}

func (s *Store) StartServer(ctx context.Context, l library.Library, scope scanner.Scope) (*Job, error) {
	return s.start(ctx, l, scope, "", false, true)
}

func (s *Store) start(ctx context.Context, l library.Library, scope scanner.Scope, directory string, offline, server bool) (*Job, error) {
	if err := s.claim(l.ID); err != nil {
		return nil, err
	}
	h := Header{Type: "scope", ID: uuid.NewString(), Library: l, Captured: time.Now().UTC(), Scope: scope}
	header, err := json.Marshal(h)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `INSERT INTO jobs(library,id,header,attempt) SELECT id,?,?,1 FROM libraries WHERE id=?
 AND NOT EXISTS(SELECT 1 FROM policies WHERE library=? AND disabled=1)`, h.ID, string(header), l.ID, l.ID)
	if err != nil {
		return nil, err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return nil, errors.New("library disabled or removed")
	}
	if server {
		_, err = tx.ExecContext(ctx, "INSERT INTO server_jobs VALUES(?)", l.ID)
	} else {
		_, err = tx.ExecContext(ctx, "INSERT INTO destinations VALUES(?,?,?)", l.ID, directory, offline)
	}
	if err != nil {
		return nil, err
	}
	return &Job{Header: h, store: s, attempt: 1, Directory: directory, Offline: offline}, tx.Commit()
}

// Checkpoints are private to the scan. On resume each observed path must
// match its pinned file metadata again before we can use a saved digest.
func (j *Job) Lookup(path string, f scanner.File) (scanner.Verification, error) {
	key := []byte(path)
	if j.attempt > 1 {
		row := j.store.db.QueryRow(`SELECT record,proof,fresh FROM staged
 WHERE library=? AND path=? AND attempt<? AND proof IS NOT NULL`, j.Library.ID, key, j.attempt)
		saved, err := matchingProof(row, f)
		if err != nil || saved.Verified != nil {
			saved.Checkpoint = true
			return saved, err
		}
	}
	if j.Mode != "incremental" {
		return scanner.Verification{}, nil
	}
	row := j.store.db.QueryRow(`SELECT v.record,p.proof,0 FROM versions v JOIN proofs p USING(library,path)
 WHERE v.library=? AND v.path=? AND v.stop IS NULL AND p.stop IS NULL`, j.Library.ID, key)
	return matchingProof(row, f)
}

func matchingProof(row *sql.Row, f scanner.File) (scanner.Verification, error) {
	var result scanner.Verification
	var record, proof string
	var fresh bool
	err := row.Scan(&record, &proof, &fresh)
	if errors.Is(err, sql.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	var old scanner.Record
	if err = json.Unmarshal([]byte(record), &old); err != nil {
		return result, err
	}
	if !matches(f, old.File) {
		return result, nil
	}
	if err = json.Unmarshal([]byte(proof), &result.Evidence); err != nil {
		return result, err
	}
	if result.Verified == nil || len(result.BLAKE3) != 64 || len(result.MD5) != 32 {
		return scanner.Verification{}, nil
	}
	result.Reused = !fresh
	return result, nil
}

func matches(f scanner.File, old *scanner.File) bool {
	return old != nil && f.Inode == old.Inode && f.Size == old.Size && f.Modified.Equal(old.Modified) && f.Changed.Equal(old.Changed) &&
		((f.Born == nil && old.Born == nil) || (f.Born != nil && old.Born != nil && f.Born.Equal(*old.Born)))
}

func (j *Job) Stage(r scanner.Record) error {
	return j.StageContext(context.Background(), r)
}

func (j *Job) StageContext(ctx context.Context, r scanner.Record) error {
	j.batch = append(j.batch, r)
	if len(j.batch) >= 256 || time.Since(j.lastFlush) >= time.Second {
		return j.FlushContext(ctx)
	}
	return nil
}

func (j *Job) Flush() error {
	return j.FlushContext(context.Background())
}

func (j *Job) FlushContext(ctx context.Context) error {
	if len(j.batch) == 0 {
		return nil
	}
	tx, release, err := j.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer release()
	defer tx.Rollback()
	var current bool
	if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM jobs WHERE library=? AND id=? AND attempt=?)", j.Library.ID, j.ID, j.attempt).Scan(&current); err != nil {
		return err
	}
	if !current {
		return context.Canceled
	}
	stmt, err := tx.Prepare(`INSERT INTO staged(library,path,attempt,record,proof,fresh) VALUES(?,?,?,?,?,?)
 ON CONFLICT(library,path) DO UPDATE SET attempt=excluded.attempt, record=excluded.record,proof=excluded.proof,fresh=excluded.fresh`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, r := range j.batch {
		var proof any
		var fresh bool
		if r.File != nil {
			f := *r.File
			if f.Verified != nil || f.Object != nil && f.MD5 != "" {
				b, e := json.Marshal(f.Evidence)
				if e != nil {
					return e
				}
				proof = string(b)
				fresh = !f.Reused
			}
			f.Verification = scanner.Verification{}
			r.File = &f
		}
		key := []byte(r.Path)
		if r.RawPath != nil {
			// Preserve the original bytes in the key and path_bytes. Canonical
			// JSON uses the same replacement characters as the receiving decoder.
			r.Path = string([]rune(r.Path))
			r.Error = string([]rune(r.Error))
			if r.File != nil {
				r.File.Name = string([]rune(r.File.Name))
				r.File.Extension = string([]rune(r.File.Extension))
			}
		}
		record, e := json.Marshal(r)
		if e != nil {
			return e
		}
		if _, err = stmt.Exec(j.Library.ID, key, j.attempt, string(record), proof, fresh); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	j.batch = j.batch[:0]
	j.lastFlush = time.Now()
	return nil
}
