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
	Database, Listen string
	Roots            []string
	Exclude          []string
	override         Setting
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
	dir, err := os.UserConfigDir()
	if err != nil {
		return c, err
	}
	flags := flag.NewFlagSet("filescan", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	file := flags.String("config", "", "TOML file")
	for _, k := range []string{"listen", "database", "retention", "roots"} {
		flags.String(k, "", "")
	}
	if add != nil {
		add(flags)
	}
	if err = flags.Parse(args); err != nil || flags.NArg() != 0 {
		return c, errors.New("invalid arguments, see filescan help")
	}
	explicit := *file != ""
	if !explicit {
		*file = filepath.Join(dir, "filescan", "config.toml")
	}
	var t struct {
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
		if env := os.Getenv("FILESCAN_" + strings.ToUpper(key)); env != "" {
			return env, "environment"
		}
		if fromFile != "" {
			return fromFile, "toml"
		}
		return fallback, "default"
	}
	c.Database, _ = resolve("database", t.Database.Path, filepath.Join(base, "filescan", "filescan.db"))
	c.Database, err = filepath.Abs(c.Database)
	if err != nil {
		return c, err
	}
	c.Listen, _ = resolve("listen", t.Listen, "127.0.0.1:8080")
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
