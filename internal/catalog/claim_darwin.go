//go:build darwin

package catalog

import (
	"encoding/binary"
	"fmt"
	"os"

	"github.com/google/uuid"
	"golang.org/x/sys/unix"
)

// Darwin checks POSIX byte-range locks against whole-file flock locks.
// Keep claims on a separate protected inode for the lifetime of the CLI.
func (s *Store) openClaims(path string) error {
	f, err := os.OpenFile(path+".claims", os.O_CREATE|os.O_RDWR|unix.O_NOFOLLOW, 0600)
	if err != nil {
		return err
	}
	s.claims = f
	return nil
}

func (s *Store) claim(id string) error {
	key, err := uuid.Parse(id)
	if err != nil {
		return err
	}
	lock := unix.Flock_t{Type: unix.F_WRLCK, Start: int64(binary.BigEndian.Uint64(key[:8]) >> 1), Len: 1}
	if err = unix.FcntlFlock(s.claims.Fd(), unix.F_SETLK, &lock); err != nil {
		return fmt.Errorf("library already scanning: %w", err)
	}
	return nil
}
