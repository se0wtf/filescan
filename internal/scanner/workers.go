package scanner

import (
	"context"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/se0wtf/filescan/internal/library"
	"golang.org/x/sys/unix"
)

// Progress is safe to sample while the walker and hash workers are running.
type Progress struct {
	Errors    atomic.Int64
	Files     atomic.Int64
	BytesRead atomic.Uint64
}

type limiter struct {
	mu   sync.Mutex
	next time.Time
	rate int64
}

type countedReader struct {
	ctx       context.Context
	src       io.Reader
	remaining uint64
	limit     *limiter
	progress  *Progress
}

func (r *countedReader) Read(buf []byte) (int, error) {
	// Reserve a shared time slot before each chunk. Limit chunk size so
	// progress and cancellation remain responsive even at low rates.
	if rate := r.limit.rate; rate > 0 && r.remaining > 0 {
		size := min(len(buf), int(r.remaining), max(1, int(rate/10)))
		buf = buf[:size]
		duration := time.Second * time.Duration(size) / time.Duration(rate)
		r.limit.mu.Lock()
		now := time.Now()
		if now.After(r.limit.next) {
			r.limit.next = now
		}
		r.limit.next = r.limit.next.Add(duration)
		until := r.limit.next
		r.limit.mu.Unlock()
		timer := time.NewTimer(time.Until(until))
		select {
		case <-r.ctx.Done():
			timer.Stop()
			return 0, r.ctx.Err()
		case <-timer.C:
		}
	}
	n, err := r.src.Read(buf)
	r.remaining -= min(uint64(n), r.remaining)
	r.progress.BytesRead.Add(uint64(n))
	return n, err
}

func (w *walker) hash(pinned int, parent int, name string, st library.FileInfo, rel string, f File) error {
	var buf []byte
	select {
	case <-w.ctx.Done():
		return w.ctx.Err()
	case buf = <-w.buffers:
	}
	src, err := platformReopenRead(pinned, parent, name)
	if err != nil {
		w.buffers <- buf
		return w.failed(rel, "file", err)
	}
	// Traversal may have left this directory by the time verification ends.
	fd, err := platformDupFD(parent)
	if err != nil {
		w.buffers <- buf
		src.Close()
		return w.failed(rel, "file", err)
	}
	w.workers.Go(func() {
		defer func() { w.buffers <- buf }()
		defer unix.Close(fd)
		reader := countedReader{w.ctx, src, f.Size, &w.limit, w.progress}
		_, err := verifyFile(w.ctx, &reader, buf, fd, name, st, &f)
		if closeErr := src.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			err = w.failed(rel, "file", err)
		} else {
			err = w.send(Record{Type: "entry", Path: rel, File: &f})
		}
		if err != nil {
			w.cancel(err)
		}
	})
	return nil
}
