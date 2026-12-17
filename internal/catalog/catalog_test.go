package catalog_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/se0wtf/filescan/internal/catalog"
)

func TestRestartAndRecovery(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "store.db")
	ctx := context.Background()
	open := func() *catalog.Store {
		s, err := catalog.Open(file, nil)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	if err := s.SetRetention(ctx, 42); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(dir, "safe.db")
	if err := catalog.Backup(file, backup, nil); err != nil {
		t.Fatal(err)
	}
	if err := catalog.Restore(file, backup, nil); err == nil {
		t.Fatal("restore while running")
	}
	s.Close()
	s = open()
	if got, e := s.Retention(ctx); e != nil || got != 42 {
		t.Fatal(got, e)
	}
	if err := s.SetRetention(ctx, 99); err != nil {
		t.Fatal(err)
	}
	s.Close()
	broken := filepath.Join(dir, "truncated")
	if err := os.WriteFile(broken, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := catalog.Restore(file, broken, nil); err == nil {
		t.Fatal("accepted corrupt backup")
	}
	s = open()
	if got, e := s.Retention(ctx); e != nil || got != 99 {
		t.Fatal(got, e)
	}
	s.Close()
	if err := catalog.Restore(file, backup, nil); err != nil {
		t.Fatal(err)
	}
	s = open()
	defer s.Close()
	if got, e := s.Retention(ctx); e != nil || got != 42 {
		t.Fatal(got, e)
	}
}

func TestOfflineBackupAndRestore(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "store.db")
	s, err := catalog.Open(file, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(dir, "copy.db")
	if err = catalog.Backup(file, backup, nil); err != nil {
		t.Fatal(err)
	}
	if err = catalog.Restore(file, backup, nil); err != nil {
		t.Fatal(err)
	}
}

func TestProtectedRoots(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "drive")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(dir, "alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{root, alias} {
		path := filepath.Join(d, "generated", "db")
		if s, err := catalog.Open(path, []string{root}); err == nil {
			s.Close()
			t.Fatal("opened protected path")
		}
		if err := catalog.EnsureToken(path, []string{root}); err == nil {
			t.Fatal("wrote token under source")
		}
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Fatal("source mutated")
	}
}

func TestBackupDoesNotClaimCatalogPaths(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "store.db")
	s, err := catalog.Open(file, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{".token", "-wal", "-shm", "-journal"} {
		if err = catalog.Backup(file, file+suffix, nil); err == nil {
			t.Fatalf("used reserved path %s", suffix)
		}
	}
}
