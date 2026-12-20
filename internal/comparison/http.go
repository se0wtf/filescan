// Package comparison evaluates fixed selections from the catalog.
package comparison

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/google/uuid"
	"github.com/se0wtf/filescan/internal/catalog"
	"github.com/se0wtf/filescan/internal/config"
)

const endpoint = "/api/v1/comparisons"

type request struct {
	Source []catalog.Choice `json:"source"`
	Target []catalog.Choice `json:"target"`
	Mode   string           `json:"mode"`
}
type status struct {
	Extra *Amount `json:"extra,omitempty"`
	Phase string  `json:"phase"`

	Progress int64    `json:"processed"`
	Summary  *Summary `json:"summary,omitempty"`
	Outcome  string   `json:"outcome"`

	ID     string             `json:"id"`
	Mode   string             `json:"mode"`
	State  string             `json:"state"`
	Source []catalog.Snapshot `json:"source"`
	Target []catalog.Snapshot `json:"target"`
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}
func problem(w http.ResponseWriter, code int, msg string) {
	reply(w, code, map[string]string{"error": msg})
}
func validMode(s string) bool { return s == "content" || s == "copy" || s == "exact" }
func Register(mux *http.ServeMux, store *catalog.Store, c config.Config) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	s := &Service{store: store, config: c, jobs: make(map[string]*job), ctx: ctx, cancel: cancel}
	mux.HandleFunc("GET "+endpoint+"/{id}", s.read)
	mux.HandleFunc("DELETE "+endpoint+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !s.remove(r.PathValue("id")) {
			problem(w, 409, "no completed comparison to discard")
			return
		}
		reply(w, 200, map[string]bool{"discarded": true})
	})
	mux.HandleFunc("GET "+endpoint+"/{id}/results", s.read)
	mux.HandleFunc("GET "+endpoint+"/{id}/candidates", s.read)

	mux.HandleFunc("POST "+endpoint, func(w http.ResponseWriter, r *http.Request) {
		if typ, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); typ != "application/json" {
			problem(w, 415, "expected JSON")
			return
		}
		var q request
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		dec.DisallowUnknownFields()
		if dec.Decode(&q) != nil || dec.Decode(new(any)) != io.EOF {
			problem(w, 400, "invalid comparison request")
			return
		}
		if q.Mode == "" {
			q.Mode = "content"
		}
		if !validMode(q.Mode) {
			problem(w, 400, "invalid mode")
			return
		}
		sel, err := store.Select(r.Context(), q.Source, q.Target)
		if errors.Is(err, catalog.ErrSelection) {
			problem(w, 400, err.Error())
			return
		}
		if err != nil {
			problem(w, 503, "catalog unavailable")
			return
		}
		st := status{Phase: "reading", ID: uuid.NewString(), Mode: q.Mode, State: "pending", Outcome: "pending", Source: sel.Sides[0], Target: sel.Sides[1]}
		if !s.start(st, sel) {
			sel.Close()
			problem(w, 503, "comparison capacity reached")
			return
		}
		reply(w, 202, st)
	})
	return s
}

func (s *Service) read(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.mu.Lock()
	j := s.jobs[id]
	s.mu.Unlock()
	if j == nil {
		problem(w, 404, "unknown or expired comparison")
		return
	}
	win, err := parseWindow(r)
	if err != nil {
		problem(w, 400, err.Error())
		return
	}
	st := j.initial
	st.Progress = j.progress.Load()
	st.Phase = phases[j.phase.Load()]
	side := 0
	if r.URL.Query().Get("reverse") == "true" {
		side = 1
		st.Source, st.Target = st.Target, st.Source
	}
	if mode := r.URL.Query().Get("mode"); mode != "" {
		if !validMode(mode) {
			problem(w, 400, "invalid mode")
			return
		}
		st.Mode = mode
	}
	select {
	case <-j.done:
		if j.failed {
			problem(w, 500, "comparison failed")
			return
		}
		st.Source, st.Target = j.resolved[side], j.resolved[1-side]
		st.State = "complete"
		st.Phase = "complete"
		st.Progress = j.progress.Load()
		inverse := &j.summaries[1-side]
		switch st.Mode {
		case "content":
			st.Extra = &inverse.MissingFiles
		case "copy":
			st.Extra = &inverse.CopyShort
		case "exact":
			st.Extra = &inverse.ExactShort
		}
		st.Summary = &j.summaries[side]
		st.Outcome = st.Summary.outcome(st.Mode)
	default:
		reply(w, 200, st)
		return
	}
	if r.URL.Path == endpoint+"/"+id {
		reply(w, 200, st)
		return
	}
	var p page

	if r.URL.Path == endpoint+"/"+id+"/candidates" {
		p, err = j.candidates(r, win)
	} else {
		p, err = j.results(r, side, st.Mode, win)
	}
	if errors.Is(err, badQuery) {
		problem(w, 400, err.Error())
		return
	}
	if err != nil {
		problem(w, 500, "cannot read results")
		return
	}
	reply(w, 200, p)
}
