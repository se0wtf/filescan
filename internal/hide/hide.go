// Package hide filters inventory display queries without changing scan evidence.
package hide

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	"modernc.org/sqlite"
)

type Rule struct {
	Pattern string `json:"pattern,omitempty"`
	Folder  string `json:"folder,omitempty"`
}

var invalid = errors.New("invalid hide rules")

func compile(rule Rule) (*regexp.Regexp, error) {
	if (rule.Pattern == "") == (rule.Folder == "") {
		return nil, invalid
	}
	value := rule.Pattern + rule.Folder
	if len(value) > 1024 || strings.ContainsRune(value, 0) {
		return nil, invalid
	}
	parts := strings.Split(value, "/")
	for _, p := range parts {
		if p == "" || p == "." || p == ".." {
			return nil, invalid
		}
	}
	if rule.Folder != "" {
		return regexp.Compile("^" + regexp.QuoteMeta(value) + "/")
	}
	var b strings.Builder
	b.WriteString("^")
	if len(parts) == 1 {
		b.WriteString("(?:[^/]+/)*")
	}
	for i, p := range parts {
		last := i == len(parts)-1
		if p == "**" && !last {
			b.WriteString("(?:[^/]+/)*")
			continue
		}
		if last && i > 0 && (p == "*" || p == "**") {
			b.WriteString("(?s:.+)")
			break
		}
		b.WriteString(strings.ReplaceAll(regexp.QuoteMeta(p), `\*`, "[^/]*"))
		if !last {
			b.WriteString("/")
		}
	}
	return regexp.Compile(b.String() + "$")
}

// SQLite connections are pooled. Bind a request-local handle so the scalar
// function can reuse compiled patterns across rows without retaining them.
type Filter int64
type matchers map[string][]*regexp.Regexp

var active sync.Map
var sequence atomic.Int64

func Parse(raw string) (Filter, error) {
	if raw == "" {
		return 0, nil
	}
	var groups map[string][]Rule
	if len(raw) > 32768 || !utf8.ValidString(raw) || json.Unmarshal([]byte(raw), &groups) != nil || len(groups) == 0 {
		return 0, invalid
	}
	m := matchers{}
	for lib, rules := range groups {
		if lib == "" || len(rules) == 0 || len(rules) > 64 {
			return 0, invalid
		}
		for _, rule := range rules {
			re, err := compile(rule)
			if err != nil {
				return 0, invalid
			}
			m[lib] = append(m[lib], re)
		}
	}
	f := Filter(sequence.Add(1))
	active.Store(f, m)
	return f, nil
}
func (f Filter) Close() {
	if f != 0 {
		active.Delete(f)
	}
}

func init() {
	sqlite.MustRegisterScalarFunction("path_visible", 3, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		id, ok := args[0].(int64)
		if !ok {
			return nil, invalid
		}
		v, ok := active.Load(Filter(id))
		if !ok {
			return nil, invalid
		}
		lib, _ := args[1].(string)
		path, _ := args[2].(string)
		if b, ok := args[2].([]byte); ok {
			path = string(b)
		}
		for _, re := range v.(matchers)[lib] {
			if re.MatchString(path) {
				return int64(0), nil
			}
		}
		return int64(1), nil
	})
}
