// Package exploration exposes inventory reads and manual NAS scan controls.
package exploration

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/se0wtf/filescan/internal/catalog"
	"github.com/se0wtf/filescan/internal/config"
	"github.com/se0wtf/filescan/internal/hide"
)

type Service struct {
	activity
	store  *catalog.Store
	config config.Config
}

func Register(mux *http.ServeMux, store *catalog.Store, c config.Config) *Service {
	s := &Service{store: store, config: c}
	s.jobs = make(map[string]*run)
	s.ctx, s.stop = context.WithCancel(context.Background())
	mux.HandleFunc("POST /api/v1/scans", s.launch)
	mux.HandleFunc("POST /api/v1/scans/{id}/resume", s.launch)
	mux.HandleFunc("POST /api/v1/scans/{retry}/retry", s.launch)
	mux.HandleFunc("GET /api/v1/scans/{id}/errors", s.scanErrors)
	mux.HandleFunc("POST /api/v1/scans/{id}/{action}", s.interrupt)
	mux.HandleFunc("GET /api/v1/scans/{id}", s.events)
	mux.HandleFunc("GET /api/v1/scans/{id}/events", s.events)
	mux.HandleFunc("GET /api/v1/overview", s.overview)
	mux.HandleFunc("GET /api/v1/libraries", s.overview)
	mux.HandleFunc("POST /api/v1/libraries", s.register)
	mux.HandleFunc("GET /api/v1/libraries/{id}/snapshots", s.snapshots)
	for _, route := range []string{"libraries/{id}/disable", "libraries/{id}/retention", "libraries/{id}/remove", "snapshots/{id}/pin"} {
		mux.HandleFunc("POST /api/v1/"+route, s.policy)
	}
	mux.HandleFunc("GET /api/v1/search", s.search)
	mux.HandleFunc("GET /api/v1/snapshots/{id}/entries", s.directory)
	mux.HandleFunc("GET /api/v1/snapshots/{id}/duplicates", s.duplicates)
	mux.HandleFunc("GET /api/v1/snapshots/{id}/entry", s.entry)
	mux.HandleFunc("GET /api/v1/libraries/{id}/history", s.entry)
	return s
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, msg string) {
	reply(w, status, map[string]string{"error": msg})
}

func readError(w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "inventory item not found")
		return
	}
	fail(w, 503, "catalog unavailable")
}

type page struct {
	url.Values
	limit, offset int
	key           string
}

func parsePage(r *http.Request, allowed string) (page, error) {
	v, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return page{}, errors.New("invalid query")
	}
	p := page{Values: v, limit: 100}
	keys := strings.Fields("limit cursor " + allowed)
	for k, values := range v {
		if len(values) != 1 || !slices.Contains(keys, k) || strings.ContainsRune(values[0], 0) {
			return p, errors.New("unknown or repeated parameter")
		}
	}
	if v.Has("limit") {
		p.limit, err = strconv.Atoi(v.Get("limit"))
		if err != nil || p.limit < 1 || p.limit > 200 {
			return p, errors.New("limit must be 1 to 200")
		}
	}
	cursor := v.Get("cursor")
	v.Del("cursor")
	digest := sha256.Sum256([]byte(r.URL.Path + "?" + v.Encode()))
	p.key = base64.RawURLEncoding.EncodeToString(digest[:12])
	if cursor != "" {
		key, num, _ := strings.Cut(cursor, ".")
		p.offset, err = strconv.Atoi(num)
		if key != p.key || err != nil || p.offset < 1 || p.offset > int(^uint(0)>>1)-p.limit {
			return p, errors.New("invalid cursor for query")
		}
	}
	return p, nil
}

func sendPage[T any](w http.ResponseWriter, p page, items []T, fields map[string]any) {
	if fields == nil {
		fields = map[string]any{}
	}
	if len(items) > p.limit {
		items = items[:p.limit]
		fields["next_cursor"] = fmt.Sprintf("%s.%d", p.key, p.offset+p.limit)
	}
	fields["items"] = items
	reply(w, 200, fields)
}

func (p page) relative(key string) (string, error) {
	dir := p.Get(key)
	if p.Has(key + "_bytes") {
		raw, err := base64.StdEncoding.DecodeString(p.Get(key + "_bytes"))
		if err != nil || p.Has(key) {
			return "", errors.New("provide a path or its base64 bytes")
		}
		dir = string(raw)
	}
	if dir != "" && (strings.ContainsRune(dir, 0) || path.Clean(dir) != dir || dir == "." || dir == ".." || strings.HasPrefix(dir, "../") || path.IsAbs(dir)) {
		return "", errors.New("expected a relative inventory path")
	}
	return dir, nil
}

func (p page) filter() (catalog.Filter, error) {
	f := catalog.Filter{
		Name: p.Get("q"), Path: p.Get("path"), Extension: p.Get("extension"), Digest: p.Get("hash"),
		Library: p.Get("library_id"), Snapshot: p.Get("snapshot_id"), History: p.Get("presence") == "history",
	}
	dir, err := p.relative("directory")
	if err != nil {
		return f, err
	}
	f.Directory = dir
	if v := p.Get("presence"); v != "" && v != "current" && !f.History || v != "" && f.Snapshot != "" {
		return f, errors.New("choose current, history or a snapshot")
	}
	if strings.Contains(f.Name, "/") || len(f.Name) > 1024 {
		return f, errors.New("q must be a filename pattern")
	}
	if f.Digest != "" {
		if _, err := hex.DecodeString(f.Digest); err != nil || len(f.Digest) != 32 && len(f.Digest) != 64 {
			return f, errors.New("expected a BLAKE3 or MD5 digest")
		}
	}
	for k, target := range map[string]**int64{"min_size": &f.MinSize, "max_size": &f.MaxSize} {
		if p.Has(k) {
			size, err := strconv.ParseInt(p.Get(k), 10, 64)
			if err != nil || size < 0 {
				return f, errors.New("expected a size in bytes")
			}
			*target = &size
		}
	}
	for k, target := range map[string]**int64{"from": &f.From, "until": &f.Until} {
		if p.Has(k) {
			date, err := time.Parse(time.DateOnly, p.Get(k))
			if err != nil {
				return f, errors.New("expected YYYY-MM-DD")
			}
			sec := date.Unix()
			*target = &sec
		}
	}
	if f.MinSize != nil && f.MaxSize != nil && *f.MinSize > *f.MaxSize || f.From != nil && f.Until != nil && *f.From >= *f.Until {
		return f, errors.New("invalid range")
	}
	return f, nil
}

func (s *Service) search(w http.ResponseWriter, r *http.Request) {
	p, err := parsePage(r, "q path extension hash library_id snapshot_id directory directory_bytes presence min_size max_size from until")
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	f, err := p.filter()
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	items, err := s.store.Search(r.Context(), f, p.limit+1, p.offset)
	if err != nil {
		readError(w, err)
		return
	}
	links := make([]linked, len(items))
	for i, item := range items {
		links[i] = link(item)
	}
	sendPage(w, p, links, nil)
}

func (s *Service) duplicates(w http.ResponseWriter, r *http.Request) {
	p, err := parsePage(r, "hash size hide")
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	id := r.PathValue("id")
	filter, err := hide.Parse(p.Get("hide"))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	defer filter.Close()
	if !p.Has("hash") && !p.Has("size") {
		groups, err := s.store.DuplicateGroups(r.Context(), id, p.limit+1, p.offset, filter)
		if err != nil {
			readError(w, err)
			return
		}
		sendPage(w, p, groups, nil)
		return
	}
	hash := p.Get("hash")
	digest, bad := hex.DecodeString(hash)
	size, err := strconv.ParseInt(p.Get("size"), 10, 64)
	if bad != nil || len(digest) != 32 || err != nil || size < 0 {
		fail(w, 400, "expected BLAKE3 hash and byte size")
		return
	}
	paths, err := s.store.DuplicatePaths(r.Context(), id, strings.ToLower(hash), size, p.limit+1, p.offset, filter)
	if err != nil {
		readError(w, err)
		return
	}
	sendPage(w, p, paths, nil)
}
