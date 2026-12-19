//go:build darwin

package library

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/google/uuid"
	"golang.org/x/sys/unix"
)

func Inspect(path string) (Root, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return Root{}, err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return Root{}, err
	}
	fd, err := unix.Open(real, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return Root{}, err
	}
	defer unix.Close(fd)
	st, err := StatFD(fd)
	if err != nil {
		return Root{}, err
	}
	var fs unix.Statfs_t
	if err = unix.Fstatfs(fd, &fs); err != nil {
		return Root{}, err
	}
	fsType := cString(fs.Fstypename[:])
	key := fmt.Sprintf("%s:%x:%x", fsType, fs.Fsid.Val[0], fs.Fsid.Val[1])
	if fsType == "apfs" {
		id, err := apfsVolumeUUID(fd)
		if err != nil {
			return Root{}, fmt.Errorf("cannot identify APFS volume: %w", err)
		}
		key = "apfs:" + id.String()
	} else if fs.Fsid.Val == [2]int32{} {
		key += fmt.Sprintf(":%d", st.MountID)
	}
	rel, err := mountPath(real, st.MountID)
	if err != nil {
		return Root{}, err
	}
	return Root{real, key, rel, st.Inode, st.MountID}, nil
}

// Darwin can recycle the device and fsid when another volume mounts.
// Read the persistent UUID from the pinned directory, even for subfolders.
// fgetattrlist packs a uint32 length followed by the requested UUID.
func apfsVolumeUUID(fd int) (uuid.UUID, error) {
	attrs := unix.Attrlist{
		Bitmapcount: unix.ATTR_BIT_MAP_COUNT,
		Volattr:     unix.ATTR_VOL_INFO | unix.ATTR_VOL_UUID,
	}
	var result struct {
		Length uint32
		ID     uuid.UUID
	}
	_, _, errno := syscall.Syscall6(unix.SYS_FGETATTRLIST, uintptr(fd),
		uintptr(unsafe.Pointer(&attrs)), uintptr(unsafe.Pointer(&result)),
		unsafe.Sizeof(result), 0, 0)
	if errno != 0 {
		return uuid.Nil, errno
	}
	if uintptr(result.Length) != unsafe.Sizeof(result) || result.ID == uuid.Nil {
		return uuid.Nil, errors.New("missing or invalid volume UUID")
	}
	return result.ID, nil
}

// mountPath returns the path relative to the filesystem root, prefixed with
// the separator to match the Linux format (where the result is relative to
// the filesystem root). The filesystem root is the highest ancestor directory
// on the same device: Darwin has no bind mounts, and firmlinks such as
// /private/tmp reach the data volume through directories whose parents sit on
// a different device, so walking up to the device boundary handles mounted
// volumes, nested mounts and firmlinked paths uniformly. The result is clean:
// the filesystem root itself maps to the bare separator.
func mountPath(path string, dev uint64) (string, error) {
	dir := path
	for {
		parent := filepath.Dir(dir)
		if parent != dir {
			var st unix.Stat_t
			if err := unix.Stat(parent, &st); err != nil {
				return "", err
			}
			if uint64(st.Dev) == dev {
				dir = parent
				continue
			}
		}
		// dir is the highest directory on this device: the filesystem root.
		rel, err := filepath.Rel(dir, path)
		if err != nil || !filepath.IsLocal(rel) {
			return "", errors.New("cannot establish filesystem mount identity")
		}
		if rel == "." {
			return string(filepath.Separator), nil
		}
		return string(filepath.Separator) + rel, nil
	}
}

// StatFD returns platform-neutral file metadata from a descriptor.
// On Darwin, st_dev serves as the mount identity (equivalent to Linux mnt_id).
func StatFD(fd int) (FileInfo, error) {
	var raw unix.Stat_t
	if err := unix.Fstat(fd, &raw); err != nil {
		return FileInfo{}, err
	}
	result := FileInfo{
		Inode:   raw.Ino,
		MountID: uint64(raw.Dev),
		Mode:    uint32(raw.Mode),
		Size:    uint64(raw.Size),
		Mtime:   time.Unix(raw.Mtim.Sec, raw.Mtim.Nsec).UTC(),
		Ctime:   time.Unix(raw.Ctim.Sec, raw.Ctim.Nsec).UTC(),
	}
	if raw.Btim.Sec != 0 || raw.Btim.Nsec != 0 {
		b := time.Unix(raw.Btim.Sec, raw.Btim.Nsec).UTC()
		result.Btime = &b
	}
	return result, nil
}

// cString converts a null-terminated byte array to a Go string.
func cString(buf []byte) string {
	if i := strings.IndexByte(string(buf), 0); i >= 0 {
		return string(buf[:i])
	}
	return string(buf)
}

// PathForFD returns the absolute path for a file descriptor using F_GETPATH.
func PathForFD(fd int) (string, error) {
	buf := make([]byte, 1024)
	_, _, errno := unix.Syscall(unix.SYS_FCNTL, uintptr(fd), uintptr(unix.F_GETPATH), uintptr(unsafe.Pointer(&buf[0])))
	if errno != 0 {
		return "", errno
	}
	return cString(buf), nil
}
