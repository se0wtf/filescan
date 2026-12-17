package catalog_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/se0wtf/filescan/internal/catalog"
	"github.com/se0wtf/filescan/internal/library"
)

func TestRegistration(t *testing.T) {
	dir := t.TempDir()
	drive := filepath.Join(dir, "photos")
	if err := os.MkdirAll(filepath.Join(drive, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "catalog.db")
	store, err := catalog.Open(file, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	root, err := library.Inspect(drive)
	if err != nil {
		t.Fatal(err)
	}
	requested := library.Library{Name: "Photos", Kind: "network", Root: root, Exclusions: []string{"*.tmp"}}
	first, err := store.Register(ctx, requested)
	if err != nil || first.ID == "" {
		t.Fatal(first, err)
	}
	store.Close()
	store, err = catalog.Open(file, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	got, err := store.Register(ctx, library.Library{Root: root})
	if err != nil || got.ID != first.ID || got.Kind != "network" || len(got.Exclusions) != 1 {
		t.Fatal(got, err)
	}
	for _, path := range []string{dir, filepath.Join(drive, "nested")} {
		other, e := library.Inspect(path)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = store.Register(ctx, library.Library{Root: other}); e == nil {
			t.Fatal("overlap accepted", path)
		}
	}
	moved := root
	moved.Path = "/different-mount"
	if _, err = store.Register(ctx, library.Library{Root: moved}); err == nil {
		t.Fatal("moved root was not confirmed")
	}
	if _, err = store.Register(ctx, library.Library{Root: moved, ID: first.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Register(ctx, library.Library{Root: root, ID: first.ID}); err != nil {
		t.Fatal(err)
	}
	if err = catalog.Backup(file, filepath.Join(drive, "backup.db"), nil); err == nil {
		t.Fatal("backup allowed in library")
	}
	backup := filepath.Join(dir, "snapshot.db")
	if err = catalog.Backup(file, backup, nil); err != nil {
		t.Fatal(err)
	}
	if err = catalog.Restore(filepath.Join(drive, "state", "db"), backup, nil); err == nil {
		t.Fatal("restore inside library")
	}
	if _, err = os.Stat(filepath.Join(drive, "state")); !os.IsNotExist(err) {
		t.Fatal("restore touched source")
	}
	root.Inode++
	if _, err = store.Register(ctx, library.Library{Root: root}); err == nil {
		t.Fatal("replacement accepted")
	}
}
