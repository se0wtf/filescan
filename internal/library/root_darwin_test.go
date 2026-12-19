//go:build darwin

package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cleanRelative reports whether a relative root is a clean separator-prefixed
// path: no "." components, no duplicate separators, no trailing separator
// except for the filesystem root itself.
func cleanRelative(rel string) bool {
	if rel == "/" {
		return true
	}
	if !strings.HasPrefix(rel, "/") || strings.HasSuffix(rel, "/") {
		return false
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "." || part == ".." {
			return false
		}
	}
	return !strings.Contains(rel, "//")
}

// TestInspectRootCleanRelative verifies the filesystem root itself maps to
// the bare separator rather than "/." or an absolute path.
func TestInspectRootCleanRelative(t *testing.T) {
	root, err := Inspect("/")
	if err != nil {
		t.Fatal(err)
	}
	if root.Relative != "/" {
		t.Fatalf("filesystem root relative: got %q want %q", root.Relative, "/")
	}
}

// TestInspectFirmlinkPath verifies firmlinked paths such as /private/tmp
// establish a clean relative root. The previous mount-table walk failed here
// because the data volume's only mount entry does not prefix the firmlinked
// access path.
func TestInspectFirmlinkPath(t *testing.T) {
	base := filepath.Join("/tmp", "filescan-inspect-firmlink")
	if err := os.MkdirAll(base, 0700); err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(base)
	nested := filepath.Join(base, "nested")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}

	// /tmp is a symlink to the firmlinked /private/tmp on macOS.
	viaLink, err := Inspect(base)
	if err != nil {
		t.Fatalf("inspect through /tmp symlink: %v", err)
	}
	real, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	direct, err := Inspect(real)
	if err != nil {
		t.Fatalf("inspect resolved path: %v", err)
	}
	if viaLink != direct {
		t.Fatalf("symlinked and resolved inspections differ: %+v vs %+v", viaLink, direct)
	}
	for name, root := range map[string]Root{"symlinked": viaLink, "resolved": direct} {
		if !cleanRelative(root.Relative) {
			t.Fatalf("%s path has unclean relative root %q", name, root.Relative)
		}
	}

	// A nested directory keeps a clean, stable relative root.
	nestedRoot, err := Inspect(nested)
	if err != nil {
		t.Fatal(err)
	}
	if !cleanRelative(nestedRoot.Relative) {
		t.Fatalf("nested path has unclean relative root %q", nestedRoot.Relative)
	}
	if nestedRoot.FS != viaLink.FS {
		t.Fatalf("filesystem key changed within one volume: %q vs %q", nestedRoot.FS, viaLink.FS)
	}

	// Re-inspection is stable: the identity does not depend on the mount
	// location or the access path.
	again, err := Inspect(base)
	if err != nil {
		t.Fatal(err)
	}
	if again != viaLink {
		t.Fatalf("re-inspection changed identity: %+v vs %+v", again, viaLink)
	}
}

// TestInspectSymlinkResolution verifies root inspection resolves a symlinked
// root once and pins the resolved directory.
func TestInspectSymlinkResolution(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "target")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	viaLink, err := Inspect(link)
	if err != nil {
		t.Fatal(err)
	}
	direct, err := Inspect(target)
	if err != nil {
		t.Fatal(err)
	}
	if viaLink != direct {
		t.Fatalf("symlink root identity differs: %+v vs %+v", viaLink, direct)
	}
	if viaLink.Path != target {
		t.Fatalf("root path not resolved: got %q want %q", viaLink.Path, target)
	}
}
