package transfer

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/se0wtf/filescan/internal/catalog"
	"github.com/se0wtf/filescan/internal/config"
)

// A fresh handler and database connection must recover the last durable
// offset without trusting a client-supplied position.
func TestPartialUploadAcrossRestart(t *testing.T) {
	cfg := config.Config{Database: filepath.Join(t.TempDir(), "state.db")}
	if err := catalog.EnsureToken(cfg.Database, nil); err != nil {
		t.Fatal(err)
	}
	token, err := os.ReadFile(cfg.Database + ".token")
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.NewString()
	init, err := json.Marshal(descriptor{id, 4096, strings.Repeat("a", 64)})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		store, err := catalog.Open(cfg.Database, nil)
		if err != nil {
			t.Fatal(err)
		}
		mux := http.NewServeMux()
		if err = Register(mux, store, cfg); err != nil {
			t.Fatal(err)
		}
		request := func(method, path string, data []byte, auth bool, want int) response {
			t.Helper()
			r := httptest.NewRequest(method, endpoint+path, bytes.NewReader(data))
			if auth {
				r.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
			}
			r.Header.Set("Upload-Offset", "0")
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			if w.Code != want || bytes.Contains(w.Body.Bytes(), bytes.TrimSpace(token)) {
				t.Fatalf("unexpected %s response, status %d", method, w.Code)
			}
			var res response
			if want == 200 && json.Unmarshal(w.Body.Bytes(), &res) != nil {
				t.Fatal("expected JSON")
			}
			return res
		}
		if i == 0 {
			request("POST", "", init, false, 401)
			request("POST", "", init, true, 200)
			request("PATCH", "/"+id, make([]byte, 1024), true, 200)
		} else {
			request("GET", "/"+id, nil, false, 401)
			request("POST", "/"+id+"/complete", nil, false, 401)
			request("PATCH", "/"+id, []byte{1}, false, 401)
			request("PATCH", "/"+id, []byte{1}, true, 409)
			res := request("POST", "", init, true, 200)
			if res.Offset != 1024 || res.Accepted != "" {
				t.Fatal("interrupted upload lost its position or received a receipt")
			}
		}
		if err = store.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestConnectionPrivacy(t *testing.T) {
	home := t.TempDir()
	cfg := config.Config{Database: filepath.Join(home, "db"), Connection: filepath.Join(home, "config", "connection.json")}
	store, err := catalog.Open(cfg.Database, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	token := rand.Text()
	for _, url := range []string{"file:///tmp/server", "https://user@example.com", "https://example.com?query"} {
		if Save(store, cfg, url, token) == nil {
			t.Fatal("accepted invalid URL")
		}
	}
	if err = Save(store, cfg, "https://example.com/", token); err != nil {
		t.Fatal(err)
	}
	c, err := Load(cfg.Connection)
	if err != nil || c.Token != token || c.URL != "https://example.com" {
		t.Fatal("could not load private connection")
	}
	if err = os.Chmod(cfg.Connection, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err = Load(cfg.Connection); err == nil {
		t.Fatal("accepted insecure permissions")
	}
}
