package catalog

import (
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/se0wtf/filescan/internal/library"
	"golang.org/x/sys/unix"
)

// One scan per library per CLI process. Linux releases this byte-range
// lock on close or process death, even when no signal handler runs.
func (s *Store) claim(id string) error {
	key, err := uuid.Parse(id)
	if err != nil {
		return err
	}
	lock := unix.Flock_t{Type: unix.F_WRLCK, Start: int64(binary.BigEndian.Uint64(key[:8]) >> 1), Len: 1}
	if err = unix.FcntlFlock(s.lock.Fd(), unix.F_OFD_SETLK, &lock); err != nil {
		return fmt.Errorf("library already scanning: %w", err)
	}
	return nil
}

func (s *Store) Resume(ctx context.Context, id string, workers int, rate int64) (*Job, error) {
	return s.resume(ctx, id, workers, rate, false)
}

func (s *Store) ResumeServer(ctx context.Context, id string, workers int, rate int64) (*Job, error) {
	return s.resume(ctx, id, workers, rate, true)
}

func (s *Store) ServerCheckpoint(ctx context.Context, id string) (Header, error) {
	var raw string
	var h Header
	err := s.db.QueryRowContext(ctx, "SELECT header FROM jobs JOIN server_jobs USING(library) WHERE id=?", id).Scan(&raw)
	if err == nil {
		err = json.Unmarshal([]byte(raw), &h)
	}
	return h, err
}

func (s *Store) resume(ctx context.Context, id string, workers int, rate int64, server bool) (*Job, error) {
	var raw string
	var j Job
	err := s.db.QueryRowContext(ctx, "SELECT header,attempt FROM jobs WHERE id=? AND (library IN (SELECT library FROM server_jobs))=?", id, server).Scan(&raw, &j.attempt)
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal([]byte(raw), &j.Header); err != nil {
		return nil, err
	}
	if err = s.claim(j.Library.ID); err != nil {
		return nil, err
	}
	if j.Library.S3 == nil {
		r, err := library.Inspect(j.Library.Root.Path)
		if err != nil {
			return nil, err
		}
		j.Library.Root.MountID = r.MountID
		if r != j.Library.Root {
			return nil, errors.New("source identity changed since checkpoint")
		}
	}
	if workers != -1 {
		j.Workers = workers
	}
	if rate != -1 {
		j.Rate = rate
	}
	j.Scope, err = j.Scope.ResolveServer(j.Library.Kind)
	if err != nil {
		return nil, err
	}
	header, err := json.Marshal(j.Header)
	if err != nil {
		return nil, err
	}
	err = s.db.QueryRowContext(ctx, `UPDATE jobs SET control='',header=?,attempt=attempt+1 WHERE id=? AND attempt=?
 AND NOT EXISTS(SELECT 1 FROM policies WHERE library=jobs.library AND disabled=1) RETURNING attempt`, string(header), id, j.attempt).Scan(&j.attempt)
	if err != nil {
		return nil, err
	}
	if err = s.db.QueryRowContext(ctx, "SELECT directory,offline FROM destinations WHERE library=?", j.Library.ID).Scan(&j.Directory, &j.Offline); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	j.store = s
	return &j, nil
}

func (s *Store) Jobs(ctx context.Context, emit func(any) error) error {
	rows, err := s.db.QueryContext(ctx, "SELECT header,attempt,(SELECT count(*) FROM staged WHERE library=jobs.library) FROM jobs WHERE library NOT IN (SELECT library FROM server_jobs)")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var raw string
		var h struct {
			Header
			Attempt int   `json:"attempt"`
			Saved   int64 `json:"checkpoint_records"`
		}
		if err = rows.Scan(&raw, &h.Attempt, &h.Saved); err != nil {
			return err
		}
		if err = json.Unmarshal([]byte(raw), &h.Header); err != nil {
			return err
		}
		h.Type = "unfinished"
		if err = emit(h); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (s *Store) Interrupt(ctx context.Context, id string, cancel bool) error {
	return s.interrupt(ctx, id, cancel, false)
}

func (s *Store) InterruptServer(ctx context.Context, id string, cancel bool) error {
	return s.interrupt(ctx, id, cancel, true)
}

func (s *Store) interrupt(ctx context.Context, id string, cancel, server bool) error {
	stmt := "UPDATE jobs SET control='pause' WHERE id=?"
	if cancel {
		stmt = "DELETE FROM jobs WHERE id=?"
	}
	result, err := s.db.ExecContext(ctx, stmt+" AND (library IN (SELECT library FROM server_jobs))=?", id, server)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return errors.New("unknown or completed scan")
	}
	return nil
}

func (j *Job) Check(ctx context.Context) error {
	var control string
	err := j.store.db.QueryRowContext(ctx, "SELECT control FROM jobs WHERE id=? AND attempt=?", j.ID, j.attempt).Scan(&control)
	if errors.Is(err, sql.ErrNoRows) || control != "" {
		return context.Canceled
	}
	return err
}
