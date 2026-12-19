// Package library identifies filesystem roots without placing markers on disk.
package library

import (
	"errors"
	"os"
	"path/filepath"
	"time"
)

// Relative is measured from the filesystem root, including the source
// subdirectory of a bind mount. MountID is only valid for this scan.
type Root struct {
	Path     string `json:"path"`
	FS       string `json:"filesystem"`
	Relative string `json:"relative"`
	Inode    uint64 `json:"inode,string"`
	MountID  uint64 `json:"mount_id"`
}

// FileInfo is the platform-neutral file metadata used by the scanner.
// Platform-specific implementations fill this from statx (Linux) or
// fstat/fstatfs (Darwin).
type FileInfo struct {
	Inode   uint64
	MountID uint64
	Mode    uint32
	Size    uint64
	Mtime   time.Time
	Ctime   time.Time
	Btime   *time.Time
}

func (r Root) Check() error {
	now, err := Inspect(r.Path)
	if err != nil {
		return err
	}
	if now != r {
		return errors.New("root or mount changed during scan")
	}
	return nil
}

func Within(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && filepath.IsLocal(rel)
}
func (r Root) Contains(other Root) bool {
	return Within(r.Path, other.Path) || (r.FS == other.FS && (r.Inode == other.Inode || Within(r.Relative, other.Relative)))
}

// CoversOutput also checks a bind-mounted alias of an existing parent.
func (r Root) CoversOutput(path string) (bool, error) {
	if Within(r.Path, path) {
		return true, nil
	}
	for parent := filepath.Dir(path); ; parent = filepath.Dir(parent) {
		dir, err := Inspect(parent)
		if err == nil {
			return r.Contains(dir), nil
		}
		if !errors.Is(err, os.ErrNotExist) || parent == "/" {
			return false, err
		}
	}
}
