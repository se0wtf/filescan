package exploration

import (
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/se0wtf/filescan/internal/catalog"
)

type linked struct {
	catalog.Observation
	Copies  string `json:"copies,omitempty"`
	History string `json:"history"`
}

func link(o catalog.Observation) linked {
	arg := "path=" + url.QueryEscape(o.Path)
	if o.RawPath != nil {
		arg = "path_bytes=" + url.QueryEscape(base64.StdEncoding.EncodeToString(o.RawPath))
	}
	l := linked{Observation: o, History: "libraries/" + o.Library + "/history?" + arg}
	if o.File != nil && o.File.BLAKE3 != "" {
		l.Copies = "search?hash=" + o.File.BLAKE3
	}
	return l
}

func (s *Service) directory(w http.ResponseWriter, r *http.Request) {
	p, err := parsePage(r, "directory directory_bytes sort order folders")
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	dir, err := p.relative("directory")
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	order := p.Get("order")
	if order != "" && order != "asc" && order != "desc" {
		fail(w, 400, "expected asc or desc")
		return
	}
	children, err := s.store.Directory(r.Context(), r.PathValue("id"), dir, p.Get("sort"), order == "desc", p.Get("folders") == "true", p.limit+1, p.offset)
	if errors.Is(err, catalog.ErrSelection) {
		fail(w, 400, "invalid sort")
		return
	}
	if err != nil {
		readError(w, err)
		return
	}
	crumbs := []catalog.Location{catalog.Locate("")}
	for i := range dir {
		if dir[i] == '/' {
			crumbs = append(crumbs, catalog.Locate(dir[:i]))
		}
	}
	if dir != "" {
		crumbs = append(crumbs, catalog.Locate(dir))
	}
	sendPage(w, p, children, map[string]any{"breadcrumbs": crumbs})
}

func (s *Service) entry(w http.ResponseWriter, r *http.Request) {
	p, err := parsePage(r, "path path_bytes")
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	raw, err := p.relative("path")
	if err != nil || raw == "" {
		fail(w, 400, "expected an inventory path")
		return
	}
	if strings.HasSuffix(r.URL.Path, "/history") {
		items, err := s.store.PathHistory(r.Context(), r.PathValue("id"), raw, p.limit+1, p.offset)
		if err != nil {
			readError(w, err)
			return
		}
		sendPage(w, p, items, nil)
		return
	}
	o, err := s.store.Entry(r.Context(), r.PathValue("id"), raw)
	if err != nil {
		readError(w, err)
		return
	}
	reply(w, 200, link(o))
}
