package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/se0wtf/filescan/internal/library"
)

// EligibleLibrary is a library visible through authenticated discovery.
// Only IDs, names, storage types and last scan dates are exposed.
type EligibleLibrary struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	Kind         string     `json:"kind"`
	LastScanDate *time.Time `json:"last_scan_date,omitempty"`
}

// eligibleLibrary matches one imported filesystem library that is not
// disabled, server-managed or S3. Used by discovery, scope and linking.
const eligibleLibrary = `l.kind IN ('local','external','network')
 AND NOT EXISTS(SELECT 1 FROM policies p WHERE p.library=l.id AND p.disabled=1)
 AND NOT EXISTS(SELECT 1 FROM server_jobs sj WHERE sj.library=l.id)`

// ListEligibleLibraries returns bounded pages of eligible imported
// filesystem libraries. Disabled, server-managed and S3 targets are excluded.
func (s *Store) ListEligibleLibraries(ctx context.Context, limit, offset int) ([]EligibleLibrary, error) {
	if limit <= 0 || limit > 256 {
		limit = 64
	}
	rows, err := s.db.QueryContext(ctx, `SELECT l.id, l.name, l.kind,
 (SELECT completed FROM snapshots WHERE library=l.id ORDER BY seq DESC LIMIT 1)
 FROM libraries l JOIN imports i ON i.library=l.id
 WHERE `+eligibleLibrary+`
 ORDER BY l.name, l.id LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []EligibleLibrary{}
	for rows.Next() {
		var l EligibleLibrary
		var completed sql.NullString
		if err := rows.Scan(&l.ID, &l.Name, &l.Kind, &completed); err != nil {
			return nil, err
		}
		if completed.Valid {
			if t, err := time.Parse(time.RFC3339Nano, completed.String); err == nil {
				l.LastScanDate = &t
			}
		}
		result = append(result, l)
	}
	return result, rows.Err()
}

// LibraryScope is the reviewable scope of an imported library's latest
// completed snapshot. Exclusion patterns are sensitive.
type LibraryScope struct {
	SnapshotID    string   `json:"snapshot_id"`
	Exclusions    []string `json:"exclusions"`
	IncludeHidden bool     `json:"include_hidden"`
	Captured      string   `json:"captured_at"`
}

// GetLibraryScope returns the latest completed snapshot's effective scope
// for the selected target only. The target must be an eligible imported
// filesystem library; disabled, server-managed, S3 and unknown IDs are
// rejected before any scope data is disclosed.
func (s *Store) GetLibraryScope(ctx context.Context, id string) (LibraryScope, error) {
	var result LibraryScope
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT s.header FROM snapshots s
 JOIN libraries l ON l.id=s.library
 JOIN imports i ON i.library=l.id
 WHERE s.library=? AND `+eligibleLibrary+`
 ORDER BY s.seq DESC LIMIT 1`, id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return result, sql.ErrNoRows
	}
	if err != nil {
		return result, err
	}
	var h Header
	if err := json.Unmarshal([]byte(raw), &h); err != nil {
		return result, err
	}
	result.SnapshotID = h.ID
	result.Exclusions = h.Library.Exclusions
	if result.Exclusions == nil {
		result.Exclusions = []string{}
	}
	result.IncludeHidden = h.IncludeHidden
	result.Captured = h.Captured.Format(time.RFC3339Nano)
	return result, nil
}

// AuthorizeRoot adds an explicitly confirmed alternate root identity for an
// imported library. The operation is idempotent: repeating an identical
// request succeeds without creating a duplicate. The reviewed snapshot ID
// must match the latest completed snapshot to prevent stale confirmations.
func (s *Store) AuthorizeRoot(ctx context.Context, id string, root library.Root, kind string, reviewedSnapshot string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Revalidate eligibility atomically.
	var eligible bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(
 SELECT 1 FROM libraries l JOIN imports i ON i.library=l.id
 WHERE l.id=? AND `+eligibleLibrary+`)`, id).Scan(&eligible)
	if err != nil {
		return err
	}
	if !eligible {
		return ErrConflict
	}
	// Verify the reviewed snapshot is still the latest completed one.
	var latestID string
	err = tx.QueryRowContext(ctx, `SELECT id FROM snapshots WHERE library=? ORDER BY seq DESC LIMIT 1`, id).Scan(&latestID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	if latestID != reviewedSnapshot {
		return fmt.Errorf("scope changed during review: latest snapshot is %s, reviewed %s", latestID, reviewedSnapshot)
	}
	// Verify the kind matches the library's registered kind.
	var libKind string
	if err := tx.QueryRowContext(ctx, "SELECT kind FROM libraries WHERE id=?", id).Scan(&libKind); err != nil {
		return err
	}
	if libKind != kind {
		return fmt.Errorf("kind mismatch: library is %s, confirmed %s", libKind, kind)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = tx.ExecContext(ctx, `INSERT INTO alternate_roots(library,filesystem,relative,inode,kind,confirmed)
 VALUES(?,?,?,?,?,?)
 ON CONFLICT(library,filesystem,relative,inode) DO UPDATE SET confirmed=excluded.confirmed`,
		id, root.FS, root.Relative, fmt.Sprint(root.Inode), kind, now)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// LinkPreflight describes the local state a link would change.
type LinkPreflight struct {
	// ExistingID and ExistingName identify the local library currently
	// registered at this exact root identity, if any. A different existing
	// library is archived by the link; the same ID is an idempotent retry.
	ExistingID   string
	ExistingName string
}

// rowQuerier is satisfied by both *sql.DB and *sql.Tx so the preflight
// checks run identically before remote authorization and inside the
// commit transaction.
type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// preflightLink validates the local side of a link: an unfinished job on
// the library being replaced, an overlap with another active root or a
// conflicting binding for the target UUID are refused. The remote must not
// be asked to authorize anything when this fails.
func preflightLink(ctx context.Context, db rowQuerier, id string, root library.Root) (LinkPreflight, error) {
	var pre LinkPreflight
	// Check for an existing local registration at this exact root identity.
	err := db.QueryRowContext(ctx, `SELECT id, name FROM libraries
 WHERE filesystem=? AND relative=? AND inode=? AND kind!='s3'`,
		root.FS, root.Relative, fmt.Sprint(root.Inode)).Scan(&pre.ExistingID, &pre.ExistingName)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return pre, err
	}
	// Refuse if the library being replaced has an unfinished job.
	if pre.ExistingID != "" && pre.ExistingID != id {
		var hasJob bool
		if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM jobs WHERE library=?)", pre.ExistingID).Scan(&hasJob); err != nil {
			return pre, err
		}
		if hasJob {
			return pre, fmt.Errorf("library %q (%s) has an unfinished scan; resume or cancel it first", pre.ExistingName, pre.ExistingID)
		}
	}
	// Refuse if any other active library overlaps this root. Exclude the
	// target UUID and any library at the exact same root identity (handled
	// by the archiving path) so the check is deterministic.
	var overlapID, overlapName string
	err = db.QueryRowContext(ctx, `SELECT id, name FROM libraries l
 WHERE l.kind!='s3' AND l.id!=? AND l.id!=?
 AND NOT EXISTS(SELECT 1 FROM policies p WHERE p.library=l.id AND p.disabled=1)
 AND (instr(?,l.root||'/')=1 OR instr(l.root||'/',?)=1)
 LIMIT 1`, id, pre.ExistingID, root.Path, root.Path).Scan(&overlapID, &overlapName)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return pre, err
	}
	if overlapID != "" {
		return pre, fmt.Errorf("root overlaps active library %q (%s)", overlapName, overlapID)
	}
	// Refuse if the target UUID already has a conflicting local binding.
	var targetFS, targetRel, targetInode string
	err = db.QueryRowContext(ctx, "SELECT filesystem,relative,inode FROM libraries WHERE id=?", id).Scan(&targetFS, &targetRel, &targetInode)
	if err == nil && (targetFS != root.FS || targetRel != root.Relative || targetInode != fmt.Sprint(root.Inode)) {
		return pre, fmt.Errorf("library %s is already bound to a different local root", id)
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return pre, err
	}
	return pre, nil
}

// PreflightLink validates the local side of a link before any remote
// authorization and reports the prior association for display. The commit
// path (LinkLibrary) re-runs the same checks atomically.
func (s *Store) PreflightLink(ctx context.Context, id string, root library.Root) (LinkPreflight, error) {
	return preflightLink(ctx, s.db, id, root)
}

// LinkLibrary registers a local root as linked to a remote library UUID.
// If a different local library B already occupies this root, B is archived
// (preserving its history and pending deliveries) and the remote UUID A
// becomes the active registration. Refuses if B has an unfinished job, if A
// has a conflicting local binding, or if the root overlaps another active
// library. The reviewed exclusions and hidden-file preference are persisted
// as the library's initial local scope.
func (s *Store) LinkLibrary(ctx context.Context, id, name, kind string, root library.Root, exclusions []string, includeHidden bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	pre, err := preflightLink(ctx, tx, id, root)
	if err != nil {
		return err
	}
	// If a different library occupies this root, archive it: preserve
	// history, receipts and pending deliveries but remove it from active
	// root resolution. The disabled policy excludes it from resolveLibrary
	// without touching its snapshots, outbox entries or proofs.
	if pre.ExistingID != "" && pre.ExistingID != id {
		if _, err := tx.ExecContext(ctx, "INSERT INTO policies(library,disabled) VALUES(?,1) ON CONFLICT(library) DO UPDATE SET disabled=1", pre.ExistingID); err != nil {
			return err
		}
	}
	patterns, err := json.Marshal(exclusions)
	if err != nil {
		return err
	}
	// Insert or update the linked library registration.
	_, err = tx.ExecContext(ctx, `INSERT INTO libraries(id,name,kind,root,filesystem,relative,inode,exclusions)
 VALUES(?,?,?,?,?,?,?,?)
 ON CONFLICT(id) DO UPDATE SET name=excluded.name,kind=excluded.kind,root=excluded.root,
 filesystem=excluded.filesystem,relative=excluded.relative,inode=excluded.inode,exclusions=excluded.exclusions`,
		id, name, kind, root.Path, root.FS, root.Relative, fmt.Sprint(root.Inode), string(patterns))
	if err != nil {
		return err
	}
	// Ensure the linked library has an enabled policy row.
	_, err = tx.ExecContext(ctx, `INSERT INTO policies(library,disabled) VALUES(?,0)
 ON CONFLICT(library) DO UPDATE SET disabled=0`, id)
	if err != nil {
		return err
	}
	// Persist the reviewed hidden-file preference as the initial local scope.
	_, err = tx.ExecContext(ctx, `INSERT INTO library_scope(library,include_hidden) VALUES(?,?)
 ON CONFLICT(library) DO UPDATE SET include_hidden=excluded.include_hidden`, id, includeHidden)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// LibraryIncludeHidden returns the persisted hidden-file preference for a
// local library, used as the default scope for future scans after linking.
func (s *Store) LibraryIncludeHidden(ctx context.Context, id string) (bool, error) {
	var hidden bool
	err := s.db.QueryRowContext(ctx, "SELECT include_hidden FROM library_scope WHERE library=?", id).Scan(&hidden)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return hidden, err
}

// rootAuthorized checks whether a root identity tuple is authorized for an
// imported library, either as the original root or an authorized alternate.
func rootAuthorized(ctx context.Context, tx *sql.Tx, libraryID, kind, filesystem, relative, inode string) (bool, error) {
	var allowed bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(
 SELECT 1 FROM libraries l JOIN imports i ON i.library=l.id
 WHERE l.id=?1 AND l.kind=?2 AND l.filesystem=?3 AND l.relative=?4 AND l.inode=?5
 AND NOT EXISTS(SELECT 1 FROM policies p WHERE p.library=l.id AND p.disabled=1)
) OR EXISTS(
 SELECT 1 FROM alternate_roots a JOIN libraries l ON l.id=a.library
 JOIN imports i ON i.library=l.id
 WHERE a.library=?1 AND a.kind=?2 AND a.filesystem=?3 AND a.relative=?4 AND a.inode=?5
 AND NOT EXISTS(SELECT 1 FROM policies p WHERE p.library=l.id AND p.disabled=1)
)`, libraryID, kind, filesystem, relative, inode).Scan(&allowed)
	return allowed, err
}
