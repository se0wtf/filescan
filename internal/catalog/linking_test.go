package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/se0wtf/filescan/internal/library"
	"github.com/se0wtf/filescan/internal/scanner"
)

// seedImported creates a library that appears as an imported (server-side)
// library with one completed snapshot, returning the library and snapshot IDs.
func seedImported(t *testing.T, ctx context.Context, s *Store, dir, name, kind string, exclusions []string, includeHidden bool) (string, string, library.Root) {
	t.Helper()
	root, err := library.Inspect(dir)
	if err != nil {
		t.Fatal(err)
	}
	l, err := s.Register(ctx, library.Library{Name: name, Kind: kind, Root: root, Exclusions: exclusions})
	if err != nil {
		t.Fatal(err)
	}
	scanDir := t.TempDir()
	job, err := s.Start(ctx, l, scanner.Scope{Mode: "full", Workers: 1, IncludeHidden: includeHidden}, scanDir, false)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	f := &scanner.File{Name: "file.txt", Size: 4}
	f.Evidence = scanner.Evidence{BLAKE3: "ab", MD5: "cd", Verified: &now}
	if err = job.Stage(scanner.Record{Type: "entry", Path: "file.txt", File: f}); err != nil {
		t.Fatal(err)
	}
	if _, err = job.Finalize(ctx, scanner.Summary{Files: 1, BytesRead: 4}, 10, false); err != nil {
		t.Fatal(err)
	}
	// Mark the library as imported (server-side perspective).
	if _, err = s.db.ExecContext(ctx, "INSERT INTO imports VALUES(?)", l.ID); err != nil {
		t.Fatal(err)
	}
	return l.ID, job.ID, root
}

func TestListEligibleLibraries(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	s, err := Open(filepath.Join(dir, "catalog.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	// Imported local library: eligible.
	eligibleDir := filepath.Join(dir, "eligible")
	if err = os.Mkdir(eligibleDir, 0700); err != nil {
		t.Fatal(err)
	}
	eligibleID, _, _ := seedImported(t, ctx, s, eligibleDir, "Eligible", "local", nil, false)

	// Non-imported local library: not eligible (no imports row).
	localDir := filepath.Join(dir, "local")
	if err = os.Mkdir(localDir, 0700); err != nil {
		t.Fatal(err)
	}
	localRoot, err := library.Inspect(localDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Register(ctx, library.Library{Name: "Local", Kind: "local", Root: localRoot}); err != nil {
		t.Fatal(err)
	}

	// Imported but disabled: not eligible.
	disabledDir := filepath.Join(dir, "disabled")
	if err = os.Mkdir(disabledDir, 0700); err != nil {
		t.Fatal(err)
	}
	disabledID, _, _ := seedImported(t, ctx, s, disabledDir, "Disabled", "local", nil, false)
	if err = s.Disable(ctx, disabledID, true); err != nil {
		t.Fatal(err)
	}

	libs, err := s.ListEligibleLibraries(ctx, 64, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(libs) != 1 || libs[0].ID != eligibleID {
		t.Fatalf("expected only eligible library, got %+v", libs)
	}
	if libs[0].Name != "Eligible" || libs[0].Kind != "local" {
		t.Fatalf("unexpected fields: %+v", libs[0])
	}
	if libs[0].LastScanDate == nil {
		t.Fatal("expected last scan date")
	}

	// Pagination: offset past the end returns nothing.
	libs, err = s.ListEligibleLibraries(ctx, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(libs) != 0 {
		t.Fatalf("expected empty page, got %+v", libs)
	}
}

func TestGetLibraryScopeEligibility(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	s, err := Open(filepath.Join(dir, "catalog.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	eligibleDir := filepath.Join(dir, "eligible")
	if err = os.Mkdir(eligibleDir, 0700); err != nil {
		t.Fatal(err)
	}
	eligibleID, snapID, _ := seedImported(t, ctx, s, eligibleDir, "Eligible", "external", []string{"*.tmp"}, true)

	// Eligible library returns its scope.
	scope, err := s.GetLibraryScope(ctx, eligibleID)
	if err != nil {
		t.Fatal(err)
	}
	if scope.SnapshotID != snapID {
		t.Fatalf("snapshot: got %s want %s", scope.SnapshotID, snapID)
	}
	if !scope.IncludeHidden {
		t.Fatal("expected include_hidden=true")
	}
	if len(scope.Exclusions) != 1 || scope.Exclusions[0] != "*.tmp" {
		t.Fatalf("exclusions: %+v", scope.Exclusions)
	}

	// Unknown library: rejected.
	if _, err = s.GetLibraryScope(ctx, "nonexistent"); err == nil {
		t.Fatal("accepted unknown library")
	}

	// Non-imported library: rejected.
	localDir := filepath.Join(dir, "local")
	if err = os.Mkdir(localDir, 0700); err != nil {
		t.Fatal(err)
	}
	localRoot, err := library.Inspect(localDir)
	if err != nil {
		t.Fatal(err)
	}
	local, err := s.Register(ctx, library.Library{Name: "Local", Kind: "local", Root: localRoot})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.GetLibraryScope(ctx, local.ID); err == nil {
		t.Fatal("accepted non-imported library")
	}

	// Disabled imported library: rejected.
	disabledDir := filepath.Join(dir, "disabled")
	if err = os.Mkdir(disabledDir, 0700); err != nil {
		t.Fatal(err)
	}
	disabledID, _, _ := seedImported(t, ctx, s, disabledDir, "Disabled", "local", nil, false)
	if err = s.Disable(ctx, disabledID, true); err != nil {
		t.Fatal(err)
	}
	if _, err = s.GetLibraryScope(ctx, disabledID); err == nil {
		t.Fatal("accepted disabled library")
	}
}

func TestAuthorizeRoot(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	s, err := Open(filepath.Join(dir, "catalog.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	libDir := filepath.Join(dir, "lib")
	if err = os.Mkdir(libDir, 0700); err != nil {
		t.Fatal(err)
	}
	libID, snapID, originalRoot := seedImported(t, ctx, s, libDir, "Lib", "external", nil, false)

	// A different root identity for the alternate.
	altDir := filepath.Join(dir, "alt")
	if err = os.Mkdir(altDir, 0700); err != nil {
		t.Fatal(err)
	}
	altRoot, err := library.Inspect(altDir)
	if err != nil {
		t.Fatal(err)
	}

	// Authorize the alternate root.
	if err = s.AuthorizeRoot(ctx, libID, altRoot, "external", snapID); err != nil {
		t.Fatal(err)
	}
	// Idempotent: repeating succeeds.
	if err = s.AuthorizeRoot(ctx, libID, altRoot, "external", snapID); err != nil {
		t.Fatal(err)
	}

	// Stale snapshot rejected.
	if err = s.AuthorizeRoot(ctx, libID, altRoot, "external", "stale-snapshot"); err == nil {
		t.Fatal("accepted stale snapshot")
	}
	// Kind mismatch rejected.
	if err = s.AuthorizeRoot(ctx, libID, altRoot, "network", snapID); err == nil {
		t.Fatal("accepted kind mismatch")
	}
	// Ineligible library rejected.
	if err = s.AuthorizeRoot(ctx, "nonexistent", altRoot, "external", snapID); err == nil {
		t.Fatal("accepted ineligible library")
	}

	// Verify root authorization via the internal helper.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	authorized, err := rootAuthorized(ctx, tx, libID, "external", originalRoot.FS, originalRoot.Relative, fmt.Sprint(originalRoot.Inode))
	if err != nil || !authorized {
		t.Fatal("original root not authorized", authorized, err)
	}
	authorized, err = rootAuthorized(ctx, tx, libID, "external", altRoot.FS, altRoot.Relative, fmt.Sprint(altRoot.Inode))
	if err != nil || !authorized {
		t.Fatal("alternate root not authorized", authorized, err)
	}
	otherDir := filepath.Join(dir, "other")
	if err = os.Mkdir(otherDir, 0700); err != nil {
		t.Fatal(err)
	}
	otherRoot, err := library.Inspect(otherDir)
	if err != nil {
		t.Fatal(err)
	}
	authorized, err = rootAuthorized(ctx, tx, libID, "external", otherRoot.FS, otherRoot.Relative, fmt.Sprint(otherRoot.Inode))
	if err != nil {
		t.Fatal(err)
	}
	if authorized {
		t.Fatal("unregistered root was authorized")
	}
}

func TestLinkLibraryBToA(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	s, err := Open(filepath.Join(dir, "catalog.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	// Create local library B by scanning a root.
	rootDir := filepath.Join(dir, "drive")
	if err = os.Mkdir(rootDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(rootDir, "file.txt"), []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := library.Inspect(rootDir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Register(ctx, library.Library{Name: "B", Kind: "local", Root: root})
	if err != nil {
		t.Fatal(err)
	}
	jobB, err := s.Start(ctx, b, scanner.Scope{Mode: "full", Workers: 1}, t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	f := &scanner.File{Name: "file.txt", Size: 4}
	f.Evidence = scanner.Evidence{BLAKE3: "ab", MD5: "cd", Verified: &now}
	if err = jobB.Stage(scanner.Record{Type: "entry", Path: "file.txt", File: f}); err != nil {
		t.Fatal(err)
	}
	if _, err = jobB.Finalize(ctx, scanner.Summary{Files: 1, BytesRead: 4}, 10, false); err != nil {
		t.Fatal(err)
	}

	// Link the same root to remote library A.
	const aID = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	if err = s.LinkLibrary(ctx, aID, "A", "external", root, []string{"*.log"}, true); err != nil {
		t.Fatal(err)
	}

	// B must be archived (disabled) but still present for history.
	var bDisabled bool
	if err = s.db.QueryRowContext(ctx, "SELECT disabled FROM policies WHERE library=?", b.ID).Scan(&bDisabled); err != nil {
		t.Fatal(err)
	}
	if !bDisabled {
		t.Fatal("B was not archived")
	}

	// B's history must be intact.
	var snapCount int
	if err = s.db.QueryRowContext(ctx, "SELECT count(*) FROM snapshots WHERE library=?", b.ID).Scan(&snapCount); err != nil {
		t.Fatal(err)
	}
	if snapCount != 1 {
		t.Fatalf("B snapshots: got %d want 1", snapCount)
	}

	// The includeHidden preference must be persisted for A.
	hidden, err := s.LibraryIncludeHidden(ctx, aID)
	if err != nil || !hidden {
		t.Fatalf("includeHidden: %v %v", hidden, err)
	}

	// A future Register at the same root must resolve to A, not "ambiguous".
	resolved, err := s.Register(ctx, library.Library{Root: root})
	if err != nil {
		t.Fatalf("register after link: %v", err)
	}
	if resolved.ID != aID {
		t.Fatalf("resolved to %s, want %s", resolved.ID, aID)
	}

	// B must not be resolvable for new scans (disabled).
	if _, err = s.Register(ctx, library.Library{Root: root, ID: b.ID}); err == nil {
		t.Fatal("archived B accepted for new scan")
	}
}

func TestLinkLibraryRefusals(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	s, err := Open(filepath.Join(dir, "catalog.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	rootDir := filepath.Join(dir, "drive")
	if err = os.MkdirAll(filepath.Join(rootDir, "sub"), 0700); err != nil {
		t.Fatal(err)
	}
	root, err := library.Inspect(rootDir)
	if err != nil {
		t.Fatal(err)
	}

	// Existing library B at this root with an unfinished job.
	b, err := s.Register(ctx, library.Library{Name: "B", Kind: "local", Root: root})
	if err != nil {
		t.Fatal(err)
	}
	job, err := s.Start(ctx, b, scanner.Scope{Mode: "full", Workers: 1}, t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	// Link must refuse: B has an unfinished job.
	const aID = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	if err = s.LinkLibrary(ctx, aID, "A", "external", root, nil, false); err == nil {
		t.Fatal("linked over unfinished job")
	}
	// Cancel the job, then link succeeds.
	if err = s.Interrupt(ctx, job.ID, true); err != nil {
		t.Fatal(err)
	}
	if err = s.LinkLibrary(ctx, aID, "A", "external", root, nil, false); err != nil {
		t.Fatal(err)
	}

	// Overlapping root must be refused.
	otherDir := filepath.Join(dir, "other")
	if err = os.Mkdir(otherDir, 0700); err != nil {
		t.Fatal(err)
	}
	otherRoot, err := library.Inspect(otherDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Register(ctx, library.Library{Name: "Other", Kind: "local", Root: otherRoot}); err != nil {
		t.Fatal(err)
	}
	// Try to link a parent of "other" to a different UUID.
	parentRoot, err := library.Inspect(dir)
	if err != nil {
		t.Fatal(err)
	}
	const cID = "cccccccc-cccc-cccc-cccc-cccccccccccc"
	if err = s.LinkLibrary(ctx, cID, "C", "local", parentRoot, nil, false); err == nil {
		t.Fatal("linked overlapping parent root")
	}

	// Conflicting binding: A is already bound to rootDir, try a different root.
	if err = s.LinkLibrary(ctx, aID, "A", "external", otherRoot, nil, false); err == nil {
		t.Fatal("rebound A to a different root")
	}
}

func TestLinkLibraryPersistsScope(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	s, err := Open(filepath.Join(dir, "catalog.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	rootDir := filepath.Join(dir, "drive")
	if err = os.Mkdir(rootDir, 0700); err != nil {
		t.Fatal(err)
	}
	root, err := library.Inspect(rootDir)
	if err != nil {
		t.Fatal(err)
	}

	const aID = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	if err = s.LinkLibrary(ctx, aID, "A", "external", root, []string{"*.tmp", "cache/"}, true); err != nil {
		t.Fatal(err)
	}

	// Exclusions must be persisted on the library.
	var patterns string
	if err = s.db.QueryRowContext(ctx, "SELECT exclusions FROM libraries WHERE id=?", aID).Scan(&patterns); err != nil {
		t.Fatal(err)
	}
	var exclusions []string
	if err = json.Unmarshal([]byte(patterns), &exclusions); err != nil {
		t.Fatal(err)
	}
	if len(exclusions) != 2 || exclusions[0] != "*.tmp" || exclusions[1] != "cache/" {
		t.Fatalf("exclusions: %+v", exclusions)
	}

	// includeHidden must be persisted.
	hidden, err := s.LibraryIncludeHidden(ctx, aID)
	if err != nil || !hidden {
		t.Fatalf("includeHidden: %v %v", hidden, err)
	}

	// Re-linking with different scope updates the preference.
	if err = s.LinkLibrary(ctx, aID, "A", "external", root, []string{"*.tmp"}, false); err != nil {
		t.Fatal(err)
	}
	hidden, err = s.LibraryIncludeHidden(ctx, aID)
	if err != nil || hidden {
		t.Fatalf("includeHidden after update: %v %v", hidden, err)
	}

	// Unknown library has no preference.
	hidden, err = s.LibraryIncludeHidden(ctx, "nonexistent")
	if err != nil || hidden {
		t.Fatalf("unknown library: %v %v", hidden, err)
	}
}

// Ensure the migration applies cleanly on a fresh database and that the
// schema check accepts the new table.
func TestMigration008(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "catalog.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var version int
	if err = s.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 8 {
		t.Fatalf("user_version: got %d want 8", version)
	}
	var count int
	if err = s.db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name='library_scope'").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatal("library_scope table missing")
	}
}

// TestPreflightLink verifies the local preflight that runs before any remote
// authorization: it reports the prior association and refuses unfinished
// jobs, overlapping roots and conflicting target bindings.
func TestPreflightLink(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	s, err := Open(filepath.Join(dir, "catalog.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	rootDir := filepath.Join(dir, "drive")
	if err = os.Mkdir(rootDir, 0700); err != nil {
		t.Fatal(err)
	}
	root, err := library.Inspect(rootDir)
	if err != nil {
		t.Fatal(err)
	}
	const aID = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"

	// No prior association: preflight succeeds with an empty report.
	pre, err := s.PreflightLink(ctx, aID, root)
	if err != nil {
		t.Fatal(err)
	}
	if pre.ExistingID != "" {
		t.Fatalf("unexpected existing association %q", pre.ExistingID)
	}

	// Register local library B at this root: preflight reports it.
	b, err := s.Register(ctx, library.Library{Name: "B", Kind: "local", Root: root})
	if err != nil {
		t.Fatal(err)
	}
	pre, err = s.PreflightLink(ctx, aID, root)
	if err != nil {
		t.Fatal(err)
	}
	if pre.ExistingID != b.ID || pre.ExistingName != "B" {
		t.Fatalf("prior association: got %+v want B/%s", pre, b.ID)
	}

	// An unfinished job on B refuses the preflight.
	job, err := s.Start(ctx, b, scanner.Scope{Mode: "full", Workers: 1}, t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PreflightLink(ctx, aID, root); err == nil {
		t.Fatal("preflight should refuse an unfinished job on the replaced library")
	}
	if err = s.Interrupt(ctx, job.ID, true); err != nil {
		t.Fatal(err)
	}

	// A target UUID already bound to a different root refuses the preflight.
	otherDir := filepath.Join(dir, "other-drive")
	if err = os.Mkdir(otherDir, 0700); err != nil {
		t.Fatal(err)
	}
	otherRoot, err := library.Inspect(otherDir)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.LinkLibrary(ctx, aID, "A", "external", otherRoot, nil, false); err != nil {
		t.Fatal(err)
	}
	if _, err = s.PreflightLink(ctx, aID, root); err == nil {
		t.Fatal("preflight should refuse a target bound to a different root")
	}

	// Re-linking the same root to the same target converges (idempotent).
	pre, err = s.PreflightLink(ctx, aID, otherRoot)
	if err != nil {
		t.Fatal(err)
	}
	if pre.ExistingID != aID {
		t.Fatalf("idempotent retry: got existing %q want %s", pre.ExistingID, aID)
	}

	// A root overlapping another active library refuses the preflight.
	// Register the subdirectory first in a fresh catalog, then link its
	// parent: the prior registration must survive the refusal.
	overlapDB := filepath.Join(dir, "overlap.db")
	o, err := Open(overlapDB, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	parentDir := filepath.Join(dir, "overlap-root")
	subDir := filepath.Join(parentDir, "sub")
	if err = os.MkdirAll(subDir, 0700); err != nil {
		t.Fatal(err)
	}
	subRoot, err := library.Inspect(subDir)
	if err != nil {
		t.Fatal(err)
	}
	sub, err := o.Register(ctx, library.Library{Name: "Sub", Kind: "local", Root: subRoot})
	if err != nil {
		t.Fatal(err)
	}
	parentRoot, err := library.Inspect(parentDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = o.PreflightLink(ctx, aID, parentRoot); err == nil {
		t.Fatal("preflight should refuse a root overlapping an active library")
	}
	// The prior registration survives the refused preflight.
	if _, err = o.Register(ctx, library.Library{Root: subRoot, ID: sub.ID}); err != nil {
		t.Fatalf("prior registration did not survive: %v", err)
	}
}
