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
	"time"
	"unicode/utf8"

	"github.com/se0wtf/filescan/internal/library"
	"golang.org/x/sys/unix"
)

type Scope struct {
	Mode          string   `json:"mode"`
	IncludeHidden bool     `json:"include_hidden"`
	Exclude       []string `json:"global_exclude,omitempty"`
}

func (s Scope) Resolve(kind string) (Scope, error) {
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

type File struct {
	Name      string     `json:"name"`
	Extension string     `json:"extension"`
	Size      uint64     `json:"size"`
	Inode     uint64     `json:"inode,string"`
	Modified  time.Time  `json:"mtime"`
	Changed   time.Time  `json:"ctime"`
	Born      *time.Time `json:"btime,omitempty"`
	BLAKE3    string     `json:"blake3,omitempty"`
	MD5       string     `json:"md5,omitempty"`
	Verified  *time.Time `json:"verified_at,omitempty"`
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
	Files     int64  `json:"files"`
	Errors    int64  `json:"errors"`
	Excluded  int64  `json:"excluded"`
	Bytes     uint64 `json:"bytes"`
	BytesRead uint64 `json:"bytes_read"`
}

type walker struct {
	ctx      context.Context
	scope    Scope
	patterns []string
	root     library.Root
	emit     func(Record) error
	totals   Summary
	buffer   []byte
}

func Scan(ctx context.Context, l library.Library, scope Scope, emit func(Record) error) (Summary, error) {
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
	w := walker{ctx: ctx, scope: scope, root: l.Root, patterns: append(append([]string{}, scope.Exclude...), l.Exclusions...), emit: emit}
	if scope.Mode != "quick" {
		w.buffer = make([]byte, 256<<10)
	}
	if err = w.walk(dir, ""); err != nil {
		return w.totals, err
	}
	if err = ctx.Err(); err != nil {
		return w.totals, err
	}
	return w.totals, l.Root.Check()
}

func (w *walker) send(r Record) error {
	if !utf8.ValidString(r.Path) {
		r.RawPath = []byte(r.Path)
	}
	return w.emit(r)
}
func (w *walker) failed(rel, scope string, err error) error {
	if w.ctx.Err() != nil {
		return w.ctx.Err()
	}
	w.totals.Errors++
	return w.send(Record{Type: "error", Path: rel, Scope: scope, Error: err.Error(), Retryable: true})
}
func (w *walker) excluded(rel, reason string) error {
	w.totals.Excluded++
	return w.send(Record{Type: "excluded", Path: rel, Reason: reason})
}
func (w *walker) filter(rel, name string) string {
	if !w.scope.IncludeHidden && strings.HasPrefix(name, ".") {
		return "hidden"
	}
	for _, pattern := range w.patterns {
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
			if reason := w.filter(rel, name); reason != "" {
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
	if w.scope.Mode != "quick" {
		// Reopen the pinned inode. A replacement at the original name cannot
		// redirect the read to a symlink, FIFO or different regular file.
		src, err := os.Open(fmt.Sprintf("/proc/self/fd/%d", fd))
		if err != nil {
			return w.failed(rel, "file", err)
		}
		n, err := verifyFile(w.ctx, src, w.buffer, parent, st, &f)
		w.totals.BytesRead += n
		err = errors.Join(err, src.Close())
		if err != nil {
			return w.failed(rel, "file", err)
		}
	}
	w.totals.Files++
	w.totals.Bytes += st.Size
	return w.send(Record{Type: "entry", Path: rel, File: &f})
}
