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

func TestScanDirectory(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("FILESCAN_SCAN_DIR", "")
	c, err := config.Load(nil)
	if err != nil || c.ScanDir != filepath.Join(dir, "filescan", "scan") || c.Connection != filepath.Join(dir, "filescan", "connection.json") {
		t.Fatal(c, err)
	}
	file := filepath.Join(dir, "test.toml")
	if err = os.WriteFile(file, []byte("scan_dir='/toml'"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		env   string
		flags []string
		want  string
	}{
		{"", nil, "/toml"}, {"/env", nil, "/env"}, {"/env", []string{"--scan-dir", "/flag"}, "/flag"},
	} {
		t.Setenv("FILESCAN_SCAN_DIR", test.env)
		c, err = config.Load(append([]string{"--config", file}, test.flags...))
		if err != nil || c.ScanDir != test.want {
			t.Fatal(c, err)
		}
	}
}

func TestS3EndpointScope(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	file := filepath.Join(dir, "config.toml")
	load := func(endpoint string) (config.Config, error) {
		data := `[s3.backup]
endpoint = "` + endpoint + `"
region = "us-east-1"
access_key_env = "TEST_S3_ID"
secret_key_env = "TEST_S3_SECRET"
`
		if err := os.WriteFile(file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		return config.Load([]string{"--config", file})
	}
	for _, invalid := range []string{"http://example.org", "https://name@example.org", "https://example.org/bucket", "https://example.org?redirect=1", "https://example.org#fragment", "file:///tmp"} {
		if _, err := load(invalid); err == nil {
			t.Errorf("accepted %q", invalid)
		}
	}
	c, err := load("https://BACKUP.example.org:443/")
	if err != nil || c.S3["backup"].Endpoint != "https://backup.example.org" {
		t.Fatal("expected canonical endpoint without credentials")
	}
}

func TestLogPrecedence(t *testing.T) {
	d := t.TempDir()
	file := filepath.Join(d, "level.toml")
	if err := os.WriteFile(file, []byte("log_level='warn'"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ env, flag, want string }{{"", "", "warn"}, {"error", "", "error"}, {"error", "debug", "debug"}} {
		t.Setenv("FILESCAN_LOG_LEVEL", tc.env)
		args := []string{"--config", file}
		if tc.flag != "" {
			args = append(args, "--log-level", tc.flag)
		}
		c, err := config.Load(args)
		if err != nil || c.LogLevel != tc.want {
			t.Fatal(c.LogLevel, err)
		}
	}
}
