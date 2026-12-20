package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/se0wtf/filescan/internal/scanner"
)

// FolderPaths uses ordinary strings for UTF-8 names and the inventory's
// path_bytes representation for names that would otherwise be lossy in JSON.
type FolderPaths []string

func (paths *FolderPaths) UnmarshalJSON(data []byte) error {
	var values []json.RawMessage
	if err := json.Unmarshal(data, &values); err != nil || len(values) == 0 {
		return ErrSelection
	}
	out := make(FolderPaths, 0, len(values))
	for _, value := range values {
		var dir string
		if value[0] == '{' {
			var loc Location
			if err := json.Unmarshal(value, &loc); err != nil || len(loc.Raw) == 0 {
				return ErrSelection
			}
			dir = string(loc.Raw)
		} else if err := json.Unmarshal(value, &dir); err != nil {
			return ErrSelection
		}
		out = append(out, dir)
	}
	*paths = out
	return nil
}

func (paths FolderPaths) MarshalJSON() ([]byte, error) {
	values := make([]any, 0, len(paths))
	for _, dir := range paths {
		if utf8.ValidString(dir) {
			values = append(values, dir)
		} else {
			values = append(values, Locate(dir))
		}
	}
	return json.Marshal(values)
}

type Choice struct {
	Folders FolderPaths `json:"folders,omitempty"`
	Library string      `json:"library_id,omitempty"`
	ID      string      `json:"snapshot_id,omitempty"`
}

var ErrSelection = errors.New("invalid selection")

// Selection holds one WAL read snapshot from resolution through streaming.
// BEGIN DEFERRED avoids taking the writer lock used for catalog mutations.
type Selection struct {
	conn  *sql.Conn
	Sides [2][]Snapshot
}

func (s *Store) Select(ctx context.Context, source, target []Choice) (*Selection, error) {
	if len(source) == 0 || len(target) == 0 {
		return nil, fmt.Errorf("%w: choose a source and target", ErrSelection)
	}
	c, err := s.db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	sel := &Selection{conn: c}
	if _, err = c.ExecContext(ctx, "BEGIN DEFERRED"); err != nil {
		c.Close()
		return nil, err
	}
	seen := map[string]bool{}
	for side, choices := range [][]Choice{source, target} {
		libs := map[string]bool{}
		for _, choice := range choices {
			snap, err := sel.resolve(ctx, choice)
			if err != nil {
				sel.Close()
				return nil, err
			}
			if libs[snap.Library.ID] {
				sel.Close()
				return nil, fmt.Errorf("%w: repeated library %s, choose one snapshot per side", ErrSelection, snap.Library.ID)
			}
			if seen[snap.ID] {
				sel.Close()
				return nil, fmt.Errorf("%w: shared snapshot %s", ErrSelection, snap.ID)
			}
			libs[snap.Library.ID] = true
			seen[snap.ID] = true
			sel.Sides[side] = append(sel.Sides[side], snap)
		}
	}
	return sel, nil
}

func (s *Selection) resolve(ctx context.Context, c Choice) (Snapshot, error) {
	stmt, arg := "id=?", c.ID
	if arg == "" || arg == "latest" {
		stmt, arg = "library=? ORDER BY seq DESC LIMIT 1", c.Library
	}
	seq, snap, err := readSnapshot(s.conn.QueryRowContext(ctx, "SELECT seq,header,completed,pinned,totals FROM snapshots WHERE "+stmt, arg))
	if errors.Is(err, sql.ErrNoRows) || err == nil && c.Library != "" && c.Library != snap.Library.ID {
		return Snapshot{}, fmt.Errorf("%w: no matching completed snapshot for %q", ErrSelection, arg)
	}
	if err != nil || c.Folders == nil {
		return snap, err
	}
	if len(c.Folders) == 0 {
		return Snapshot{}, fmt.Errorf("%w: choose folders or omit folders for the whole library", ErrSelection)
	}
	// Sort complete component prefixes, keeping descendants adjacent even
	// when a sibling like Photos-old sorts before Photos/Trips.
	roots := make([]string, 0, len(c.Folders))
	for _, dir := range c.Folders {
		if path.Clean(dir) != dir || path.IsAbs(dir) || dir == ".." || strings.HasPrefix(dir, "../") || dir == "." || strings.ContainsRune(dir, 0) {
			return Snapshot{}, fmt.Errorf("%w: invalid folder %q", ErrSelection, dir)
		}
		var exists bool
		err = s.conn.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM versions WHERE library=?1 AND start<=?2 AND (stop IS NULL OR stop>?2) AND path>=?3 AND path<?4)`, snap.Library.ID, seq, []byte(dir+"/"), []byte(dir+"0")).Scan(&exists)
		if err != nil {
			return Snapshot{}, err
		}
		if !exists {
			return Snapshot{}, fmt.Errorf("%w: folder %q unavailable in this snapshot", ErrSelection, dir)
		}
		roots = append(roots, dir+"/")
	}
	slices.Sort(roots)
	last := ""
	for _, root := range roots {
		if last != "" && strings.HasPrefix(root, last) {
			continue
		}
		snap.Folders = append(snap.Folders, strings.TrimSuffix(root, "/"))
		last = root
	}
	return snap, nil
}

func (s *Selection) Close() {
	s.conn.ExecContext(context.Background(), "ROLLBACK")
	s.conn.Close()
}

func (s *Selection) Stream(ctx context.Context, emit func(int, Snapshot, string, scanner.Record) error) error {
	for side, snaps := range s.Sides {
		for _, h := range snaps {
			var seq int64
			if err := s.conn.QueryRowContext(ctx, "SELECT seq FROM snapshots WHERE id=?", h.ID).Scan(&seq); err != nil {
				return err
			}
			read := func(scope *viewRange) error {
				prefix := ""
				if scope != nil && scope.root != "" {
					prefix = scope.root + "/"
				}
				return streamView(ctx, s.conn, seq, h, scope, func(r scanner.Record, _ string) error { return emit(side, h, prefix, r) })
			}
			if len(h.Folders) == 0 {
				if err := read(nil); err != nil {
					return err
				}
				continue
			}
			ancestors := map[string]bool{"": true}
			for _, root := range h.Folders {
				if err := read(&viewRange{root: root}); err != nil {
					return err
				}
				for dir := root; dir != "." && !ancestors[dir]; dir = path.Dir(dir) {
					ancestors[dir] = true
				}
			}
			if err := read(&viewRange{ancestors: slices.Sorted(maps.Keys(ancestors))}); err != nil {
				return err
			}
		}
	}
	return nil
}
