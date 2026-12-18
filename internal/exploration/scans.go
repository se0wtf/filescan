package exploration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/se0wtf/filescan/internal/catalog"
	"github.com/se0wtf/filescan/internal/library"
	"github.com/se0wtf/filescan/internal/objectstore"
	"github.com/se0wtf/filescan/internal/scanner"
)

// Each attempt owns a catalog handle. Closing it releases the library's
// process lock before a new attempt can resume the durable checkpoint.
type activity struct {
	// Serialize short control transitions, never the traversal or progress reads.
	controls sync.Mutex
	mu       sync.Mutex
	jobs     map[string]*run
	wg       sync.WaitGroup
	ctx      context.Context
	stop     context.CancelFunc
}

type run struct {
	event
	progress scanner.Progress
	cancel   context.CancelFunc
}

type event struct {
	ID      string `json:"scan_id"`
	Library string `json:"library_id"`
	Status  string `json:"status"`
	Files   int64  `json:"files"`
	Errors  int64  `json:"errors"`
	Bytes   uint64 `json:"bytes_read"`
	Warning string `json:"warning,omitempty"`
}

func (s *Service) Close() {
	s.stop()
	s.controls.Lock()
	defer s.controls.Unlock()
	s.wg.Wait()
}

func (s *Service) state(id string) (event, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[id]
	if !ok {
		return event{}, false
	}
	e := j.event
	e.Files = j.progress.Files.Load()
	e.Errors = j.progress.Errors.Load()
	e.Bytes = j.progress.BytesRead.Load()
	return e, true
}

func (s *Service) launch(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Library       string `json:"library_id"`
		Mode          string `json:"mode"`
		IncludeHidden bool   `json:"include_hidden"`
		Workers       *int   `json:"workers"`
		Rate          *int64 `json:"bytes_per_second"`
		Confirm       bool   `json:"confirm_empty"`
	}
	if !decode(w, r, &in) {
		return
	}
	s.controls.Lock()
	defer s.controls.Unlock()
	if s.ctx.Err() != nil {
		fail(w, 503, "server shutting down")
		return
	}
	ctx := r.Context()
	id := r.PathValue("id")
	workers, rate := -1, int64(-1)
	if in.Workers != nil {
		workers = *in.Workers
	}
	if in.Rate != nil {
		rate = *in.Rate
	}
	if in.Workers != nil && (workers < 1 || workers > 64) || in.Rate != nil && rate < 0 {
		fail(w, 400, "invalid scan limits")
		return
	}
	retry := r.PathValue("retry")
	if retry != "" {
		if in.Library != "" || in.Mode != "" || in.IncludeHidden || in.Confirm {
			fail(w, 400, "cannot change retry scope")
			return
		}
		prior, err := s.store.Snapshot(ctx, retry)
		if err != nil {
			readError(w, err)
			return
		}
		in.Library = prior.Library.ID
		in.IncludeHidden = prior.IncludeHidden
		in.Mode = prior.Mode
		if in.Mode == "full" {
			in.Mode = "incremental"
		}
	} else if id != "" {
		if in.Library != "" || in.Mode != "" || in.IncludeHidden {
			fail(w, 400, "cannot change checkpoint scope")
			return
		}
		h, err := s.store.ServerCheckpoint(ctx, id)
		if err != nil {
			readError(w, err)
			return
		}
		in.Library = h.Library.ID
	} else if in.Library == "" || in.Confirm {
		fail(w, 400, "choose a library, confirm empty only on resume")
		return
	}
	items, err := s.store.Overview(ctx, in.Library, 1, 0)
	if err != nil {
		readError(w, err)
		return
	}
	if len(items) == 0 {
		fail(w, 404, "unknown library")
		return
	}
	o := items[0]
	if o.Imported || o.S3 == nil && !slices.Contains(s.config.Roots, o.Root.Path) {
		fail(w, 403, "not a configured server library")
		return
	}
	if retry != "" && (o.Snapshot != retry || o.Errors == 0) {
		fail(w, 409, "retry requires the latest partial snapshot")
		return
	}
	if o.Disabled || o.Job != id {
		fail(w, 409, "disabled library or unfinished scan")
		return
	}
	roots := s.config.Roots
	if o.S3 != nil {
		c, ok := s.config.S3[o.S3.Connection]
		if !ok || c.Endpoint != o.S3.Endpoint {
			fail(w, 409, "S3 connection unavailable or changed")
			return
		}
	} else {
		roots = []string{o.Root.Path}
		root, err := library.Inspect(o.Root.Path)
		o.Root.MountID = root.MountID
		if err != nil || root != o.Root {
			fail(w, 409, "root unavailable or changed")
			return
		}
	}
	scope, err := (scanner.Scope{
		Mode: in.Mode, Workers: max(0, workers), Rate: max(0, rate),
		IncludeHidden: in.IncludeHidden, Exclude: s.config.Exclude,
	}).ResolveServer(o.Kind)
	if err != nil {
		fail(w, 400, "invalid scan scope")
		return
	}
	store, err := catalog.Open(s.config.Database, roots)
	if err != nil {
		fail(w, 409, "server catalog unavailable")
		return
	}
	var j *catalog.Job
	if id != "" {
		j, err = store.ResumeServer(ctx, id, workers, rate)
	} else {
		j, err = store.StartServer(ctx, o.Library, scope)
	}
	if err != nil {
		store.Close()
		fail(w, 409, "scan conflict or source changed")
		return
	}
	runCtx, cancel := context.WithCancel(s.ctx)
	e := event{ID: j.ID, Library: o.ID, Status: "running"}
	active := &run{event: e, cancel: cancel}
	s.mu.Lock()
	// Keep at most the latest attempt per library. Snapshots and unfinished
	// work have their own durable listings.
	for key, prior := range s.jobs {
		if prior.Library == o.ID {
			delete(s.jobs, key)
		}
	}
	s.jobs[j.ID] = active
	s.wg.Add(1)
	s.mu.Unlock()
	go s.execute(runCtx, store, j, active, in.Confirm)
	reply(w, 202, e)
}

func (s *Service) execute(ctx context.Context, store *catalog.Store, j *catalog.Job, active *run, confirmed bool) {
	defer s.wg.Done()
	defer active.cancel()
	var summary scanner.Summary
	var err error
	if root := j.Library.S3; root != nil {
		summary, err = objectstore.Run(ctx, s.config.S3[root.Connection], j.Library, j.Scope, &active.progress, j.Stage)
	} else {
		summary, err = scanner.Run(ctx, j.Library, j.Scope, j.Lookup, &active.progress, j.Stage)
	}
	if err == nil {
		var keep int
		keep, err = s.keep(ctx)
		if err == nil {
			err = j.PublishServer(ctx, summary, keep, confirmed)
		}
	} else {
		err = errors.Join(err, j.Flush())
	}
	store.Close()
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case err == nil:
		active.Status = "complete"
		if summary.Errors > 0 {
			active.Status = "partial"
		}
		if summary.Files == 0 {
			active.Warning = "Library appears empty"
		}
	case active.Status == "cancelling":
		active.Status = "cancelled"
	case active.Status == "pausing" || ctx.Err() != nil:
		active.Status = "paused"
	case errors.Is(err, objectstore.ErrCredentials):
		active.Status = "failed"
		active.Warning = "S3 credentials unavailable"
	case errors.Is(err, objectstore.ErrListing):
		active.Status = "failed"
		active.Warning = "Incomplete S3 listing for " + j.Library.S3.Bucket + "/" + j.Library.S3.Prefix
	case errors.Is(err, catalog.ErrEmpty):
		active.Status = "confirmation_required"
		active.Warning = "Library appears empty. Confirm replacement or cancel."
	default:
		active.Status = "failed"
		active.Warning = "Scan failed. Check source and catalog availability before resuming."
	}
}

func (s *Service) interrupt(w http.ResponseWriter, r *http.Request) {
	var in struct{}
	if !decode(w, r, &in) {
		return
	}
	s.controls.Lock()
	defer s.controls.Unlock()
	id := r.PathValue("id")
	cancel := r.PathValue("action") == "cancel"
	if !cancel && r.PathValue("action") != "pause" {
		fail(w, 404, "unknown scan action")
		return
	}
	h, err := s.store.ServerCheckpoint(r.Context(), id)
	if err != nil {
		readError(w, err)
		return
	}
	if err = s.store.InterruptServer(r.Context(), id, cancel); err != nil {
		fail(w, 409, "scan already finished")
		return
	}
	s.mu.Lock()
	j := s.jobs[id]
	if j == nil {
		j = &run{event: event{ID: id, Library: h.Library.ID, Status: "paused"}}
		s.jobs[id] = j
	}
	if j.Status == "running" || j.Status == "pausing" {
		j.Status = "pausing"
		if cancel {
			j.Status = "cancelling"
		}
		j.cancel()
	} else if cancel {
		j.Status = "cancelled"
	}
	s.mu.Unlock()
	reply(w, 200, map[string]bool{"ok": true})
}

func (s *Service) events(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	e, ok := s.state(id)
	if !ok {
		h, err := s.store.ServerCheckpoint(r.Context(), id)
		if err != nil {
			readError(w, err)
			return
		}
		e = event{ID: id, Library: h.Library.ID, Status: "paused"}
	}
	if r.Pattern == "GET /api/v1/scans/{id}" {
		reply(w, 200, e)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	controller := http.NewResponseController(w)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		controller.SetWriteDeadline(time.Now().Add(10 * time.Second))
		data, _ := json.Marshal(e)
		if _, err := fmt.Fprintf(w, "event: progress\ndata: %s\n\n", data); err != nil || controller.Flush() != nil {
			return
		}
		if e.Status != "running" && e.Status != "pausing" && e.Status != "cancelling" {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-s.ctx.Done():
			return
		case <-tick.C:
			e, ok = s.state(id)
			if !ok {
				return
			}
		}
	}
}

func (s *Service) scanErrors(w http.ResponseWriter, r *http.Request) {
	p, err := parsePage(r, "")
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	items, err := s.store.ScanErrors(r.Context(), r.PathValue("id"), p.limit+1, p.offset)
	if err != nil {
		readError(w, err)
		return
	}
	sendPage(w, p, items, nil)
}
