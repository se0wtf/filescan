//go:build linux

package scanner_test

import (
	"os"
	"testing"

	"github.com/se0wtf/filescan/internal/scanner"
	"golang.org/x/sys/unix"
)

func watch(t *testing.T, path string, mask uint32) int {
	t.Helper()
	fd, err := unix.InotifyInit1(unix.IN_NONBLOCK | unix.IN_CLOEXEC)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { unix.Close(fd) })
	if _, err = unix.InotifyAddWatch(fd, path, mask); err != nil {
		t.Fatal(err)
	}
	return fd
}

func TestReadOnly(t *testing.T) {
	l := tree(t, map[string]string{"inside": "abc"})
	outside := tree(t, map[string]string{"outside": "never read"})
	if err := os.Symlink(outside.Root.Path+"/outside", l.Root.Path+"/link"); err != nil {
		t.Fatal(err)
	}
	mutation := watch(t, l.Root.Path, unix.IN_CREATE|unix.IN_DELETE|unix.IN_MOVE|unix.IN_MODIFY|unix.IN_ATTRIB|unix.IN_CLOSE_WRITE)
	link := watch(t, outside.Root.Path+"/outside", unix.IN_OPEN|unix.IN_ACCESS)
	file := watch(t, l.Root.Path+"/inside", unix.IN_OPEN|unix.IN_CLOSE_NOWRITE)
	var events [1024]byte
	quiet := func(fd int) {
		t.Helper()
		if n, err := unix.Read(fd, events[:]); err != unix.EAGAIN {
			t.Fatalf("unexpected filesystem activity: %d bytes, %v", n, err)
		}
	}
	l.Kind = "external"
	entries, s := collect(t, l, scanner.Scope{})
	if s.Files != 1 || s.BytesRead != 3 || entries["inside"].File.BLAKE3 != "6437b3ac38465133ffb63b75273a8db548c558465d79db03fd359c6cd5bd9d85" {
		t.Fatal(s)
	}
	if n, err := unix.Read(file, events[:]); err != nil || n != 2*unix.SizeofInotifyEvent {
		t.Fatal("expected a single open/close", n, err)
	}
	l.Kind = "network"
	collect(t, l, scanner.Scope{})
	quiet(file)
	quiet(link)
	quiet(mutation)
	// Positive control, performed by the test only.
	if err := os.WriteFile(l.Root.Path+"/control", nil, 0600); err != nil {
		t.Fatal(err)
	}
	if n, err := unix.Read(mutation, events[:]); err != nil || n <= 0 {
		t.Fatal("missed control mutation")
	}
}
