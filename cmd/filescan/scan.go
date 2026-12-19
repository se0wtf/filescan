package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/se0wtf/filescan/internal/catalog"
	"github.com/se0wtf/filescan/internal/config"
	"github.com/se0wtf/filescan/internal/library"
	"github.com/se0wtf/filescan/internal/scanner"
	"golang.org/x/term"
)

var (
	errPartial      = errors.New("scan completed with retryable entry errors")
	errUnsafeStderr = errors.New("unsafe error destination")
)

// The shell may have opened a redirection before starting FileScan. Refuse
// to append even a diagnostic to a regular file inside the source.
func safeStream(stream *os.File, roots []library.Root, store *catalog.Store) bool {
	st, err := stream.Stat()
	if err != nil {
		return false
	}
	if !st.Mode().IsRegular() {
		return true
	}
	if st.Sys().(*syscall.Stat_t).Nlink != 1 {
		return false
	}
	name, err := os.Readlink(fmt.Sprintf("/proc/self/fd/%d", stream.Fd()))
	if err != nil {
		return false
	}
	for _, root := range roots {
		if inside, err := root.CoversOutput(name); err != nil || inside {
			return false
		}
	}
	return store == nil || store.CheckDestination(name) == nil
}

// Include configured sources even before their first registration.
func checkStreams(paths []string, roots []library.Root, store *catalog.Store) error {
	for _, p := range paths {
		r, err := library.Inspect(p)
		if err != nil {
			return err
		}
		roots = append(roots, r)
	}
	if !safeStream(os.Stderr, roots, store) {
		return errUnsafeStderr
	}
	if !safeStream(os.Stdout, roots, store) {
		return errors.New("unsafe output destination")
	}
	return nil
}

func runScan(args []string) error {
	if len(args) == 0 || args[0] == "" {
		return errUsage
	}
	root, err := library.Inspect(args[0])
	if err != nil {
		return err
	}
	roots := []library.Root{root}
	if !safeStream(os.Stderr, roots, nil) {
		return errUnsafeStderr
	}
	request := library.Library{Root: root}
	var scope scanner.Scope
	var clear, yes, noEstimate bool
	c, err := config.LoadFlags(args[1:], func(flags *flag.FlagSet) {
		flags.BoolVar(&noEstimate, "no-estimate", false, "skip estimates")
		flags.BoolVar(&yes, "yes", false, "confirm empty replacement")
		flags.IntVar(&scope.Workers, "workers", 1, "hash workers")
		flags.Int64Var(&scope.Rate, "rate", 0, "read limit in bytes per second")
		flags.StringVar(&request.ID, "library", "", "confirm existing library")
		flags.StringVar(&request.Name, "name", "", "library name")
		flags.StringVar(&request.Kind, "type", "", "storage type")
		flags.StringVar(&scope.Mode, "mode", "", "scan mode")
		flags.BoolVar(&scope.IncludeHidden, "include-hidden", false, "include hidden entries")
		flags.BoolVar(&clear, "clear-exclusions", false, "remove library exclusions")
		flags.Func("exclude", "replace library exclusions", func(pattern string) error {
			request.Exclusions = append(request.Exclusions, pattern)
			return nil
		})
	})
	if err != nil {
		return err
	}
	c.NoEstimate = noEstimate
	if err = checkStreams(c.Roots, roots, nil); err != nil {
		return err
	}
	if scope.Workers == 0 {
		return errors.New("--workers must be between 1 and 64. See filescan help scan")
	}
	if clear {
		if request.Exclusions != nil {
			return errors.New("choose --clear-exclusions or --exclude")
		}
		request.Exclusions = []string{}
	}
	if err = library.ValidatePatterns(request.Exclusions); err != nil {
		return err
	}
	scope.Exclude = c.Exclude
	kind := request.Kind
	if kind == "" {
		kind = "local"
	}
	if _, err = scope.Resolve(kind); err != nil {
		return fmt.Errorf("%w. See filescan help scan", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	store, err := catalog.Open(c.Database, append(c.Roots, root.Path))
	if err != nil {
		return err
	}
	defer store.Close()
	if !safeStream(os.Stderr, nil, store) {
		return errUnsafeStderr
	}
	if !safeStream(os.Stdout, roots, store) {
		return errors.New("unsafe scan output destination")
	}
	if err = store.ProtectOutput(filepath.Join(c.ScanDir, ".output"), append(c.Roots, root.Path)); err != nil {
		return err
	}
	l, err := store.Register(ctx, request)
	if err != nil {
		return err
	}
	scope, err = scope.Resolve(l.Kind)
	if err != nil {
		return err
	}
	job, err := store.Start(ctx, l, scope, c.ScanDir, c.Offline)
	if err != nil {
		return err
	}
	retention, err := store.Retention(ctx)
	if err != nil {
		return err
	}
	return execute(ctx, store, job, c.Retention(retention).Value, yes, c)
}

func execute(parent context.Context, store *catalog.Store, job *catalog.Job, keep int, yes bool, c config.Config) error {
	output := json.NewEncoder(os.Stdout)
	interactive := !c.JSON && term.IsTerminal(int(os.Stdout.Fd()))
	if !c.Quiet {
		if interactive {
			fmt.Printf("Scanning %q (%s) · %s · workers %d\n", job.Library.Name, job.ID, job.Mode, job.Workers)
		} else if err := output.Encode(job.Header); err != nil {
			return err
		}
	}
	var e estimate
	if interactive && term.IsTerminal(int(os.Stderr.Fd())) && !c.Quiet && !c.NoEstimate {
		var err error
		e, err = plan(parent, store, job)
		if err != nil {
			return err
		}
	}
	op := "scan"
	if job.Resumed() {
		op = "resume"
	}
	log := logger(c, op)
	log.Debug().Int("workers", job.Workers).Str("mode", job.Mode).Msg("scan started")
	started := time.Now()
	e.start = started
	e.recent = []observation{{at: started}}
	ctx, cancel := context.WithCancelCause(parent)
	var progress scanner.Progress
	done := make(chan struct{})
	finishedScan := make(chan struct{})
	defer func() { cancel(nil); <-done }()
	go func() {
		defer close(done)
		finalizing := finishedScan
		control := time.NewTicker(200 * time.Millisecond)
		report := time.NewTicker(time.Second)
		defer control.Stop()
		defer report.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-control.C:
				if err := job.Check(ctx); err != nil {
					cancel(err)
					return
				}
			case <-finalizing:
				report.Stop()
				if interactive && !c.Quiet {
					fmt.Fprintln(os.Stderr, "\nFinalizing inventory…")
				}
				finalizing = nil
			case <-report.C:
				if c.Quiet {
					continue
				}
				bytes := progress.BytesRead.Load()
				speed := uint64(float64(bytes) / time.Since(started).Seconds())
				if interactive {
					display(e.line(observation{time.Now(), uint64(progress.Files.Load()), bytes}, progress.Errors.Load(), terminalWidth()))
				} else {
					json.NewEncoder(os.Stderr).Encode(map[string]any{"type": "progress", "scan_id": job.ID, "files": progress.Files.Load(), "errors": progress.Errors.Load(), "bytes_read": bytes, "bytes_per_second": speed})
				}
			}
		}
	}()
	summary, err := scanner.Run(ctx, job.Library, job.Scope, job.Lookup, &progress, func(record scanner.Record) error {
		if err := job.Stage(record); err != nil {
			return err
		}
		if c.Quiet || interactive {
			return nil
		}
		return output.Encode(record)
	})
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			log.Error().Msg("scan interrupted before publication")
		}
		return errors.Join(err, job.Flush())
	}
	select {
	case finishedScan <- struct{}{}:
	case <-ctx.Done():
		return errors.Join(context.Cause(ctx), job.Flush())
	}
	if summary.Files == 0 {
		log.Warn().Msg("No eligible files found. Check the mount and scan filters.")
	}
	delivery, err := job.Finalize(ctx, summary, keep, yes)
	cancel(nil)
	<-done
	if err != nil {
		return err
	}
	if interactive {
		fmt.Printf("Completed %d files, %d errors, %s read. Queued inventory %q\n", summary.Files, summary.Errors, units(summary.BytesRead, false), delivery.Path)
	} else if err = output.Encode(struct {
		Type  string `json:"type"`
		ID    string `json:"scan_id"`
		Path  string `json:"inventory"`
		Retry string `json:"retry"`
		scanner.Summary
	}{"summary", job.ID, delivery.Path, transferEvent(delivery).Retry, summary}); err != nil {
		return err
	}
	log.Debug().Int64("errors", summary.Errors).Int64("files", summary.Files).Dur("elapsed", time.Since(started)).Msg("inventory ready")
	if !c.Offline && !job.Offline {
		if err = deliver(parent, store, c, nil); err != nil {
			return err
		}
	}
	if summary.Errors != 0 {
		return errPartial
	}
	return nil
}
