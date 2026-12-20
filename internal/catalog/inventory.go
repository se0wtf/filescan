package catalog

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/se0wtf/filescan/internal/scanner"
)

const InventoryVersion = 1
const MaxInventory int64 = 256 << 30

const manifestDDL = "CREATE TABLE manifest (header TEXT NOT NULL, finished TEXT NOT NULL, totals TEXT NOT NULL, confirmed INTEGER NOT NULL, completed INTEGER NOT NULL) STRICT"
const entriesDDL = "CREATE TABLE entries (path BLOB PRIMARY KEY, record TEXT NOT NULL, proof TEXT, fresh INTEGER NOT NULL) STRICT, WITHOUT ROWID"

type Delivery struct {
	ID       string `json:"scan_id"`
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Digest   string `json:"sha256"`
	Result   string `json:"result,omitempty"`
	Accepted string `json:"accepted_at,omitempty"`
}

func (s *Store) ProtectOutput(file string, roots []string) error {
	if err := s.CheckDestination(file); err != nil {
		return err
	}
	return protect(file, roots)
}

func (s *Store) Transfers(ctx context.Context, pendingOnly bool, emit func(Delivery) error) error {
	rows, err := s.db.QueryContext(ctx, `SELECT id,path,size,digest,result,coalesce(accepted,'') FROM outbox
 WHERE accepted IS NULL OR (?=0 AND id=(SELECT id FROM outbox WHERE accepted IS NOT NULL ORDER BY accepted DESC LIMIT 1))
 ORDER BY accepted,captured,id`, pendingOnly)
	if err != nil {
		return err
	}
	defer rows.Close()
	// Release the SQLite read snapshot before potentially long transfers.
	var batch []Delivery
	for rows.Next() {
		var d Delivery
		if err = rows.Scan(&d.ID, &d.Path, &d.Size, &d.Digest, &d.Result, &d.Accepted); err != nil {
			return err
		}
		batch = append(batch, d)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for _, d := range batch {
		if err = emit(d); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) SaveResult(ctx context.Context, d Delivery) error {
	_, err := s.db.ExecContext(ctx, "UPDATE outbox SET accepted=nullif(?,''),result=? WHERE id=? AND digest=? AND accepted IS NULL", d.Accepted, d.Result, d.ID, d.Digest)
	return err
}

func FileDigest(ctx context.Context, src io.Reader) (string, error) {
	hash := sha256.New()
	buf := make([]byte, 256<<10)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, err := src.Read(buf)
		hash.Write(buf[:n])
		if err == io.EOF {
			return hex.EncodeToString(hash.Sum(nil)), nil
		}
		if err != nil {
			return "", err
		}
	}
}

// Build the standalone database before opening the catalog's publication
// transaction. Only rows revisited on this resume attempt are eligible.
func (j *Job) export(ctx context.Context, tmp string, totals scanner.Summary, finished time.Time, confirmed bool) error {
	db, err := connect(tmp, "rw")
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, manifestDDL+";"+entriesDDL+";PRAGMA application_id=1179861840;PRAGMA user_version=1;"); err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, "INSERT INTO entries VALUES (?,?,?,?)")
	if err != nil {
		return err
	}
	defer stmt.Close()
	rows, err := j.store.db.QueryContext(ctx, `SELECT path,record,proof,fresh FROM staged WHERE library=? AND attempt=? ORDER BY path`, j.Library.ID, j.attempt)
	if err != nil {
		return err
	}
	defer rows.Close()
	var count int64
	for rows.Next() {
		var path []byte
		var record string
		var proof sql.NullString
		var fresh bool
		if err = rows.Scan(&path, &record, &proof, &fresh); err != nil {
			return err
		}
		if _, err = stmt.ExecContext(ctx, path, record, proof, fresh); err != nil {
			return err
		}
		count++
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if count != totals.Files+totals.Excluded+totals.Errors {
		return errors.New("inconsistent staged inventory")
	}
	header, err := json.Marshal(j.Header)
	if err != nil {
		return err
	}
	summary, err := json.Marshal(totals)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO manifest VALUES(?,?,?,?,1)", string(header), finished.Format(time.RFC3339Nano), string(summary), confirmed); err != nil {
		return err
	}
	return tx.Commit()
}

func (j *Job) Finalize(ctx context.Context, summary scanner.Summary, keep int, confirmed bool) (Delivery, error) {
	d := Delivery{ID: j.ID}
	if err := j.FlushContext(ctx); err != nil {
		return d, err
	}
	if err := j.store.ProtectOutput(filepath.Join(j.Directory, ".output"), []string{j.Library.Root.Path}); err != nil {
		return d, err
	}
	tmp, err := os.CreateTemp(j.Directory, ".partial-*")
	if err != nil {
		return d, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	finished := time.Now().UTC()
	if err = j.export(ctx, tmp.Name(), summary, finished, confirmed); err != nil {
		return d, err
	}
	st, err := tmp.Stat()
	if err != nil {
		return d, err
	}
	d.Size = st.Size()
	if d.Size > MaxInventory {
		return d, errors.New("inventory exceeds transfer size limit")
	}
	d.Digest, err = FileDigest(ctx, tmp)
	if err != nil {
		return d, err
	}
	d.Path = filepath.Join(j.Directory, j.ID+"-"+uuid.NewString()+".filescan")
	return d, j.publish(ctx, summary, keep, confirmed, finished, tmp.Name(), d)
}

func queue(ctx context.Context, tx *sql.Tx, tmp string, d Delivery, captured time.Time) error {
	if _, err := tx.ExecContext(ctx, "INSERT INTO outbox(id,path,size,digest,captured) VALUES(?,?,?,?,?)", d.ID, d.Path, d.Size, d.Digest, captured.UnixNano()); err != nil {
		return err
	}
	if err := os.Link(tmp, d.Path); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(d.Path))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
