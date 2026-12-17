package catalog

import (
	"context"
	"database/sql"
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// OpenInventory checks the portable format even for queued paths. When
// retrying, verify that the bytes still match the original queue entry.
// The caller reads chunks from this same descriptor and closes it.
func OpenInventory(ctx context.Context, d *Delivery) (*os.File, error) {
	f, err := os.OpenFile(d.Path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, errors.New("inventory unavailable")
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || (d.ID != "" && d.Size != st.Size()) {
		f.Close()
		return nil, ErrInventory
	}
	var id string
	err = readInventory(ctx, d.Path, func(m manifest, _ *sql.Conn) error { id = m.ID; return nil })
	after, e := os.Lstat(d.Path)
	if err != nil || e != nil || !os.SameFile(st, after) {
		f.Close()
		return nil, ErrInventory
	}
	digest, err := FileDigest(ctx, f)
	if err != nil || d.ID != "" && (d.ID != id || d.Digest != digest) {
		f.Close()
		return nil, ErrInventory
	}
	d.ID, d.Size, d.Digest = id, st.Size(), digest
	return f, nil
}

func (s *Store) Incoming(ctx context.Context, id string) (Delivery, error) {
	d := Delivery{ID: id}
	if !validID(id) {
		return d, ErrInventory
	}
	err := s.db.QueryRowContext(ctx, `SELECT digest,size,accepted FROM receipts WHERE id=?1
 UNION ALL SELECT digest,size,'' FROM incoming WHERE id=?1 LIMIT 1`, id).Scan(&d.Digest, &d.Size, &d.Accepted)
	return d, err
}

func (s *Store) BeginDelivery(ctx context.Context, d Delivery) (Delivery, error) {
	if !validID(d.ID) || !validHex(d.Digest, 64) || d.Size < 4096 || d.Size > MaxInventory {
		return d, ErrInventory
	}
	existing, err := s.Incoming(ctx, d.ID)
	if err == nil {
		if existing.Digest != d.Digest || existing.Size != d.Size {
			return d, ErrConflict
		}
		return existing, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return d, err
	}
	_, err = s.db.ExecContext(ctx, "INSERT INTO incoming VALUES(?,?,?)", d.ID, d.Digest, d.Size)
	return d, err
}

// RejectDelivery releases an invalid, unpublished attempt. Committed IDs
// are permanently bound to their digest in receipts.
func (s *Store) RejectDelivery(ctx context.Context, d Delivery) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM incoming WHERE id=? AND digest=?", d.ID, d.Digest)
	return err
}
