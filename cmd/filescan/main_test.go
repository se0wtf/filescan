//go:build linux

package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/se0wtf/filescan/internal/config"
)

func TestSettingsRestart(t *testing.T) {
	c := config.Config{Database: filepath.Join(t.TempDir(), "state.db"), Listen: "127.0.0.1:8080"}
	var token string
	for i := range 2 {
		app, err := openServer(c)
		if err != nil {
			t.Fatal(err)
		}
		secret, err := os.ReadFile(c.Database + ".token")
		if err != nil {
			t.Fatal(err)
		}
		if i == 1 && token != string(secret) {
			t.Fatal("token changed")
		}
		token = string(secret)
		if fi, err := os.Stat(c.Database + ".token"); err != nil || fi.Mode().Perm() != 0600 {
			t.Fatal("token permissions")
		}
		call := func(method, origin string, want int) string {
			req := httptest.NewRequest(method, "http://localhost/api/v1/settings", strings.NewReader(`{"retention":23}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", origin)
			rr := httptest.NewRecorder()
			app.handler.ServeHTTP(rr, req)
			if rr.Code != want || strings.Contains(rr.Body.String(), strings.TrimSpace(token)) {
				t.Fatalf("unexpected settings response (%d)", rr.Code)
			}
			return rr.Body.String()
		}
		if i == 0 {
			call("PUT", "https://other.invalid", 403)
			call("PUT", "http://localhost", 200)
		}
		if !strings.Contains(call("GET", "http://localhost", 200), `"value":23`) {
			t.Fatal("retention not persisted")
		}
		if err = app.store.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
