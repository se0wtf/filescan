package comparison

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
)

var badQuery = errors.New("invalid result query")

// A cursor belongs to one immutable result set and one filter/order.
// Positions remain stable even after the underlying snapshots expire.
type window struct {
	offset, limit int
	scope         [32]byte
}

func (w window) cursor(n int) string {
	var buf [24]byte
	copy(buf[:], w.scope[:16])
	binary.BigEndian.PutUint64(buf[16:], uint64(n))
	return base64.RawURLEncoding.EncodeToString(buf[:])
}
func parseWindow(r *http.Request) (window, error) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	w := window{limit: 100}
	if err != nil {
		return w, badQuery
	}
	for key, values := range q {
		if len(values) != 1 {
			return w, badQuery
		}
		switch key {
		case "reverse", "probable", "direct":
			if values[0] != "true" && values[0] != "false" {
				return w, badQuery
			}
		case "limit":
			w.limit, err = strconv.Atoi(values[0])
			if err != nil || w.limit < 1 || w.limit > 200 {
				return w, badQuery
			}
		case "hide", "mode", "cursor", "entry", "view", "folder", "folder_bytes", "library_id", "extension", "finding", "sort":
		default:
			return w, badQuery
		}
	}
	token := q.Get("cursor")
	q.Del("cursor")
	w.scope = sha256.Sum256([]byte(r.URL.Path + "?" + q.Encode()))
	if token != "" {
		b, err := base64.RawURLEncoding.DecodeString(token)
		if err != nil || len(b) != 24 {
			return w, badQuery
		}
		w.offset = int(binary.BigEndian.Uint64(b[16:]))
		if w.offset < 1 || w.cursor(w.offset) != token {
			return w, badQuery
		}
	}
	return w, nil
}

type selection struct {
	scope, filter, order, prefix string
	args                         []any
	extra, show, folders         bool
}

func selectRows(q url.Values, side int, mode string) (selection, error) {
	finding := q.Get("finding")
	s := selection{scope: "side=?", show: q.Get("probable") != "false", extra: finding == "extra", folders: q.Get("view") == "folders"}
	var ok bool
	s.filter, ok = filters[finding]
	if !ok || (!s.folders && q.Get("view") != "" && q.Get("view") != "files") {
		return s, badQuery
	}
	switch q.Get("sort") {
	case "", "path":
		s.order = "path,lib,id"
	case "size":
		s.order = "size DESC,path,lib,id"
	case "extension", "directory":
		if s.folders {
			return s, badQuery
		}
		s.order = "ext,path,lib,id"
		if q.Get("sort") == "directory" {
			s.order = "substr(CAST(path AS BLOB),1,length(CAST(path AS BLOB))-length(CAST(name AS BLOB))),path,lib,id"
		}
	case "library":
		s.order = "lib,path,id"
	default:
		return s, badQuery
	}
	if s.extra {
		side = 1 - side
		if mode != "content" {
			s.filter = mode + "_short"
		}
	} else if finding == "" && mode != "content" {
		s.filter += " OR " + mode + "_short OR " + mode + "_unknown"
	}
	if !s.show && (finding == "probable" || finding == "ambiguous") {
		s.filter = "0"
	}
	s.args = []any{side}
	if finding == "error" || finding == "excluded" {
		s.scope = "1"
		s.args = nil
	}
	if lib := q.Get("library_id"); lib != "" {
		s.scope += " AND lib=?"
		s.args = append(s.args, lib)
	}
	if ext := q.Get("extension"); ext != "" {
		s.scope += " AND ext=?"
		s.args = append(s.args, ext)
	}
	dir := q.Get("folder")
	if encoded := q.Get("folder_bytes"); encoded != "" {
		raw, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil || dir != "" {
			return s, badQuery
		}
		dir = string(raw)
	}
	if dir != "" {
		if path.Clean(dir) != dir || dir == "." || dir == ".." || strings.HasPrefix(dir, "/") || strings.HasPrefix(dir, "../") || strings.ContainsRune(dir, 0) {
			return s, badQuery
		}
		s.prefix = dir + "/"
		s.scope += " AND path>=? AND path<?"
		s.args = append(s.args, s.prefix, dir+"0")
	}
	if q.Get("direct") == "true" {
		if s.folders {
			return s, badQuery
		}
		s.scope += " AND instr(substr(CAST(path AS BLOB),?),x'2f')=0"
		s.args = append(s.args, len(s.prefix)+1)
	}
	return s, nil
}
