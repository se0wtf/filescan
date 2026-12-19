package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/se0wtf/filescan/internal/catalog"
	"github.com/se0wtf/filescan/internal/config"
	"github.com/se0wtf/filescan/internal/library"
	"github.com/se0wtf/filescan/internal/transfer"
	"golang.org/x/term"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// remotePage is the page size for authenticated remote library listing.
const remotePage = 256

// linkTarget describes a remote library selected for linking.
type linkTarget struct {
	ID   string
	Name string
	Kind string
}

// verifyRoot re-inspects the root path and refuses if the volume, root or
// mount changed since the operator confirmed it.
func verifyRoot(root library.Root) error {
	if err := root.Check(); err != nil {
		return fmt.Errorf("root changed during linking: %w", err)
	}
	return nil
}

// performLink authorizes a local root with a remote library and persists the
// association locally. Local eligibility is preflighted before any remote
// authorization, the operator reviews the association, the prior local
// association and all effective filters, and confirms explicitly. The root
// is re-inspected before remote authorization and again before the local
// commit. The store must already be open; it is not closed here.
func performLink(ctx context.Context, conn transfer.Connection, store *catalog.Store, root library.Root, target linkTarget, yes bool, interactive bool, localExclusions []string) error {
	// Preflight the local side before any remote authorization: an
	// unfinished job, an overlapping root or a conflicting binding refuses
	// the link before the remote is asked to change anything.
	pre, err := store.PreflightLink(ctx, target.ID, root)
	if err != nil {
		return err
	}
	// Verify the original root is unchanged before showing remote state.
	if err := verifyRoot(root); err != nil {
		return err
	}
	// Fetch the remote scope for review.
	scope, err := conn.GetRemoteScope(ctx, target.ID)
	if err != nil {
		return fmt.Errorf("cannot fetch library scope: %w", err)
	}
	// Use the remote library's registered kind: the operator confirms that
	// this local folder corresponds to the remote library, so the storage
	// kind is inherited from the remote registration.
	kind := target.Kind
	localKind := detectKind(root)
	// Show the association for confirmation.
	fmt.Printf("Link local root %q to remote library %q (%s)\n", root.Path, target.Name, target.ID)
	fmt.Printf("  Remote kind: %s\n", target.Kind)
	fmt.Printf("  Local kind:  %s\n", localKind)
	if localKind != kind {
		fmt.Printf("  Note: local filesystem detected as %q; inheriting remote kind %q.\n", localKind, kind)
	}
	fmt.Printf("  Last scan:   %s\n", scope.Captured)
	fmt.Printf("  Snapshot:    %s\n", scope.SnapshotID)
	if len(scope.Exclusions) > 0 {
		fmt.Printf("  Exclusions:  %s\n", strings.Join(scope.Exclusions, ", "))
	} else {
		fmt.Println("  Exclusions:  (none)")
	}
	if len(localExclusions) > 0 {
		fmt.Printf("  Local filters: %s (applied in addition to the inherited exclusions)\n", strings.Join(localExclusions, ", "))
	}
	fmt.Printf("  Hidden:      %v\n", scope.IncludeHidden)
	switch {
	case pre.ExistingID == target.ID:
		fmt.Println("  Prior association: this root is already linked to this library; retrying converges.")
	case pre.ExistingID != "":
		fmt.Printf("  Prior association: local library %q (%s) occupies this root and will be archived.\n", pre.ExistingName, pre.ExistingID)
		fmt.Println("    Its history and pending uploads stay under that ID; only future scans use the new association.")
	}
	fmt.Println()
	fmt.Println("Confirm that this local folder and the remote library represent")
	fmt.Println("the same logical content, even if relative paths differ.")
	// Explicit confirmation is required in every mode: interactive runs
	// prompt, non-interactive runs must pass --yes.
	if !yes {
		if !interactive {
			return errors.New("link requires explicit confirmation; re-run with --yes or from a terminal")
		}
		fmt.Fprint(os.Stderr, "Type 'link' to confirm: ")
		var answer string
		if _, err := fmt.Scanln(&answer); err != nil || answer != "link" {
			return errors.New("link cancelled; both catalogs remain unchanged")
		}
	}
	// Re-inspect the root immediately before remote authorization.
	if err := verifyRoot(root); err != nil {
		return err
	}
	// Authorize the root on the remote.
	if err := conn.AuthorizeRemoteRoot(ctx, target.ID, root, kind, scope.SnapshotID); err != nil {
		return fmt.Errorf("remote authorization failed: %w", err)
	}
	// Re-inspect again before the local commit: the root must still be the
	// one the operator confirmed. A remote authorization alone never
	// publishes or redirects a scan.
	if err := verifyRoot(root); err != nil {
		return err
	}
	// Update the local catalog.
	if err := store.LinkLibrary(ctx, target.ID, target.Name, kind, root, scope.Exclusions, scope.IncludeHidden); err != nil {
		return fmt.Errorf("local registration failed: %w", err)
	}
	fmt.Printf("Linked %q to library %s. Future scans will use this association.\n", root.Path, target.ID)
	return nil
}

// runLink associates a local folder with a remote imported library.
// The operator confirms the equivalent logical root and reviews the
// latest completed scan's exclusions and hidden-file policy.
func runLink(args []string) error {
	if len(args) == 0 || args[0] == "" {
		return errUsage
	}
	root, err := library.Inspect(args[0])
	if err != nil {
		return err
	}
	var libraryID string
	var yes bool
	c, err := config.LoadFlags(args[1:], func(flags *flag.FlagSet) {
		flags.StringVar(&libraryID, "library", "", "remote library UUID")
		flags.BoolVar(&yes, "yes", false, "confirm without prompt")
	})
	if err != nil {
		return err
	}
	if libraryID == "" {
		return fmt.Errorf("%w: --library ID is required", errUsage)
	}
	if c.Offline {
		return errors.New("linking requires an online connection")
	}
	conn, err := transfer.Load(c.Connection)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return errors.New("run filescan connect first")
		}
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	store, err := catalog.Open(c.Database, append(c.Roots, root.Path))
	if err != nil {
		return err
	}
	defer store.Close()
	// Protect output paths and streams against the source root and catalog.
	if err := checkStreams(c.Roots, []library.Root{root}, store); err != nil {
		return err
	}
	// Explicit selection pages beyond the first page until the requested ID
	// is found or the list is exhausted.
	target, err := findRemoteLibrary(ctx, conn, libraryID)
	if err != nil {
		return err
	}
	interactive := !c.JSON && term.IsTerminal(int(os.Stdin.Fd())) &&
		term.IsTerminal(int(os.Stdout.Fd())) && term.IsTerminal(int(os.Stderr.Fd()))
	return performLink(ctx, conn, store, root, *target, yes, interactive, c.Exclude)
}

// findRemoteLibrary pages through the eligible remote library list until the
// requested ID is found or the list is exhausted. Explicit selection is not
// limited to the first page.
func findRemoteLibrary(ctx context.Context, conn transfer.Connection, id string) (*linkTarget, error) {
	for offset := 0; ; offset += remotePage {
		libraries, err := conn.ListRemote(ctx, remotePage, offset)
		if err != nil {
			return nil, fmt.Errorf("cannot list remote libraries: %w", err)
		}
		for _, l := range libraries {
			if l.ID == id {
				t := linkTarget{ID: l.ID, Name: l.Name, Kind: l.Kind}
				return &t, nil
			}
		}
		if len(libraries) < remotePage {
			break
		}
	}
	return nil, fmt.Errorf("library %s not found or not eligible", id)
}

// nameFolder performs full Unicode case folding for duplicate-name
// suggestions. Case folding is confined to name matching; comparisons keep
// case-sensitive keys.
var nameFolder = cases.Fold()

// normalizeName computes the comparison key for duplicate-name detection:
// NFC normalization, case folding and trimming of outer whitespace.
func normalizeName(name string) string {
	return nameFolder.String(norm.NFC.String(strings.TrimSpace(name)))
}

// findDuplicateCandidates returns eligible remote libraries whose names match
// the requested name after NFC normalization, case folding and trimming.
// A name match never establishes identity; it only triggers a warning. The
// lookup is bounded to at most two pages so interactive scans never depend
// on an unbounded remote walk.
func findDuplicateCandidates(ctx context.Context, conn transfer.Connection, name string) ([]transfer.RemoteLibrary, error) {
	key := normalizeName(name)
	if key == "" {
		return nil, nil
	}
	var matches []transfer.RemoteLibrary
	for offset := 0; offset < 2*remotePage; offset += remotePage {
		libraries, err := conn.ListRemote(ctx, remotePage, offset)
		if err != nil {
			return nil, err
		}
		for _, l := range libraries {
			if normalizeName(l.Name) == key {
				matches = append(matches, l)
			}
		}
		if len(libraries) < remotePage {
			break
		}
	}
	return matches, nil
}

// detectKind determines the storage kind from the filesystem type.
func detectKind(root library.Root) string {
	fs := strings.ToLower(root.FS)
	switch {
	case strings.Contains(fs, "nfs"), strings.Contains(fs, "smb"), strings.Contains(fs, "cifs"), strings.Contains(fs, "afp"):
		return "network"
	case strings.Contains(fs, "apfs"), strings.Contains(fs, "hfs"), strings.Contains(fs, "exfat"), strings.Contains(fs, "ext4"), strings.Contains(fs, "btrfs"), strings.Contains(fs, "xfs"), strings.Contains(fs, "ntfs"):
		return "external"
	default:
		return "local"
	}
}

// runRemoteLibraries lists eligible remote libraries.
func runRemoteLibraries(c config.Config) error {
	if c.Offline {
		return errors.New("remote listing requires an online connection")
	}
	conn, err := transfer.Load(c.Connection)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return errors.New("run filescan connect first")
		}
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	fmt.Println("LIBRARY_ID  TYPE  LAST_SCAN  NAME")
	for offset := 0; ; offset += remotePage {
		libraries, err := conn.ListRemote(ctx, remotePage, offset)
		if err != nil {
			return err
		}
		for _, l := range libraries {
			date := "never"
			if l.LastScanDate != nil {
				date = l.LastScanDate.Format("2006-01-02T15:04:05Z07:00")
			}
			fmt.Printf("%s  %s  %s  %q\n", l.ID, l.Kind, date, l.Name)
		}
		if len(libraries) < remotePage {
			break
		}
	}
	return nil
}
