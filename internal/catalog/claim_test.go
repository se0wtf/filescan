package catalog

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

func TestIndependentLibraryClaims(t *testing.T) {
	const first = "11111111-1111-4111-8111-111111111111"
	const other = "22222222-2222-4222-8222-222222222222"
	path := os.Getenv("FILESCAN_TEST_CLAIM_PATH")
	child := path != ""
	if !child {
		path = filepath.Join(t.TempDir(), "catalog.db")
	}
	s, err := Open(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if child {
		if err := s.claim(first); !errors.Is(err, syscall.EAGAIN) && !errors.Is(err, syscall.EACCES) {
			t.Fatalf("expected contention, got %v", err)
		}
		if err := s.claim(other); err != nil {
			t.Fatal(err)
		}
		if f, err := lockCatalog(path, nil, true); err == nil {
			f.Close()
			t.Fatal("exclusive maintenance during scan")
		}
		return
	}
	if err := s.claim(first); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestIndependentLibraryClaims$")
	cmd.Env = append(os.Environ(), "FILESCAN_TEST_CLAIM_PATH="+path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if err := s.claim(other); err != nil {
		t.Fatal(err)
	}
}
