package scanner_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/se0wtf/filescan/internal/library"
	"github.com/se0wtf/filescan/internal/scanner"
	"golang.org/x/sys/unix"
)

func tree(t *testing.T, files map[string]string) library.Library {
	t.Helper()
	dir := t.TempDir()
	for path, data := range files {
		name := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	r, err := library.Inspect(dir)
	if err != nil {
		t.Fatal(err)
	}
	return library.Library{Root: r, Kind: "local"}
}

func collect(t *testing.T, l library.Library, scope scanner.Scope) (map[string]scanner.Record, scanner.Summary) {
	t.Helper()
	out := map[string]scanner.Record{}
	totals, err := scanner.Scan(t.Context(), l, scope, func(r scanner.Record) error { out[r.Path] = r; return nil })
	if err != nil {
		t.Fatal(err)
	}
	return out, totals
}
func TestQuickScope(t *testing.T) {
	l := tree(t, map[string]string{"empty": "", "p/a b\nλ": "abc", ".hidden/f": "x", "p/.cache": "x", "other/a.tmp": "x", "other/skip/f": "x", "other/keep": "text"})
	l.Kind = "network"
	l.Exclusions = []string{"other/skip"}
	dir := l.Root.Path
	if err := os.Link(dir+"/empty", dir+"/alias"); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(dir+"/pipe", 0600); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{"loop": dir, "outside": t.TempDir(), "broken": "absent"} {
		if err := os.Symlink(target, dir+"/"+name); err != nil {
			t.Fatal(err)
		}
	}
	scope := scanner.Scope{Exclude: []string{"*.tmp"}}
	entries, s := collect(t, l, scope)
	if len(entries) != 8 || s.Files != 4 || s.Errors != 0 || s.BytesRead != 0 || s.Bytes != 7 || s.Excluded != 4 {
		t.Fatal(s, entries)
	}
	for _, path := range []string{"p/a b\nλ", "empty", "alias", "other/keep"} {
		r := entries[path]
		if r.File == nil || r.File.BLAKE3 != "" || r.File.MD5 != "" {
			t.Fatal(path, r)
		}
	}
	if entries["empty"].File.Inode != entries["alias"].File.Inode {
		t.Fatal("lost hard link identity")
	}
	scope.IncludeHidden = true
	_, s = collect(t, l, scope)
	if s.Files != 6 {
		t.Fatal(s)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := scanner.Scan(ctx, l, scope, func(scanner.Record) error { return nil }); err == nil {
		t.Fatal("ignored cancellation")
	}
}

// Generated independently with Python blake3 1.0.12 and hashlib over
// bytes 0..255 repeated and truncated to the indicated length.
func TestHashVectors(t *testing.T) {
	vectors := []struct {
		size    int
		b3, md5 string
	}{
		{0, "af1349b9f5f9a1a6a0404dea36dcc9499bcb25c9adc112b7cc9a93cae41f3262", "d41d8cd98f00b204e9800998ecf8427e"},
		{262143, "e7bb8059e31200b4b99f7340dfa7823d4d9b8505294c3bc0699e13525d5330ac", "9e527972d081eeebae459715a9265397"},
		{262144, "b7db553d6c87096cf988bc6550f37b3f5d5f95537dd18ece86c047f97e786282", "d19215b1d714757e1fdb0060c52fd4c8"},
		{262145, "cf296e59091d2af677f6637d62d10ff3c4790adf8013367466db76e54262232b", "42694845d4287665264974a6c1ce7a02"},
		{16777217, "34d9d7f94334107b9ae81a8c1ea377c9bbe4db94c731e633405bdc131d312f95", "df1ce27355ef25dfa6d269d828f66a71"},
	}
	for _, v := range vectors {
		l := tree(t, nil)
		data := make([]byte, v.size)
		for i := range data {
			data[i] = byte(i)
		}
		if err := os.WriteFile(l.Root.Path+"/data.bin", data, 0600); err != nil {
			t.Fatal(err)
		}
		entries, s := collect(t, l, scanner.Scope{Mode: "full"})
		f := entries["data.bin"].File
		if f == nil || f.Extension != ".bin" || f.Size != uint64(v.size) || s.BytesRead != f.Size || f.Verified == nil || f.BLAKE3 != v.b3 || f.MD5 != v.md5 {
			t.Fatal(v.size, s, f)
		}
		quick, totals := collect(t, l, scanner.Scope{Mode: "quick"})
		q := quick["data.bin"].File
		if totals.BytesRead != 0 || q == nil || q.Verified != nil || q.MD5 != "" || q.BLAKE3 != "" || f.BLAKE3 != v.b3 || f.Verified == nil {
			t.Fatal(totals, q)
		}
	}
}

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

func TestRootChangeAndSinkFailure(t *testing.T) {
	l := tree(t, map[string]string{"file": "sample"})
	if _, err := scanner.Scan(t.Context(), l, scanner.Scope{}, func(scanner.Record) error { return os.ErrClosed }); err != os.ErrClosed {
		t.Fatal(err)
	}
	original := l.Root.Path
	_, err := scanner.Scan(t.Context(), l, scanner.Scope{}, func(scanner.Record) error {
		if err := os.Rename(original, original+"-moved"); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.RemoveAll(original + "-moved") })
		return os.Mkdir(original, 0700)
	})
	if err == nil {
		t.Fatal("root replacement went undetected")
	}
}

func TestParallelScan(t *testing.T) {
	files := map[string]string{}
	for i := range 320 {
		files[fmt.Sprintf("directory%d/%d", i%17, i)] = "abc"
	}
	l := tree(t, files)
	records, s := collect(t, l, scanner.Scope{Workers: 4, Mode: "full"})
	if s.Files != 320 || s.BytesRead != 960 || s.Errors != 0 || len(records) != 320 {
		t.Fatal(s)
	}
	for name := range files {
		if f := records[name].File; f == nil || f.MD5 != "900150983cd24fb0d6963f7d28e17f72" {
			t.Fatal(name, f)
		}
	}
	for _, scope := range []scanner.Scope{{Workers: 65}, {Rate: -1}} {
		if _, err := scanner.Scan(t.Context(), l, scope, func(scanner.Record) error { return nil }); err == nil {
			t.Fatal("invalid limit accepted", scope)
		}
	}
}

func TestSharedReadRate(t *testing.T) {
	l := tree(t, map[string]string{"a": "abc", "b": "def", "c": "ghi", "d": "jkl"})
	start := time.Now()
	_, s := collect(t, l, scanner.Scope{Workers: 4, Rate: 60})
	if s.BytesRead != 12 || time.Since(start) < 200*time.Millisecond {
		t.Fatal("workers exceeded aggregate rate", s)
	}
}
