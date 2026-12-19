//go:build darwin

package scanner

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/se0wtf/filescan/internal/library"
	"golang.org/x/sys/unix"
)

// platformOpenRoot opens the root directory for traversal.
func platformOpenRoot(path string) (int, error) {
	return unix.Open(path, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
}

// platformPinEntry pins an entry without following symlinks or blocking.
// Darwin returns ELOOP for a final symlink with O_NOFOLLOW. Pin the
// link itself so the walker can classify and skip it without a scan error.
func platformPinEntry(parent int, name string) (int, error) {
	const flags = unix.O_EVTONLY | unix.O_NONBLOCK | unix.O_CLOEXEC
	fd, err := unix.Openat(parent, name, flags|unix.O_NOFOLLOW, 0)
	if errors.Is(err, unix.ELOOP) {
		return unix.Openat(parent, name, flags|unix.O_SYMLINK, 0)
	}
	return fd, err
}

// platformOpenDir opens a pinned directory descriptor for reading entries.
func platformOpenDir(pinned int) (int, error) {
	return unix.Openat(pinned, ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
}

// platformReopenRead reopens a pinned descriptor for reading file content.
// On Darwin, O_EVTONLY descriptors cannot be read from. We open by name
// relative to the parent and verify the inode matches the pinned entry.
func platformReopenRead(pinned int, parent int, name string) (*os.File, error) {
	fd, err := unix.Openat(parent, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	pinnedInfo, err := library.StatFD(pinned)
	if err != nil {
		unix.Close(fd)
		return nil, err
	}
	openedInfo, err := library.StatFD(fd)
	if err != nil {
		unix.Close(fd)
		return nil, err
	}
	if openedInfo.Inode != pinnedInfo.Inode || openedInfo.MountID != pinnedInfo.MountID {
		unix.Close(fd)
		return nil, errChanged
	}
	return os.NewFile(uintptr(fd), name), nil
}

// platformResolveBeneath opens a directory path beneath a pinned root,
// rejecting symlinks and mount crossings. Darwin has no openat2, so we
// walk each component with O_NOFOLLOW and verify the device has not changed.
func platformResolveBeneath(root int, path string) (int, error) {
	rootInfo, err := library.StatFD(root)
	if err != nil {
		return -1, err
	}
	cleaned := filepath.Clean(path)
	if cleaned == "." || cleaned == "" {
		return platformDupFD(root)
	}
	parts := strings.Split(cleaned, string(filepath.Separator))
	current, err := platformDupFD(root)
	if err != nil {
		return -1, err
	}
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		next, err := unix.Openat(current, part, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		unix.Close(current)
		if err != nil {
			return -1, err
		}
		info, err := library.StatFD(next)
		if err != nil {
			unix.Close(next)
			return -1, err
		}
		if info.MountID != rootInfo.MountID {
			unix.Close(next)
			return -1, errors.New("mount crossing detected")
		}
		current = next
	}
	return current, nil
}

// platformDupFD duplicates a descriptor with close-on-exec.
func platformDupFD(fd int) (int, error) {
	return unix.FcntlInt(uintptr(fd), unix.F_DUPFD_CLOEXEC, 0)
}

// platformVerifyEntry re-pins an entry by name for post-read verification.
func platformVerifyEntry(parent int, name string) (int, error) {
	return unix.Openat(parent, name, unix.O_EVTONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
}
