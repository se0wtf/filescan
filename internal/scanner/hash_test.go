package scanner

import (
	"errors"
	"io"
	"os"
	"testing"

	"github.com/se0wtf/filescan/internal/library"
)

type editedReader struct {
	io.Reader
	edit func()
}

func (r *editedReader) Read(b []byte) (int, error) {
	n, err := r.Reader.Read(b)
	if r.edit != nil {
		r.edit()
		r.edit = nil
	}
	return n, err
}

func TestEditBetweenReads(t *testing.T) {
	dir := t.TempDir()
	name := dir + "/data"
	if err := os.WriteFile(name, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	src, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	parent, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	fd := int(parent.Fd())
	before, err := library.StatFD(int(src.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	// Replace the name between two reads of the pinned original. Even if
	// size and mtime match, neither digest is evidence for the new path.
	reader := &editedReader{src, func() {
		if err := os.WriteFile(dir+"/next", []byte("replaced"), 0600); err != nil {
			t.Fatal(err)
		}
		m := timestamp(before.Mtime)
		if err := os.Chtimes(dir+"/next", m, m); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(dir+"/next", name); err != nil {
			t.Fatal(err)
		}
	}}
	file := File{Name: "data", Size: before.Size}
	n, err := verifyFile(t.Context(), reader, make([]byte, 4), fd, before, &file)
	if n != 8 || !errors.Is(err, errChanged) || file.BLAKE3 != "" || file.MD5 != "" || file.Verified != nil {
		t.Fatal(n, err, file)
	}
}

func TestBenchmarkRangesAndChangedSample(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"} {
		path := dir + "/" + name
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(path, 100_000_000); err != nil {
			t.Fatal(err)
		}
	}
	r, err := library.Inspect(dir)
	if err != nil {
		t.Fatal(err)
	}
	files, err := sampleFiles(t.Context(), library.Library{Root: r, Kind: "local"}, Scope{})
	if err != nil || len(files) != 8 {
		t.Fatal(len(files), err)
	}
	for _, f := range files {
		if f.length != 64_000_000 {
			t.Fatal(f.length)
		}
	}
	parent, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	if err := os.Truncate(dir+"/"+files[0].path, 1); err != nil {
		t.Fatal(err)
	}
	if err := trial(t.Context(), int(parent.Fd()), files[:1], 1); !errors.Is(err, errChanged) {
		t.Fatal(err)
	}
}
