package library_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/se0wtf/filescan/internal/library"
)

func TestRecognizeAndPreventOverlap(t *testing.T) {
	dir := t.TempDir()
	for _, p := range []string{"photos/2020", "photos-old"} {
		if err := os.MkdirAll(filepath.Join(dir, p), 0700); err != nil {
			t.Fatal(err)
		}
	}
	inspect := func(s string) library.Root {
		r, err := library.Inspect(filepath.Join(dir, s))
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	a := inspect("photos")
	if err := os.Symlink(a.Path, filepath.Join(dir, "alias")); err != nil {
		t.Fatal(err)
	}
	if a != inspect("alias") {
		t.Fatal("alias changed identity")
	}
	if !a.Contains(inspect("photos/2020")) || !inspect("").Contains(a) || a.Contains(inspect("photos-old")) {
		t.Fatal("incorrect overlap")
	}
	old := a
	if err := os.Rename(a.Path, a.Path+".gone"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(a.Path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := old.Check(); err == nil {
		t.Fatal("accepted a replacement mount directory")
	}
}
