package scanner

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"sync"
	"time"

	"github.com/se0wtf/filescan/internal/library"
	"golang.org/x/sys/unix"
)

type Trial struct {
	Workers  int
	Duration time.Duration
}
type Sample struct {
	Files  int
	Bytes  uint64
	Trials []Trial
}
type sampleFile struct {
	path   string
	file   File
	length uint64
}

// Benchmark uses exactly the same prefixes in both orders. No proof from
// these partial reads is ever staged or exposed to the caller.
func Benchmark(ctx context.Context, l library.Library, scope Scope) (Sample, error) {
	var result Sample
	files, err := sampleFiles(ctx, l, scope)
	if err != nil {
		return result, err
	}
	for _, f := range files {
		result.Bytes += f.length
	}
	result.Files = len(files)
	if len(files) < 2 {
		return result, errors.New("need at least two readable nonempty files to compare workers")
	}
	root, err := platformOpenRoot(l.Root.Path)
	if err != nil {
		return result, err
	}
	defer unix.Close(root)
	st, err := library.StatFD(root)
	if err != nil || st.Inode != l.Root.Inode || st.MountID != l.Root.MountID {
		return result, errChanged
	}
	for _, workers := range []int{1, 2, 4, 8, 8, 4, 2, 1} {
		if workers > len(files) {
			continue
		}
		start := time.Now()
		if err := trial(ctx, root, files, workers); err != nil {
			return result, err
		}
		result.Trials = append(result.Trials, Trial{workers, time.Since(start)})
		if err := l.Root.Check(); err != nil {
			return result, err
		}
	}
	return result, nil
}

func sampleFiles(ctx context.Context, l library.Library, scope Scope) ([]sampleFile, error) {
	var size uint64
	var files []sampleFile
	enough := errors.New("sample collected")
	scope.Mode = "quick"
	_, err := Scan(ctx, l, scope, func(r Record) error {
		if r.Type == "error" {
			return errors.New("sample enumeration failed")
		}
		if r.File == nil || r.File.Size == 0 {
			return nil
		}
		n := min(r.File.Size, 64_000_000, 512_000_000-size)
		files = append(files, sampleFile{r.Path, *r.File, n})
		size += n
		if len(files) == 256 || size == 512_000_000 {
			return enough
		}
		return nil
	})
	if err != nil && !errors.Is(err, enough) {
		return nil, err
	}
	return files, nil
}

func trial(parent context.Context, root int, files []sampleFile, n int) error {
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)
	queue := make(chan sampleFile, len(files))
	for _, f := range files {
		queue <- f
	}
	close(queue)
	var group sync.WaitGroup
	for range n {
		group.Go(func() {
			buf := make([]byte, 256<<10)
			for f := range queue {
				if ctx.Err() != nil {
					return
				}
				if err := f.read(ctx, root, buf); err != nil {
					cancel(err)
					return
				}
			}
		})
	}
	group.Wait()
	return context.Cause(ctx)
}

func (s sampleFile) read(ctx context.Context, root int, buf []byte) error {
	// Resolve the parent under the pinned root even if a directory was swapped.
	dir, err := platformResolveBeneath(root, filepath.Dir(s.path))
	if err != nil {
		return err
	}
	defer unix.Close(dir)
	fd, err := platformPinEntry(dir, s.file.Name)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	st, err := library.StatFD(fd)
	if err != nil || st.Mode&unix.S_IFMT != unix.S_IFREG || st.Inode != s.file.Inode || st.Size != s.file.Size || !st.Ctime.Equal(s.file.Changed) || !st.Mtime.Equal(s.file.Modified) {
		return errChanged
	}
	parent, err := library.StatFD(root)
	if err != nil || parent.MountID != st.MountID {
		return errChanged
	}
	src, err := platformReopenRead(fd, dir, s.file.Name)
	if err != nil {
		return err
	}
	defer src.Close()
	s.file.Size = s.length
	_, err = verifyFile(ctx, io.LimitReader(src, int64(s.length)), buf, dir, s.file.Name, st, &s.file)
	return err
}
