package exploration

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"mime"
	"net/http"
	"slices"
	"strings"

	"github.com/se0wtf/filescan/internal/library"
	"github.com/se0wtf/filescan/internal/scanner"
)

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if typ, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); typ != "application/json" {
		fail(w, 415, "expected JSON")
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if dec.Decode(v) != nil || dec.Decode(new(any)) != io.EOF {
		fail(w, 400, "invalid JSON request")
		return false
	}
	return true
}

func (s *Service) overview(w http.ResponseWriter, r *http.Request) {
	p, err := parsePage(r, "")
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	items, err := s.store.Overview(r.Context(), "", p.limit+1, p.offset)
	if err != nil {
		readError(w, err)
		return
	}
	for i, o := range items {
		if o.Job != "" {
			if e, ok := s.state(o.Job); ok {
				items[i].Status = e.Status
			}
		}
	}
	sendPage(w, p, items, map[string]any{"roots": s.config.Roots, "s3_connections": slices.Sorted(maps.Keys(s.config.S3))})
}

func (s *Service) snapshots(w http.ResponseWriter, r *http.Request) {
	p, err := parsePage(r, "")
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	items, err := s.store.Snapshots(r.Context(), r.PathValue("id"), p.limit+1, p.offset)
	if err != nil {
		readError(w, err)
		return
	}
	sendPage(w, p, items, nil)
}

func (s *Service) register(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Connection string   `json:"connection"`
		Bucket     string   `json:"bucket"`
		Prefix     string   `json:"prefix"`
		Root       string   `json:"root"`
		Name       string   `json:"name"`
		Kind       string   `json:"type"`
		ID         string   `json:"library_id"`
		Exclude    []string `json:"exclude"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Kind == "s3" {
		c, ok := s.config.S3[in.Connection]
		if !ok {
			fail(w, 403, "choose a configured S3 connection")
			return
		}
		root := library.S3Root{Connection: in.Connection, Endpoint: c.Endpoint, Bucket: in.Bucket, Prefix: in.Prefix}
		if in.Root != "" || in.ID != "" || root.Normalize() != nil || library.ValidatePatterns(in.Exclude) != nil {
			fail(w, 400, "invalid S3 library")
			return
		}
		l, err := s.store.RegisterS3(r.Context(), in.Name, root, in.Exclude)
		if err != nil {
			fail(w, 409, "S3 library overlaps an existing root")
			return
		}
		reply(w, 201, l)
		return
	}
	if in.Connection != "" || in.Bucket != "" || in.Prefix != "" {
		fail(w, 400, "expected S3 storage")
		return
	}
	if !slices.Contains(s.config.Roots, in.Root) {
		fail(w, 403, "choose a configured server root")
		return
	}
	if in.Kind == "" {
		in.Kind = "local"
	}
	if _, err := (scanner.Scope{}).Resolve(in.Kind); err != nil || library.ValidatePatterns(in.Exclude) != nil {
		fail(w, 400, "invalid storage type or exclusions")
		return
	}
	root, err := library.Inspect(in.Root)
	if err != nil || root.Path != in.Root {
		fail(w, 409, "configured root unavailable or not canonical")
		return
	}
	l, err := s.store.Register(r.Context(), library.Library{Root: root, ID: in.ID, Name: in.Name, Kind: in.Kind, Exclusions: in.Exclude})
	if err != nil {
		fail(w, 409, "library identity, overlap or scan conflict")
		return
	}
	reply(w, 201, l)
}

func (s *Service) keep(ctx context.Context) (int, error) {
	stored, err := s.store.Retention(ctx)
	return s.config.Retention(stored).Value, err
}

func (s *Service) policy(w http.ResponseWriter, r *http.Request) {
	ctx, id := r.Context(), r.PathValue("id")
	keep, err := s.keep(ctx)
	if err != nil {
		readError(w, err)
		return
	}
	switch {
	case strings.HasSuffix(r.URL.Path, "/pin"):
		var in struct {
			Pinned *bool `json:"pinned"`
		}
		if !decode(w, r, &in) {
			return
		}
		if in.Pinned == nil {
			fail(w, 400, "set pinned")
			return
		}
		err = s.store.Pin(ctx, id, *in.Pinned, keep)
	case strings.HasSuffix(r.URL.Path, "/disable"):
		var in struct {
			Disabled *bool `json:"disabled"`
		}
		if !decode(w, r, &in) {
			return
		}
		if in.Disabled == nil {
			fail(w, 400, "set disabled")
			return
		}
		err = s.store.Disable(ctx, id, *in.Disabled)
	case strings.HasSuffix(r.URL.Path, "/retention"):
		var in struct {
			Retention *int `json:"retention"`
			Inherit   bool `json:"inherit"`
		}
		if !decode(w, r, &in) {
			return
		}
		if (in.Retention == nil) != in.Inherit || in.Retention != nil && (*in.Retention < 1 && *in.Retention != -1) {
			fail(w, 400, "set retention to a positive count, -1 or inherit")
			return
		}
		err = s.store.Retain(ctx, id, in.Retention, keep)
	case strings.HasSuffix(r.URL.Path, "/remove"):
		var in struct {
			Confirmed bool `json:"confirmed"`
		}
		if !decode(w, r, &in) {
			return
		}
		if !in.Confirmed {
			fail(w, 409, "confirm removal of library history")
			return
		}
		err = s.store.Remove(ctx, id, true)
	}
	if err != nil {
		fail(w, 409, "unknown item or unfinished scan")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
