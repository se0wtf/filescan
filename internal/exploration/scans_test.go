package exploration_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/se0wtf/filescan/internal/catalog"
	"github.com/se0wtf/filescan/internal/config"
	"github.com/se0wtf/filescan/internal/exploration"
	"github.com/se0wtf/filescan/internal/library"
	"github.com/se0wtf/filescan/internal/scanner"
)

// Exercise the boundary even when the CLI and server share one catalog and
// the operator has explicitly authorized the CLI's root for server scans.
func TestCheckpointOwnership(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "large"), make([]byte, 65536), 0600); err != nil {
		t.Fatal(err)
	}
	c := config.Config{Database: filepath.Join(t.TempDir(), "state.db"), Roots: []string{dir}}
	store, err := catalog.Open(c.Database, c.Roots)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	root, err := library.Inspect(dir)
	if err != nil {
		t.Fatal(err)
	}
	lib, err := store.Register(t.Context(), library.Library{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	client, err := catalog.Open(c.Database, c.Roots)
	if err != nil {
		t.Fatal(err)
	}
	j, err := client.Start(t.Context(), lib, scanner.Scope{Mode: "full", Workers: 1}, t.TempDir(), true)
	client.Close()
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	service := exploration.Register(mux, store, c)
	defer service.Close()
	call := func(method, route, body string, status int) string {
		t.Helper()
		r := httptest.NewRequest(method, "/api/v1/"+route, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s got %d %s", route, w.Code, w.Body)
		}
		return w.Body.String()
	}
	if strings.Contains(call("GET", "overview", "", 200), j.ID) {
		t.Fatal("CLI progress exposed")
	}
	call("GET", "scans/"+j.ID+"/events", "", 404)
	for _, op := range []string{"resume", "cancel", "pause"} {
		call("POST", "scans/"+j.ID+"/"+op, "{}", 404)
	}
	if err = store.Interrupt(t.Context(), j.ID, true); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"library_id":%q,"bytes_per_second":1024}`, lib.ID)
	var job struct {
		ID string `json:"scan_id"`
	}
	if err = json.Unmarshal([]byte(call("POST", "scans", body, 202)), &job); err != nil || job.ID == "" {
		t.Fatal("missing server job")
	}
	if err = store.Interrupt(t.Context(), job.ID, true); err == nil {
		t.Fatal("CLI cancelled server job")
	}
	call("GET", "scans/"+job.ID, "", 200)
	service.Close()
	if _, err = store.ServerCheckpoint(t.Context(), job.ID); err != nil {
		t.Fatal("shutdown lost checkpoint", err)
	}
	if _, err = store.Resume(t.Context(), job.ID, -1, -1); err == nil {
		t.Fatal("CLI resumed server job")
	}
	if snapshots, err := store.Snapshots(t.Context(), lib.ID, 10, 0); err != nil || len(snapshots) != 0 {
		t.Fatal("partial snapshot published", err)
	}
}
