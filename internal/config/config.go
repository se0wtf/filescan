// Package config resolves startup options and the origin of editable settings.
package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

type Config struct {
	LogLevel                              string
	NoEstimate                            bool
	S3                                    map[string]S3Connection `json:"-"`
	Database, Listen, ScanDir, Connection string
	Offline, JSON, Quiet                  bool
	Roots                                 []string
	Exclude                               []string
	override                              Setting
}

type Setting struct {
	Value  int    `json:"value"`
	Source string `json:"source"`
	Locked bool   `json:"locked"`
}

func (c Config) Retention(stored int) Setting {
	if c.override.Locked {
		return c.override
	}
	if stored != 0 {
		return Setting{stored, "web", false}
	}
	return Setting{10, "default", false}
}

var ErrArguments = errors.New("invalid arguments, see filescan help")

func Load(args []string) (Config, error) {
	return LoadFlags(args, nil)
}

func LoadFlags(args []string, add func(*flag.FlagSet)) (Config, error) {
	var c Config
	home, err := os.UserHomeDir()
	if err != nil {
		return c, err
	}
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		base = filepath.Join(home, ".local", "share")
	}
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		dir, err = os.UserConfigDir()
		if err != nil {
			return c, err
		}
	} else if !filepath.IsAbs(dir) {
		return c, errors.New("XDG_CONFIG_HOME must be absolute")
	}
	flags := flag.NewFlagSet("filescan", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.BoolVar(&c.Offline, "offline", false, "skip delivery")
	flags.BoolVar(&c.JSON, "json", false, "JSON events")
	flags.BoolVar(&c.Quiet, "quiet", false, "suppress progress and entries")
	flags.String("log-level", "", "diagnostic level")
	file := flags.String("config", "", "TOML file")
	for _, k := range []string{"listen", "database", "retention", "roots", "scan-dir"} {
		flags.String(k, "", "")
	}
	if add != nil {
		add(flags)
	}
	if err = flags.Parse(args); err != nil || flags.NArg() != 0 {
		return c, ErrArguments
	}
	explicit := *file != ""
	if !explicit {
		*file = filepath.Join(dir, "filescan", "config.toml")
	}
	var t struct {
		LogLevel  string                  `toml:"log_level"`
		S3        map[string]S3Connection `toml:"s3"`
		ScanDir   string                  `toml:"scan_dir"`
		Listen    string
		Database  struct{ Path string }
		Retention *int
		Roots     []string
		Exclude   []string
	}
	data, err := os.ReadFile(*file)
	if err == nil {
		if toml.NewDecoder(strings.NewReader(string(data))).DisallowUnknownFields().Decode(&t) != nil {
			return c, errors.New("invalid FileScan TOML configuration")
		}
	} else if explicit || !errors.Is(err, os.ErrNotExist) {
		return c, err
	}
	resolve := func(key, fromFile, fallback string) (string, string) {
		if f := flags.Lookup(key); f.Value.String() != "" {
			return f.Value.String(), "flag"
		}
		if env := os.Getenv("FILESCAN_" + strings.ToUpper(strings.ReplaceAll(key, "-", "_"))); env != "" {
			return env, "environment"
		}
		if fromFile != "" {
			return fromFile, "toml"
		}
		return fallback, "default"
	}
	c.LogLevel, _ = resolve("log-level", t.LogLevel, "info")
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return c, fmt.Errorf("%w: log level must be debug, info, warn or error", ErrArguments)
	}
	c.Connection = filepath.Join(dir, "filescan", "connection.json")
	c.ScanDir, _ = resolve("scan-dir", t.ScanDir, filepath.Join(base, "filescan", "scan"))
	c.ScanDir, err = filepath.Abs(c.ScanDir)
	if err != nil {
		return c, err
	}
	c.Database, _ = resolve("database", t.Database.Path, filepath.Join(base, "filescan", "filescan.db"))
	c.Database, err = filepath.Abs(c.Database)
	if err != nil {
		return c, err
	}
	c.Listen, _ = resolve("listen", t.Listen, "127.0.0.1:8080")
	c.S3 = t.S3
	if err = validateS3(c.S3); err != nil {
		return c, err
	}
	c.Roots = t.Roots
	c.Exclude = t.Exclude
	if roots, _ := resolve("roots", "", ""); roots != "" {
		c.Roots = filepath.SplitList(roots)
	}
	for _, root := range c.Roots {
		if !filepath.IsAbs(root) {
			return c, errors.New("library roots must be absolute")
		}
	}
	var raw string
	if t.Retention != nil {
		raw = strconv.Itoa(*t.Retention)
	}
	value, source := resolve("retention", raw, "10")
	n, err := strconv.Atoi(value)
	if err != nil || n == 0 || n < -1 {
		return c, fmt.Errorf("retention must be positive or -1 (unlimited)")
	}
	c.override = Setting{n, source, source != "default"}
	return c, nil
}
