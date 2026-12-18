// Package scanner streams observations without opening any source for writing.
package scanner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/se0wtf/filescan/internal/library"
	"golang.org/x/sys/unix"
)

type Scope struct {
	Workers       int      `json:"workers"`
	Rate          int64    `json:"bytes_per_second"`
	Mode          string   `json:"mode"`
	IncludeHidden bool     `json:"include_hidden"`
	Exclude       []string `json:"global_exclude,omitempty"`
}

func (s Scope) Resolve(kind string) (Scope, error) {
	if s.Workers < 0 || s.Workers > 64 || s.Rate < 0 {
		return s, errors.New("workers must be between 1 and 64 and rate cannot be negative")
	}
	if s.Workers == 0 {
		s.Workers = 1
	}
	switch kind {
	case "local", "external", "network":
	default:
		return s, errors.New("expected local, external or network storage")
	}
	if s.Mode == "" {
		s.Mode = "incremental"
		if kind == "network" {
			s.Mode = "quick"
		}
	}
	switch s.Mode {
	case "incremental", "full", "quick":
	default:
		return s, errors.New("expected quick, incremental or full mode")
	}
	return s, library.ValidatePatterns(s.Exclude)
}

// ResolveServer keeps S3 out of CLI scanning and portable uploads.
func (s Scope) ResolveServer(kind string) (Scope, error) {
	if kind != "s3" {
		return s.Resolve(kind)
	}
	if s.Mode != "" && s.Mode != "metadata" || s.Rate != 0 || s.Workers < 0 || s.Workers > 64 {
		return s, errors.New("S3 only supports metadata scans")
	}
	s.Mode = "metadata"
	s.Workers = max(1, s.Workers)
	return s, library.ValidatePatterns(s.Exclude)
}

type Object struct {
	RcloneTime   bool      `json:"rclone_mtime,omitempty"`
	Key          string    `json:"key"`
	ETag         string    `json:"etag,omitempty"`
	StorageClass string    `json:"storage_class,omitempty"`
	LastModified time.Time `json:"last_modified"`
	Checksum     string    `json:"checksum_source"`
}

type File struct {
	Object    *Object    `json:"object,omitempty"`
	Name      string     `json:"name"`
	Extension string     `json:"extension"`
	Size      uint64     `json:"size"`
	Inode     uint64     `json:"inode,string"`
	Modified  time.Time  `json:"mtime"`
	Changed   time.Time  `json:"ctime"`
	Born      *time.Time `json:"btime,omitempty"`
	Verification
}

type Verification struct {
	Evidence
	Reused     bool `json:"reused,omitempty"`
	Checkpoint bool `json:"checkpoint,omitempty"`
}
type Evidence struct {
	BLAKE3   string     `json:"blake3,omitempty"`
	MD5      string     `json:"md5,omitempty"`
	Verified *time.Time `json:"verified_at,omitempty"`
}

type Record struct {
	Type      string `json:"type"`
	Path      string `json:"path"`
	RawPath   []byte `json:"path_bytes,omitempty"`
	File      *File  `json:"file,omitempty"`
	Scope     string `json:"scope,omitempty"`
	Error     string `json:"error,omitempty"`
	Retryable bool   `json:"retryable,omitempty"`
	Reason    string `json:"reason,omitempty"`
}
type Summary struct {
	Checksums int64  `json:"checksum_only,omitempty"`
	Files     int64  `json:"files"`
	Errors    int64  `json:"errors"`
	Excluded  int64  `json:"excluded"`
	Bytes     uint64 `json:"bytes"`
	BytesRead uint64 `json:"bytes_read"`
}

type Lookup func(path string, file File) (Verification, error)

type walker struct {
	lookup   Lookup
	ctx      context.Context
	scope    Scope
	patterns []string
	root     library.Root
	emit     func(Record) error
	totals   Summary
	buffers  chan []byte
	workers  sync.WaitGroup
	progress *Progress
	limit    limiter
	cancel   context.CancelCauseFunc
	mu       sync.Mutex
}

func Scan(ctx context.Context, l library.Library, scope Scope, emit func(Record) error) (Summary, error) {
	return Run(ctx, l, scope, nil, &Progress{}, emit)
}

func Run(ctx context.Context, l library.Library, scope Scope, lookup Lookup, progress *Progress, emit func(Record) error) (Summary, error) {
	scope, err := scope.Resolve(l.Kind)
	if err != nil {
		return Summary{}, err
	}
	if err = library.ValidatePatterns(l.Exclusions); err != nil {
		return Summary{}, err
	}
	if err = l.Root.Check(); err != nil {
		return Summary{}, err
	}
	fd, err := unix.Open(l.Root.Path, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return Summary{}, err
	}
	dir := os.NewFile(uintptr(fd), l.Root.Path)
	defer dir.Close()
	st, err := library.StatFD(fd)
	if err != nil {
		return Summary{}, err
	}
	if st.Ino != l.Root.Inode || st.Mnt_id != l.Root.MountID {
		return Summary{}, errors.New("root changed during open")
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	w := walker{lookup: lookup, ctx: ctx, scope: scope, root: l.Root, patterns: append(append([]string{}, scope.Exclude...), l.Exclusions...), emit: emit, progress: progress, cancel: cancel}
	w.limit.rate = scope.Rate
	if scope.Mode != "quick" {
		w.buffers = make(chan []byte, scope.Workers)
		for range scope.Workers {
			w.buffers <- make([]byte, 256<<10)
		}
	}
	if err = w.walk(dir, ""); err != nil {
		cancel(err)
	}
	w.workers.Wait()
	w.totals.BytesRead = progress.BytesRead.Load()
	if err = context.Cause(ctx); err != nil {
		return w.totals, err
	}
	return w.totals, l.Root.Check()
}

func (w *walker) send(r Record) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.ctx.Err(); err != nil {
		return err
	}
	switch r.Type {
	case "entry":
		w.totals.Files++
		w.totals.Bytes += r.File.Size
		w.progress.Files.Add(1)
	case "error":
		w.totals.Errors++
		w.progress.Errors.Add(1)
	case "excluded":
		w.totals.Excluded++
	}
	if !utf8.ValidString(r.Path) {
		r.RawPath = []byte(r.Path)
	}
	return w.emit(r)
}
func (w *walker) failed(rel, scope string, err error) error {
	if w.ctx.Err() != nil {
		return w.ctx.Err()
	}
	return w.send(Record{Type: "error", Path: rel, Scope: scope, Error: err.Error(), Retryable: true})
}
func (w *walker) excluded(rel, reason string) error {
	return w.send(Record{Type: "excluded", Path: rel, Reason: reason})
}

// Excluded checks the entire path, including any pruned ancestors. It
// also applies to previously observed paths missing from this traversal.
func (s Scope) Excluded(rel string, local []string) bool {
	for rel != "." && rel != "" && rel != "/" {
		name := path.Base(rel)
		if filter(rel, name, s.IncludeHidden, s.Exclude) != "" || filter(rel, name, true, local) != "" {
			return true
		}
		rel = path.Dir(rel)
	}
	return false
}

func filter(rel, name string, includeHidden bool, patterns []string) string {
	if !includeHidden && strings.HasPrefix(name, ".") {
		return "hidden"
	}
	for _, pattern := range patterns {
		target := name
		if strings.Contains(pattern, "/") {
			target = rel
		}
		if match, _ := path.Match(pattern, target); match {
			return pattern
		}
	}
	return ""
}

func (w *walker) walk(dir *os.File, prefix string) error {
	for {
		if err := w.ctx.Err(); err != nil {
			return err
		}
		names, err := dir.Readdirnames(128)
		for _, name := range names {
			if e := w.ctx.Err(); e != nil {
				return e
			}
			rel := path.Join(prefix, name)
			if reason := filter(rel, name, w.scope.IncludeHidden, w.patterns); reason != "" {
				if e := w.excluded(rel, reason); e != nil {
					return e
				}
				continue
			}
			if e := w.visit(int(dir.Fd()), name, rel); e != nil {
				return e
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			if prefix == "" {
				return err
			}
			return w.failed(prefix, "subtree", err)
		}
	}
}

func timestamp(t unix.StatxTimestamp) time.Time { return time.Unix(t.Sec, int64(t.Nsec)).UTC() }

func (w *walker) visit(parent int, name, rel string) error {
	// Pin the entry without opening a device, following a link or blocking on a FIFO.
	fd, err := unix.Openat(parent, name, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return w.failed(rel, "subtree", err)
	}
	defer unix.Close(fd)
	st, err := library.StatFD(fd)
	if err != nil {
		return w.failed(rel, "subtree", err)
	}
	if st.Mnt_id != w.root.MountID {
		return w.excluded(rel, "nested mount")
	}
	switch st.Mode & unix.S_IFMT {
	case unix.S_IFDIR:
		child, err := unix.Openat(fd, ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
		if err != nil {
			return w.failed(rel, "subtree", err)
		}
		dir := os.NewFile(uintptr(child), rel)
		defer dir.Close()
		return w.walk(dir, rel)
	case unix.S_IFREG:
	default:
		return nil
	}
	f := File{Name: name, Extension: path.Ext(name), Size: st.Size, Inode: st.Ino, Modified: timestamp(st.Mtime), Changed: timestamp(st.Ctime)}
	if st.Mask&unix.STATX_BTIME != 0 {
		birth := timestamp(st.Btime)
		f.Born = &birth
	}
	if w.scope.Mode != "quick" && w.lookup != nil {
		f.Verification, err = w.lookup(rel, f)
		if err != nil {
			return err
		}
	}
	if w.scope.Mode != "quick" && f.Verified == nil {
		// Reopen the pinned inode. A replacement at the original name cannot
		// redirect the read to a symlink, FIFO or different regular file.
		src, err := os.Open(fmt.Sprintf("/proc/self/fd/%d", fd))
		if err != nil {
			return w.failed(rel, "file", err)
		}
		return w.hash(src, parent, st, rel, f)
	}
	return w.send(Record{Type: "entry", Path: rel, File: &f})
}
