//go:build linux

package catalog

import (
	"encoding/binary"
	"fmt"

	"github.com/google/uuid"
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

// Linux OFD locks are independent of the catalog flock.
func (s *Store) openClaims(string) error { return nil }
