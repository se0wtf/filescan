package comparison

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/se0wtf/filescan/internal/catalog"
	"github.com/se0wtf/filescan/internal/config"
)

var phases = [...]string{"reading", "indexing", "matching", "assigning", "summarizing"}

type job struct {
	phase     atomic.Uint32
	initial   status
	resolved  [2][]catalog.Snapshot
	db        *sql.DB
	file      string
	progress  atomic.Int64
	done      chan struct{}
	summaries [2]Summary
	failed    bool
	timer     *time.Timer
}
type Service struct {
	store  *catalog.Store
	config config.Config
	mu     sync.Mutex
	jobs   map[string]*job
	active int
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func (s *Service) start(st status, sel *catalog.Selection) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx.Err() != nil || s.active >= 2 || len(s.jobs) >= 16 {
		return false
	}
	j := &job{initial: st, done: make(chan struct{})}
	s.jobs[st.ID] = j
	s.active++
	s.wg.Go(func() {
		err := j.compute(s.ctx, s.store, s.config, sel)
		s.mu.Lock()
		defer s.mu.Unlock()
		j.failed = err != nil
		s.active--
		j.timer = time.AfterFunc(30*time.Minute, func() { s.remove(st.ID) })
		close(j.done)
	})
	return true
}

func (j *job) load(ctx context.Context, store *catalog.Store, c config.Config, sel *catalog.Selection) error {
	defer sel.Close()
	j.file = filepath.Join(filepath.Dir(c.Database), ".comparison-"+j.initial.ID)
	if err := store.ProtectOutput(j.file, c.Roots); err != nil {
		j.file = ""
		return err
	}
	f, err := os.OpenFile(j.file, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		j.file = ""
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	u := url.URL{Scheme: "file", Path: j.file}
	j.db, err = sql.Open("sqlite", u.String())
	if err != nil {
		return err
	}
	j.db.SetMaxOpenConns(1)
	// Pending responses share the initial slices. Publish scoped totals only
	// through the completed job after closing done.
	for i := range sel.Sides {
		sel.Sides[i] = slices.Clone(sel.Sides[i])
	}
	j.resolved = sel.Sides
	return extract(ctx, j.db, sel, &j.progress)
}

func (j *job) compute(ctx context.Context, store *catalog.Store, c config.Config, sel *catalog.Selection) error {
	err := j.load(ctx, store, c, sel)
	if err != nil {
		return err
	}
	j.phase.Store(1)
	if _, err = j.db.ExecContext(ctx, indexes); err != nil {
		return err
	}
	j.phase.Store(2)
	if _, err = j.db.ExecContext(ctx, analyze+units); err != nil {
		return err
	}
	j.phase.Store(3)
	if err = pair(ctx, j.db); err != nil {
		return err
	}
	if _, err = j.db.ExecContext(ctx, allocation); err != nil {
		return err
	}
	j.phase.Store(4)
	for side := range 2 {
		if j.summaries[side], err = summarize(ctx, j.db, side); err != nil {
			return err
		}
	}
	return nil
}
func (s *Service) remove(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[id]; j != nil && j.timer != nil {
		j.timer.Stop()
		delete(s.jobs, id)
		if j.db != nil {
			j.db.Close()
		}
		if j.file != "" {
			os.Remove(j.file)
		}
		return true
	}
	return false
}
func (s *Service) Close() {
	s.mu.Lock()
	s.cancel()
	s.mu.Unlock()
	s.wg.Wait()
	s.mu.Lock()
	ids := make([]string, 0, len(s.jobs))
	for id := range s.jobs {
		ids = append(ids, id)
	}
	s.mu.Unlock()
	for _, id := range ids {
		s.remove(id)
	}
}
