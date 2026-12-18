package comparison_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/se0wtf/filescan/internal/catalog"
	"github.com/se0wtf/filescan/internal/comparison"
	"github.com/se0wtf/filescan/internal/config"
	"github.com/se0wtf/filescan/internal/library"
	"github.com/se0wtf/filescan/internal/scanner"
)

// Stage synthetic evidence at the catalog boundary. In particular, real
// local scans always supply both digests, so cannot model an MD5-only object.
func TestEvidencePriority(t *testing.T) {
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
	seed := func(digest, md string) string {
		root, err := library.Inspect(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		l, err := store.Register(ctx, library.Library{Root: root, Kind: "local"})
		if err != nil {
			t.Fatal(err)
		}
		j, err := store.Start(ctx, l, scanner.Scope{Mode: "incremental", Workers: 1}, dir, false)
		if err != nil {
			t.Fatal(err)
		}
		now := time.Now().UTC()
		f := &scanner.File{Name: "photo", Size: 9}
		f.Evidence = scanner.Evidence{BLAKE3: digest, MD5: md, Verified: &now}
		if err = j.Stage(scanner.Record{Type: "entry", Path: "photo", File: f}); err != nil {
			t.Fatal(err)
		}
		if _, err = j.Finalize(ctx, scanner.Summary{Files: 1, Bytes: 9}, 10, false); err != nil {
			t.Fatal(err)
		}
		return j.ID
	}
	const api = "/api/v1/comparisons"
	request := func(method, path, body string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, api+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	x, y := strings.Repeat("c", 32), strings.Repeat("d", 32)
	ref := seed(a, x)
	for _, test := range []struct{ id, evidence, outcome string }{
		{seed("", x), "md5_size", "inconclusive"},
		{seed(b, x), "modified", "incomplete"},
		{seed(a, y), "blake3", "verified"},
		{seed("", y), "modified", "incomplete"},
	} {
		body := fmt.Sprintf(`{"source":[{"snapshot_id":"%s"}],"target":[{"snapshot_id":"%s"}]}`, ref, test.id)
		var job struct {
			ID, State, Outcome string
			Summary            comparison.Summary
		}
		if err = json.Unmarshal([]byte(request("POST", "", body, 202)), &job); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(10 * time.Second)
		for job.State == "pending" && time.Now().Before(deadline) {
			runtime.Gosched()
			if err = json.Unmarshal([]byte(request("GET", "/"+job.ID, "", 200)), &job); err != nil {
				t.Fatal(err)
			}
		}
		if job.Outcome != test.outcome || job.Summary.Probable.Count != 0 ||
			(job.Summary.Verified.Count == 1) != (test.evidence == "blake3") ||
			(job.Summary.Checksum.Count == 1) != (test.evidence == "md5_size") {
			t.Fatalf("%+v got %+v", test, job)
		}
		for _, entry := range []string{"1", "2"} {
			page := request("GET", "/"+job.ID+"/candidates?entry="+entry, "", 200)
			if !strings.Contains(page, `"evidence":"`+test.evidence+`"`) {
				t.Fatalf("%+v: %s", test, page)
			}
		}
	}
}
