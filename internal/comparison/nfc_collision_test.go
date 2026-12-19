package comparison_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/se0wtf/filescan/internal/catalog"
	"github.com/se0wtf/filescan/internal/comparison"
	"github.com/se0wtf/filescan/internal/config"
	"github.com/se0wtf/filescan/internal/library"
	"github.com/se0wtf/filescan/internal/scanner"
)

// nfcEntry is one synthetic staged entry: path, digests and size.
type nfcEntry struct {
	path string
	b    string
	md   string
	size uint64
}

// seedSnapshot registers a fresh library at dir and finalizes one snapshot
// holding exactly the given entries. Each entry is its own physical unit.
func seedSnapshot(t *testing.T, ctx context.Context, s *catalog.Store, dir string, entries []nfcEntry) string {
	t.Helper()
	root, err := library.Inspect(dir)
	if err != nil {
		t.Fatal(err)
	}
	l, err := s.Register(ctx, library.Library{Root: root, Kind: "local"})
	if err != nil {
		t.Fatal(err)
	}
	j, err := s.Start(ctx, l, scanner.Scope{Mode: "incremental", Workers: 1}, t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	for _, e := range entries {
		f := &scanner.File{Name: e.path, Size: e.size}
		if e.b != "" || e.md != "" {
			f.Evidence = scanner.Evidence{BLAKE3: e.b, MD5: e.md, Verified: &now}
		}
		if err = j.Stage(scanner.Record{Type: "entry", Path: e.path, File: f}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = j.Finalize(ctx, scanner.Summary{Files: int64(len(entries))}, 10, false); err != nil {
		t.Fatal(err)
	}
	return j.ID
}

// nfcFixture pairs a store with a comparison service on one mux.
type nfcFixture struct {
	store *catalog.Store
	mux   *http.ServeMux
}

func newNFCFixture(t *testing.T) *nfcFixture {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Config{Database: filepath.Join(dir, "catalog.db")}
	store, err := catalog.Open(cfg.Database, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	mux := http.NewServeMux()
	service := comparison.Register(mux, store, cfg)
	t.Cleanup(func() { service.Close() })
	return &nfcFixture{store: store, mux: mux}
}

// compare starts a comparison job and waits for completion, returning the
// final status body.
func (f *nfcFixture) compare(t *testing.T, source, target []string, mode string) map[string]any {
	t.Helper()
	const api = "/api/v1/comparisons"
	var src, dst strings.Builder
	for i, id := range source {
		if i > 0 {
			src.WriteByte(',')
		}
		fmt.Fprintf(&src, `{"snapshot_id":%q}`, id)
	}
	for i, id := range target {
		if i > 0 {
			dst.WriteByte(',')
		}
		fmt.Fprintf(&dst, `{"snapshot_id":%q}`, id)
	}
	body := fmt.Sprintf(`{"source":[%s],"target":[%s],"mode":%q}`, src.String(), dst.String(), mode)
	r := httptest.NewRequest("POST", api, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	f.mux.ServeHTTP(w, r)
	if w.Code != 202 {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	var st map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	id := st["id"].(string)
	for i := 0; i < 200; i++ {
		r = httptest.NewRequest("GET", api+"/"+id, nil)
		w = httptest.NewRecorder()
		f.mux.ServeHTTP(w, r)
		if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil {
			t.Fatal(err)
		}
		if st["state"] == "complete" {
			return st
		}
		if st["state"] == "failed" {
			t.Fatalf("comparison failed: %s", w.Body.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("comparison timed out")
	return nil
}

// results fetches one results page for a finished job.
func (f *nfcFixture) results(t *testing.T, jobID, query string) map[string]any {
	t.Helper()
	r := httptest.NewRequest("GET", "/api/v1/comparisons/"+jobID+"/results?"+query, nil)
	w := httptest.NewRecorder()
	f.mux.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("results: %d %s", w.Code, w.Body.String())
	}
	var page map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	return page
}

// findings returns the finding labels of every item in a results page,
// keyed by raw path.
func findings(t *testing.T, page map[string]any) map[string]map[string]bool {
	t.Helper()
	out := map[string]map[string]bool{}
	items, ok := page["items"].([]any)
	if !ok {
		t.Fatalf("no items in %v", page)
	}
	for _, item := range items {
		obj := item.(map[string]any)
		path := obj["path"].(string)
		set := map[string]bool{}
		for _, label := range obj["findings"].([]any) {
			set[label.(string)] = true
		}
		out[path] = set
	}
	return out
}

func amount(t *testing.T, status map[string]any, key string) int64 {
	t.Helper()
	summary := status["summary"].(map[string]any)
	v, ok := summary[key].(map[string]any)
	if !ok {
		t.Fatalf("summary.%s missing in %v", key, summary)
	}
	return int64(v["count"].(float64))
}

const (
	nfcDigestX = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	nfcDigestY = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	nfcMD5     = "cccccccccccccccccccccccccccccccc"
)

// Composed and decomposed spellings of the same accented name.
const (
	composed   = "caf\u00e9.txt"
	decomposed = "cafe\u0301.txt"
)

// Four distinct raw spellings that all normalize to one NFC key: the accent
// may be composed or decomposed, and the two combining marks may appear in
// either order. This allows collision scenarios where an entry's own spelling
// is absent from the other side.
const (
	spellA = "e\u0301\u0315\u0300.txt" // decomposed, unordered marks
	spellB = "e\u0301\u0300\u0315.txt" // decomposed, ordered marks
	spellC = "\u00e9\u0315\u0300.txt"  // composed, unordered marks
	spellD = "\u00e9\u0300\u0315.txt"  // composed, ordered marks (NFC form)
)

// TestNFCTargetSideCollision verifies that two distinct raw spellings in one
// target snapshot make a normalized match unresolved for a source entry whose
// own spelling is absent: no structural match is invented and the entry is
// reported as unresolved rather than missing.
func TestNFCTargetSideCollision(t *testing.T) {
	ctx := t.Context()
	f := newNFCFixture(t)
	source := seedSnapshot(t, ctx, f.store, t.TempDir(), []nfcEntry{{spellA, nfcDigestY, nfcMD5, 9}})
	target := seedSnapshot(t, ctx, f.store, t.TempDir(), []nfcEntry{
		{spellC, nfcDigestX, nfcMD5, 9},
		{spellD, nfcDigestX, nfcMD5, 9},
	})
	st := f.compare(t, []string{source}, []string{target}, "content")
	got := findings(t, f.results(t, st["id"].(string), "finding=all"))
	entry := got[spellA]
	if entry == nil {
		t.Fatalf("source entry missing from results: %v", got)
	}
	if entry["exact"] || entry["modified"] || entry["missing"] {
		t.Fatalf("ambiguous normalized path must not invent a structural match: %v", entry)
	}
	if !entry["unverified"] || !entry["missing_path_unknown"] {
		t.Fatalf("ambiguous normalized path should be unresolved: %v", entry)
	}
	// The summary reports the entry as unverified, not missing.
	if n := amount(t, st, "unverified"); n != 1 {
		t.Fatalf("unverified: got %d want 1", n)
	}
	if n := amount(t, st, "missing"); n != 0 {
		t.Fatalf("missing: got %d want 0 (path unknown, not absent)", n)
	}
}

// TestNFCSourceSideCollision verifies the forward direction of a collision on
// the source side: the source snapshot holds two spellings, the target only
// one. The spelling without a raw match must be flagged unresolved.
func TestNFCSourceSideCollision(t *testing.T) {
	ctx := t.Context()
	f := newNFCFixture(t)
	source := seedSnapshot(t, ctx, f.store, t.TempDir(), []nfcEntry{
		{spellC, nfcDigestX, nfcMD5, 9},
		{spellA, nfcDigestY, nfcMD5, 9},
	})
	target := seedSnapshot(t, ctx, f.store, t.TempDir(), []nfcEntry{{spellC, nfcDigestX, nfcMD5, 9}})

	st := f.compare(t, []string{source}, []string{target}, "content")
	got := findings(t, f.results(t, st["id"].(string), "finding=all"))
	if len(got) != 2 {
		t.Fatalf("expected 2 items, got %v", got)
	}
	if !got[spellC]["exact"] {
		t.Fatalf("raw match should be exact: %v", got[spellC])
	}
	entry := got[spellA]
	if entry["exact"] || entry["missing"] {
		t.Fatalf("source-side collision must not invent a match: %v", entry)
	}
	if !entry["unverified"] || !entry["missing_path_unknown"] {
		t.Fatalf("source-side collision should be unresolved: %v", entry)
	}
}

// TestNFCRawMatchPreferredInCollision verifies both directions of one
// comparison where the target snapshot collides but the source entry has an
// unambiguous raw match: the raw match wins and stays exact, while the
// colliding spelling without a raw match is unresolved in the reverse
// direction. Content-verified entries still count for content coverage.
func TestNFCRawMatchPreferredInCollision(t *testing.T) {
	ctx := t.Context()
	f := newNFCFixture(t)
	source := seedSnapshot(t, ctx, f.store, t.TempDir(), []nfcEntry{{spellA, nfcDigestX, nfcMD5, 9}})
	target := seedSnapshot(t, ctx, f.store, t.TempDir(), []nfcEntry{
		{spellA, nfcDigestX, nfcMD5, 9}, // raw match for the source entry
		{spellC, nfcDigestX, nfcMD5, 9}, // colliding spelling, same content
		{spellD, nfcDigestY, nfcMD5, 9}, // colliding spelling, other content
	})

	// Forward: the raw match is preferred despite the target-side collision.
	st := f.compare(t, []string{source}, []string{target}, "content")
	got := findings(t, f.results(t, st["id"].(string), "finding=all"))
	entry := got[spellA]
	if !entry["exact"] {
		t.Fatalf("raw match must be preferred over the collision: %v", entry)
	}
	if entry["unverified"] || entry["missing_path_unknown"] {
		t.Fatalf("raw match must not be flagged ambiguous: %v", entry)
	}

	// Reverse: the colliding spellings are evaluated against the source.
	st = f.compare(t, []string{target}, []string{source}, "content")
	got = findings(t, f.results(t, st["id"].(string), "finding=all"))
	if len(got) != 3 {
		t.Fatalf("expected 3 items, got %v", got)
	}
	if !got[spellA]["exact"] {
		t.Fatalf("reverse raw match should be exact: %v", got[spellA])
	}
	// spellC carries the same content as the source entry: verified content
	// still counts for coverage (relocated = verified AND NOT exact), but no
	// structural match is invented.
	if !got[spellC]["relocated"] {
		t.Fatalf("verified content should count for coverage: %v", got[spellC])
	}
	if got[spellC]["exact"] || got[spellC]["unverified"] {
		t.Fatalf("ambiguous verified spelling: %v", got[spellC])
	}
	// spellD's content is absent and its path is ambiguous: unresolved.
	entry = got[spellD]
	if entry["exact"] || entry["missing"] {
		t.Fatalf("ambiguous absent content must not invent a match: %v", entry)
	}
	if !entry["unverified"] || !entry["missing_path_unknown"] {
		t.Fatalf("ambiguous absent content should be unresolved: %v", entry)
	}
}

// TestNFCRepeatedCopiesAcrossLibraries verifies that one raw spelling
// repeated across several libraries on a side is not mistaken for a
// collision: rows are never counted, only distinct spellings per snapshot.
func TestNFCRepeatedCopiesAcrossLibraries(t *testing.T) {
	ctx := t.Context()
	f := newNFCFixture(t)
	// Two target libraries each hold the same composed spelling.
	targetA := seedSnapshot(t, ctx, f.store, t.TempDir(), []nfcEntry{{composed, nfcDigestX, nfcMD5, 9}})
	targetB := seedSnapshot(t, ctx, f.store, t.TempDir(), []nfcEntry{{composed, nfcDigestX, nfcMD5, 9}})
	// The source holds only the decomposed spelling: no raw match exists.
	source := seedSnapshot(t, ctx, f.store, t.TempDir(), []nfcEntry{{decomposed, nfcDigestX, nfcMD5, 9}})

	st := f.compare(t, []string{source}, []string{targetA, targetB}, "content")
	got := findings(t, f.results(t, st["id"].(string), "finding=all"))
	if len(got) != 1 {
		t.Fatalf("expected 1 item, got %v", got)
	}
	dec := got[decomposed]
	if !dec["exact"] {
		t.Fatalf("repeated copies of one spelling must not block the normalized match: %v", dec)
	}
	if dec["unverified"] || dec["missing_path_unknown"] {
		t.Fatalf("repeated copies are not a collision: %v", dec)
	}
}

// TestNFCCopyPairing verifies copy and exact modes pair canonically
// equivalent spellings, that paired units consume capacity first, and that
// one target copy never satisfies two source copies at colliding spellings.
func TestNFCCopyPairing(t *testing.T) {
	ctx := t.Context()
	f := newNFCFixture(t)

	// Exact mode: one composed source copy, one decomposed target copy.
	// The normalized edge pairs them, so nothing is short.
	source := seedSnapshot(t, ctx, f.store, t.TempDir(), []nfcEntry{{composed, nfcDigestX, nfcMD5, 9}})
	target := seedSnapshot(t, ctx, f.store, t.TempDir(), []nfcEntry{{decomposed, nfcDigestX, nfcMD5, 9}})
	st := f.compare(t, []string{source}, []string{target}, "exact")
	if n := amount(t, st, "exact_short"); n != 0 {
		t.Fatalf("exact_short: got %d want 0 (normalized pairing)", n)
	}
	if st["outcome"] != "verified" {
		t.Fatalf("outcome: got %v want verified", st["outcome"])
	}
	// Reverse direction pairs too.
	st = f.compare(t, []string{target}, []string{source}, "exact")
	if n := amount(t, st, "exact_short"); n != 0 {
		t.Fatalf("reverse exact_short: got %d want 0", n)
	}

	// Copy mode with scarce capacity: the paired unit consumes capacity
	// first, so the unpaired decoy is the one reported short. The decoy is
	// staged first so unit order alone would report the opposite.
	source2 := seedSnapshot(t, ctx, f.store, t.TempDir(), []nfcEntry{
		{"decoy.txt", nfcDigestX, nfcMD5, 9},
		{composed, nfcDigestX, nfcMD5, 9},
	})
	target2 := seedSnapshot(t, ctx, f.store, t.TempDir(), []nfcEntry{{decomposed, nfcDigestX, nfcMD5, 9}})
	st = f.compare(t, []string{source2}, []string{target2}, "copy")
	if n := amount(t, st, "copy_short"); n != 1 {
		t.Fatalf("copy_short: got %d want 1", n)
	}
	got := findings(t, f.results(t, st["id"].(string), "finding=all&mode=copy"))
	if got[composed]["copy_short"] {
		t.Fatalf("paired copy should consume capacity first: %v", got[composed])
	}
	if !got["decoy.txt"]["copy_short"] {
		t.Fatalf("unpaired decoy should be short: %v", got["decoy.txt"])
	}

	// Two source copies at colliding spellings, one target copy: exactly one
	// pairs via its raw match, the other is short. The pairing must neither
	// fail nor let one target unit satisfy two source units.
	source3 := seedSnapshot(t, ctx, f.store, t.TempDir(), []nfcEntry{
		{composed, nfcDigestX, nfcMD5, 9},
		{decomposed, nfcDigestX, nfcMD5, 9},
	})
	target3 := seedSnapshot(t, ctx, f.store, t.TempDir(), []nfcEntry{{composed, nfcDigestX, nfcMD5, 9}})
	st = f.compare(t, []string{source3}, []string{target3}, "copy")
	if n := amount(t, st, "copies"); n != 2 {
		t.Fatalf("copies: got %d want 2", n)
	}
	if n := amount(t, st, "copy_short"); n != 1 {
		t.Fatalf("copy_short: got %d want 1 (one target copy cannot satisfy two source copies)", n)
	}
	got = findings(t, f.results(t, st["id"].(string), "finding=all&mode=copy"))
	if got[composed]["copy_short"] {
		t.Fatalf("raw-matched copy should not be short: %v", got[composed])
	}
	if !got[decomposed]["copy_short"] {
		t.Fatalf("unpaired colliding copy should be short: %v", got[decomposed])
	}
}

// TestNFCRawPreference verifies raw path equality takes precedence over a
// normalized match: a raw-path entry with conflicting content makes the
// entry modified, and the normalized fallback is not used to claim exact.
func TestNFCRawPreference(t *testing.T) {
	ctx := t.Context()
	f := newNFCFixture(t)
	source := seedSnapshot(t, ctx, f.store, t.TempDir(), []nfcEntry{{composed, nfcDigestX, nfcMD5, 9}})
	target := seedSnapshot(t, ctx, f.store, t.TempDir(), []nfcEntry{
		{composed, nfcDigestY, nfcMD5, 9},   // raw path, conflicting digest
		{decomposed, nfcDigestX, nfcMD5, 9}, // normalized match, same digest
	})
	st := f.compare(t, []string{source}, []string{target}, "content")
	got := findings(t, f.results(t, st["id"].(string), "finding=all"))
	entry := got[composed]
	if entry["exact"] {
		t.Fatalf("raw preference: normalized match must not override the raw conflict: %v", entry)
	}
	if !entry["modified"] {
		t.Fatalf("raw preference: conflicting raw path should be modified: %v", entry)
	}
}

// TestNFCProbableMatch verifies probable evidence uses the NFC-normalized
// basename: unhashed entries with canonically equivalent names and equal
// size are probable matches, while case-different names are not.
func TestNFCProbableMatch(t *testing.T) {
	ctx := t.Context()
	f := newNFCFixture(t)
	// Unhashed entries (quick mode): no digests at all.
	source := seedSnapshot(t, ctx, f.store, t.TempDir(), []nfcEntry{{composed, "", "", 9}})
	target := seedSnapshot(t, ctx, f.store, t.TempDir(), []nfcEntry{{decomposed, "", "", 9}})
	st := f.compare(t, []string{source}, []string{target}, "content")
	got := findings(t, f.results(t, st["id"].(string), "finding=all"))
	if !got[composed]["probable"] {
		t.Fatalf("canonically equivalent unhashed names should be probable: %v", got[composed])
	}
	if got[composed]["exact"] || got[composed]["verified"] {
		t.Fatalf("probable evidence must not imply a verified match: %v", got[composed])
	}

	// Case-different names are not probable: case stays significant.
	source2 := seedSnapshot(t, ctx, f.store, t.TempDir(), []nfcEntry{{"Photo.jpg", "", "", 9}})
	target2 := seedSnapshot(t, ctx, f.store, t.TempDir(), []nfcEntry{{"photo.jpg", "", "", 9}})
	st = f.compare(t, []string{source2}, []string{target2}, "content")
	got = findings(t, f.results(t, st["id"].(string), "finding=all"))
	if got["Photo.jpg"]["probable"] {
		t.Fatalf("case-different names must not be probable: %v", got["Photo.jpg"])
	}
}

// TestNFCFolderPagination verifies folder rollups paginate stably, keep
// canonically equivalent directory spellings as distinct raw groups, and
// preserve raw display bytes.
func TestNFCFolderPagination(t *testing.T) {
	ctx := t.Context()
	f := newNFCFixture(t)
	// Twelve directories, including a composed/decomposed pair that must
	// stay two distinct groups with their raw spellings.
	var entries []nfcEntry
	for i := 0; i < 10; i++ {
		entries = append(entries, nfcEntry{fmt.Sprintf("dir-%02d/file.txt", i), nfcDigestX, nfcMD5, 9})
	}
	entries = append(entries,
		nfcEntry{"caf\u00e9/file.txt", nfcDigestX, nfcMD5, 9},
		nfcEntry{"cafe\u0301/file.txt", nfcDigestX, nfcMD5, 9},
	)
	source := seedSnapshot(t, ctx, f.store, t.TempDir(), entries)
	target := seedSnapshot(t, ctx, f.store, t.TempDir(), []nfcEntry{})
	st := f.compare(t, []string{source}, []string{target}, "content")
	jobID := st["id"].(string)

	// Walk the folder view in pages of 5 and collect every group.
	var paths []string
	query := "view=folders&limit=5"
	for {
		page := f.results(t, jobID, query)
		items := page["items"].([]any)
		for _, item := range items {
			paths = append(paths, item.(map[string]any)["path"].(string))
		}
		next, ok := page["next"].(string)
		if !ok || next == "" {
			break
		}
		query = "view=folders&limit=5&cursor=" + next
	}
	if len(paths) != 12 {
		t.Fatalf("folder pagination: got %d groups %v, want 12", len(paths), paths)
	}
	seen := map[string]bool{}
	for _, p := range paths {
		if seen[p] {
			t.Fatalf("duplicate folder group %q across pages", p)
		}
		seen[p] = true
	}
	// The canonically equivalent directories remain distinct raw groups.
	if !seen["caf\u00e9"] || !seen["cafe\u0301"] {
		t.Fatalf("raw folder spellings not preserved: %v", paths)
	}
	// Totals stay consistent across pages.
	first := f.results(t, jobID, "view=folders&limit=5")
	all := f.results(t, jobID, "view=folders&limit=200")
	if first["total"] == nil || all["total"] == nil {
		t.Fatal("folder totals missing")
	}
	if len(all["items"].([]any)) != 12 {
		t.Fatalf("unpaginated folder view: got %d groups", len(all["items"].([]any)))
	}
}
