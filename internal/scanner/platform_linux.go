//go:build linux

package scanner

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// platformOpenRoot opens the root directory for traversal.
func platformOpenRoot(path string) (int, error) {
	return unix.Open(path, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
}

// platformPinEntry pins an entry without following symlinks or blocking.
// The returned descriptor supports library.StatFD but may not be readable.
func platformPinEntry(parent int, name string) (int, error) {
	return unix.Openat(parent, name, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
}

// platformOpenDir opens a pinned directory descriptor for reading entries.
func platformOpenDir(pinned int) (int, error) {
	return unix.Openat(pinned, ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
}

// platformReopenRead reopens a pinned descriptor for reading file content.
// On Linux, /proc/self/fd/N reopens the same pinned inode for reading.
func platformReopenRead(pinned int, parent int, name string) (*os.File, error) {
	return os.Open(fmt.Sprintf("/proc/self/fd/%d", pinned))
}

// platformResolveBeneath opens a directory path beneath a pinned root,
// rejecting symlinks and mount crossings.
func platformResolveBeneath(root int, path string) (int, error) {
	return unix.Openat2(root, path, &unix.OpenHow{
		Flags:   unix.O_PATH | unix.O_DIRECTORY | unix.O_CLOEXEC,
		Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_XDEV,
	})
}

// platformDupFD duplicates a descriptor with close-on-exec.
func platformDupFD(fd int) (int, error) {
	return unix.FcntlInt(uintptr(fd), unix.F_DUPFD_CLOEXEC, 0)
}

// platformVerifyEntry re-pins an entry by name for post-read verification.
func platformVerifyEntry(parent int, name string) (int, error) {
	return unix.Openat(parent, name, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
}
