//go:build darwin

package catalog

import (
	"encoding/binary"
	"fmt"

	"github.com/google/uuid"
	"golang.org/x/sys/unix"
)

// One scan per library per CLI process. Darwin lacks F_OFD_SETLK, so we
// use F_SETLK with the same byte-range layout. Locks are released on
// process death. The catalog lock file stays open for the process lifetime,
// so POSIX per-process semantics are equivalent here.
func (s *Store) claim(id string) error {
	key, err := uuid.Parse(id)
	if err != nil {
		return err
	}
	lock := unix.Flock_t{Type: unix.F_WRLCK, Start: int64(binary.BigEndian.Uint64(key[:8]) >> 1), Len: 1}
	if err = unix.FcntlFlock(s.lock.Fd(), unix.F_SETLK, &lock); err != nil {
		return fmt.Errorf("library already scanning: %w", err)
	}
	return nil
}
