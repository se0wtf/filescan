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

// seedEntry stages one synthetic entry with the given path and digests.
func seedEntry(t *testing.T, ctx context.Context, s *catalog.Store, dir, path, blake3, md5 string, size uint64) string {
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
	f := &scanner.File{Name: path, Size: size}
	if blake3 != "" || md5 != "" {
		f.Evidence = scanner.Evidence{BLAKE3: blake3, MD5: md5, Verified: &now}
	}
	if err = j.Stage(scanner.Record{Type: "entry", Path: path, File: f}); err != nil {
		t.Fatal(err)
	}
	if _, err = j.Finalize(ctx, scanner.Summary{Files: 1, Bytes: size}, 10, false); err != nil {
		t.Fatal(err)
	}
	return j.ID
}

// runComparison creates a comparison between two snapshots and returns the
// results page for the given finding filter.
func runComparison(t *testing.T, mux *http.ServeMux, source, target string, finding string) string {
	t.Helper()
	const api = "/api/v1/comparisons"
	body := fmt.Sprintf(`{"source":[{"snapshot_id":"%s"}],"target":[{"snapshot_id":"%s"}]}`, source, target)
	r := httptest.NewRequest("POST", api, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 202 {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	var st struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	// Wait for completion.
	for i := 0; i < 100; i++ {
		r = httptest.NewRequest("GET", api+"/"+st.ID, nil)
		w = httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		var status struct {
			State string `json:"state"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &status); err != nil {
			t.Fatal(err)
		}
		if status.State == "complete" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	r = httptest.NewRequest("GET", api+"/"+st.ID+"/results?finding="+finding, nil)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("results: %d %s", w.Code, w.Body.String())
	}
	return w.Body.String()
}

// TestNFCEquivalentSpellings verifies that composed and decomposed Unicode
// filenames match as exact structure matches in both directions.
func TestNFCEquivalentSpellings(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	cfg := config.Config{Database: filepath.Join(dir, "catalog.db")}
	store, err := catalog.Open(cfg.Database, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mux := http.NewServeMux()
	service := comparison.Register(mux, store, cfg)
	defer service.Close()

	const digest = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const md5sum = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

	// Composed form: U+00E9 (é as single codepoint)
	composed := "caf\u00e9.txt"
	// Decomposed form: U+0065 U+0301 (e + combining acute accent)
	decomposed := "cafe\u0301.txt"

	if composed == decomposed {
		t.Fatal("test paths should differ")
	}

	sourceDir := t.TempDir()
	targetDir := t.TempDir()
	source := seedEntry(t, ctx, store, sourceDir, composed, digest, md5sum, 9)
	target := seedEntry(t, ctx, store, targetDir, decomposed, digest, md5sum, 9)

	// The composed entry on the source should find an exact match on the target.
	result := runComparison(t, mux, source, target, "all")
	var page struct {
		Items []struct {
			Path     string   `json:"path"`
			Findings []string `json:"findings"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(result), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("expected 1 item, got %d: %s", len(page.Items), result)
	}
	findings := page.Items[0].Findings
	if !contains(findings, "exact") {
		t.Fatalf("expected exact finding, got %v", findings)
	}
	// The original raw path must be preserved.
	if page.Items[0].Path != composed {
		t.Fatalf("raw path not preserved: got %q want %q", page.Items[0].Path, composed)
	}
}

// TestNFCCaseSensitivity verifies that case-only differences do NOT match
// through normalization. Case folding is confined to duplicate-name suggestions.
func TestNFCCaseSensitivity(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	cfg := config.Config{Database: filepath.Join(dir, "catalog.db")}
	store, err := catalog.Open(cfg.Database, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mux := http.NewServeMux()
	service := comparison.Register(mux, store, cfg)
	defer service.Close()

	const digest = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const md5sum = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

	sourceDir := t.TempDir()
	targetDir := t.TempDir()
	source := seedEntry(t, ctx, store, sourceDir, "Photo.jpg", digest, md5sum, 9)
	target := seedEntry(t, ctx, store, targetDir, "photo.jpg", digest, md5sum, 9)

	// Case-different names should NOT produce an exact match.
	result := runComparison(t, mux, source, target, "all")
	var page struct {
		Items []struct {
			Findings []string `json:"findings"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(result), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(page.Items))
	}
	findings := page.Items[0].Findings
	if contains(findings, "exact") {
		t.Fatalf("case-different names should not be exact: %v", findings)
	}
}

// TestNFCConflictingDigest verifies that conflicting content cannot become
// verified through normalization.
func TestNFCConflictingDigest(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	cfg := config.Config{Database: filepath.Join(dir, "catalog.db")}
	store, err := catalog.Open(cfg.Database, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mux := http.NewServeMux()
	service := comparison.Register(mux, store, cfg)
	defer service.Close()

	digestA := strings.Repeat("a", 64)
	digestB := strings.Repeat("b", 64)
	md5sum := strings.Repeat("c", 32)

	composed := "caf\u00e9.txt"
	decomposed := "cafe\u0301.txt"

	sourceDir := t.TempDir()
	targetDir := t.TempDir()
	source := seedEntry(t, ctx, store, sourceDir, composed, digestA, md5sum, 9)
	target := seedEntry(t, ctx, store, targetDir, decomposed, digestB, md5sum, 9)

	// Same normalized path but different digests: should be modified, not exact.
	result := runComparison(t, mux, source, target, "all")
	var page struct {
		Items []struct {
			Findings []string `json:"findings"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(result), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(page.Items))
	}
	findings := page.Items[0].Findings
	if contains(findings, "exact") {
		t.Fatalf("conflicting digests should not be exact: %v", findings)
	}
	if !contains(findings, "modified") {
		t.Fatalf("conflicting digests should be modified: %v", findings)
	}
}

// TestNFCInvalidUTF8 verifies that invalid UTF-8 byte sequences retain
// bytewise identity and are not normalized.
func TestNFCInvalidUTF8(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	cfg := config.Config{Database: filepath.Join(dir, "catalog.db")}
	store, err := catalog.Open(cfg.Database, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mux := http.NewServeMux()
	service := comparison.Register(mux, store, cfg)
	defer service.Close()

	const digest = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const md5sum = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

	// Invalid UTF-8 byte sequence.
	invalid := "bad-\xff-file.txt"

	sourceDir := t.TempDir()
	targetDir := t.TempDir()
	source := seedEntry(t, ctx, store, sourceDir, invalid, digest, md5sum, 9)
	target := seedEntry(t, ctx, store, targetDir, invalid, digest, md5sum, 9)

	// Same invalid UTF-8 path on both sides: should match exactly (bytewise).
	result := runComparison(t, mux, source, target, "all")
	var page struct {
		Items []struct {
			Findings []string `json:"findings"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(result), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(page.Items))
	}
	if !contains(page.Items[0].Findings, "exact") {
		t.Fatalf("identical invalid UTF-8 paths should be exact: %v", page.Items[0].Findings)
	}
}

func contains(slice []string, s string) bool {
	for _, v := range slice {
		if v == s {
			return true
		}
	}
	return false
}
