package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/se0wtf/filescan/internal/config"
)

func TestPrecedence(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_DATA_HOME", dir)
	for _, key := range []string{"FILESCAN_RETENTION", "FILESCAN_DATABASE", "FILESCAN_LISTEN"} {
		t.Setenv(key, "")
	}
	cfg, err := config.Load(nil)
	if err != nil || cfg.Listen != "127.0.0.1:8080" || cfg.Database != filepath.Join(dir, "filescan", "filescan.db") || cfg.Retention(0).Value != 10 {
		t.Fatal(cfg, err)
	}
	if got := cfg.Retention(6); got.Value != 6 || got.Locked || got.Source != "web" {
		t.Fatal(got)
	}
	f := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(f, []byte("retention=7\n[database]\npath='/data/test.db'"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		env    string
		args   []string
		want   int
		source string
	}{{"", nil, 7, "toml"}, {"8", nil, 8, "environment"}, {"8", []string{"--retention", "9"}, 9, "flag"}} {
		t.Setenv("FILESCAN_RETENTION", test.env)
		cfg, err := config.Load(append([]string{"--config", f}, test.args...))
		if err != nil {
			t.Fatal(err)
		}
		if got := cfg.Retention(6); got.Value != test.want || !got.Locked || got.Source != test.source || cfg.Database != "/data/test.db" {
			t.Fatal(got, cfg)
		}
	}
}
