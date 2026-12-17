package scanner

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"io"
	"time"

	"github.com/se0wtf/filescan/internal/library"
	"github.com/zeebo/blake3"
	"golang.org/x/sys/unix"
)

var errChanged = errors.New("file changed while hashing")

func verifyFile(ctx context.Context, src io.Reader, buf []byte, parent int, before unix.Statx_t, f *File) (uint64, error) {
	primary, secondary := blake3.New(), md5.New()
	var total uint64
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		n, err := src.Read(buf)
		total += uint64(n)
		if total > f.Size {
			return total, errChanged
		}
		primary.Write(buf[:n])
		secondary.Write(buf[:n])
		if err == io.EOF {
			break
		}
		if err != nil {
			return total, err
		}
	}
	if total != f.Size {
		return total, errChanged
	}
	fd, err := unix.Openat(parent, f.Name, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return total, err
	}
	defer unix.Close(fd)
	after, err := library.StatFD(fd)
	if err != nil {
		return total, err
	}
	if before.Mnt_id != after.Mnt_id || before.Ino != after.Ino || before.Size != after.Size ||
		before.Mtime != after.Mtime || before.Ctime != after.Ctime || before.Mode != after.Mode {
		return total, errChanged
	}
	verified := time.Now().UTC()
	f.Verified = &verified
	f.BLAKE3 = hex.EncodeToString(primary.Sum(nil))
	f.MD5 = hex.EncodeToString(secondary.Sum(nil))
	return total, nil
}
