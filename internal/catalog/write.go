package catalog

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

const scanWriteBudget = 2 * time.Minute

// WaitForWrites enables the CLI policy only for the active scan. The optional
// callback runs once per sustained wait, on the goroutine writing the batch.
func (j *Job) WaitForWrites(notify func()) {
	j.writeBudget = scanWriteBudget
	j.onWait = notify
}

// beginWrite retries only BEGIN IMMEDIATE. The returned transaction uses the
// caller's lifetime, independent of the deadline for acquiring the writer.
func (j *Job) beginWrite(ctx context.Context) (*sql.Tx, func(), error) {
	if j.writeBudget == 0 {
		tx, err := j.store.db.BeginTx(ctx, nil)
		return tx, func() {}, err
	}
	start := time.Now()
	deadline := start.Add(j.writeBudget)
	wait, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	notify := j.onWait
	delay := 10 * time.Millisecond
	for {
		conn, release, err := writerConn(wait, j.store.db)
		if err != nil {
			if ctx.Err() != nil {
				return nil, nil, context.Cause(ctx)
			}
			if wait.Err() != nil {
				return nil, nil, j.busyError(err)
			}
			return nil, nil, err
		}
		tx, err := conn.BeginTx(ctx, nil)
		if err == nil {
			if wait.Err() == nil {
				return tx, release, nil
			}
			tx.Rollback()
			release()
			if ctx.Err() != nil {
				return nil, nil, context.Cause(ctx)
			}
			return nil, nil, j.busyError(wait.Err())
		}
		release()
		if ctx.Err() != nil {
			return nil, nil, context.Cause(ctx)
		}
		var e *sqlite.Error
		busy := errors.As(err, &e) && e.Code()&0xff == sqlite3.SQLITE_BUSY
		if !busy {
			return nil, nil, err
		}
		if notify != nil && time.Since(start) >= 5*time.Second {
			notify()
			notify = nil
		}
		select {
		case <-wait.Done():
			if ctx.Err() != nil {
				return nil, nil, context.Cause(ctx)
			}
			return nil, nil, j.busyError(err)
		case <-time.After(delay):
			delay = min(delay*2, 200*time.Millisecond)
		}
	}
}

func (j *Job) busyError(err error) error {
	return fmt.Errorf("catalog busy for %s, retry with filescan resume %s: %w", j.writeBudget, j.ID, err)
}

// Use nonblocking SQLite acquisition so signals can interrupt the backoff.
// Return the connection to the pool with its original timeout, or discard it.
func writerConn(wait context.Context, db *sql.DB) (*sql.Conn, func(), error) {
	conn, err := db.Conn(wait)
	if err != nil {
		return nil, nil, err
	}
	var timeout int
	if err = conn.QueryRowContext(wait, "PRAGMA busy_timeout").Scan(&timeout); err != nil {
		conn.Close()
		return nil, nil, err
	}
	release := func() {
		if _, err := conn.ExecContext(context.Background(), fmt.Sprintf("PRAGMA busy_timeout=%d", timeout)); err != nil {
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
		conn.Close()
	}
	if _, err = conn.ExecContext(wait, "PRAGMA busy_timeout=0"); err != nil {
		release()
		return nil, nil, err
	}
	return conn, release, nil
}
