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
	"strings"
	"syscall"
	"time"

	"github.com/se0wtf/filescan/internal/catalog"
	"github.com/se0wtf/filescan/internal/config"
	"github.com/se0wtf/filescan/internal/library"
	"github.com/se0wtf/filescan/internal/scanner"
	"github.com/se0wtf/filescan/internal/transfer"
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
	name, err := library.PathForFD(int(stream.Fd()))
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
	// includeHiddenSet tracks whether --include-hidden was explicitly passed,
	// so a linked library's persisted preference can serve as the default.
	var includeHiddenSet bool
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
	// Detect whether --include-hidden was explicitly provided on the command
	// line by re-parsing just that flag from the raw arguments.
	for _, arg := range args[1:] {
		if arg == "--include-hidden" || arg == "-include-hidden" ||
			strings.HasPrefix(arg, "--include-hidden=") || strings.HasPrefix(arg, "-include-hidden=") {
			includeHiddenSet = true
			break
		}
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

	// A5: interactive duplicate prevention. For a new interactive
	// registration with a configured connection, do one bounded remote
	// lookup before creating state. Existing registrations, explicit
	// offline use, benchmarks, quiet, JSON and redirected runs skip this.
	interactive := !c.JSON && !c.Quiet && term.IsTerminal(int(os.Stdout.Fd())) && term.IsTerminal(int(os.Stderr.Fd()))
	if interactive && !c.Offline && request.ID == "" {
		if conn, connErr := transfer.Load(c.Connection); connErr == nil {
			name := request.Name
			if name == "" {
				name = filepath.Base(root.Path)
			}
			if matches, lookupErr := findDuplicateCandidates(ctx, conn, name); lookupErr == nil && len(matches) > 0 {
				fmt.Fprintf(os.Stderr, "Similar remote libraries found for name %q:\n", name)
				for _, m := range matches {
					date := "never"
					if m.LastScanDate != nil {
						date = m.LastScanDate.Format("2006-01-02T15:04:05Z07:00")
					}
					fmt.Fprintf(os.Stderr, "  %s  %s  %s  %q\n", m.ID, m.Kind, date, m.Name)
				}
				fmt.Fprintln(os.Stderr, "A name match does not establish identity.")
				fmt.Fprint(os.Stderr, "Enter a library ID to link instead, 'create' to register separately, or 'cancel' to abort: ")
				var answer string
				if _, scanErr := fmt.Scanln(&answer); scanErr != nil {
					return errors.New("scan cancelled; no registration created")
				}
				switch answer {
				case "create":
					// Proceed with local registration below.
				case "cancel":
					return errors.New("scan cancelled; no registration created")
				default:
					// Treat the answer as a library ID and link instead.
					var target *linkTarget
					for _, m := range matches {
						if m.ID == answer {
							t := linkTarget{ID: m.ID, Name: m.Name, Kind: m.Kind}
							target = &t
							break
						}
					}
					if target == nil {
						return fmt.Errorf("library %s not among the listed candidates", answer)
					}
					if err := performLink(ctx, conn, store, root, *target, false, true, c.Exclude); err != nil {
						return err
					}
					// After linking, resolve the now-registered library. The link
					// established the association, so a requested name or kind
					// must not conflict with the linked registration.
					request.ID = target.ID
					request.Name = ""
					request.Kind = ""
				}
			}
			// A failed lookup permits local work: fall through to Register.
		}
	}

	l, err := store.Register(ctx, request)
	if err != nil {
		return err
	}
	// Apply the persisted hidden-file preference when --include-hidden was
	// not explicitly passed. This is the initial scope inherited from linking.
	if !includeHiddenSet {
		if stored, prefErr := store.LibraryIncludeHidden(ctx, l.ID); prefErr == nil {
			scope.IncludeHidden = stored
		}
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
	waiting := make(chan struct{})
	job.WaitForWrites(func() {
		select {
		case waiting <- struct{}{}:
		case <-ctx.Done():
		}
	})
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
			case <-waiting:
				if interactive && !c.Quiet && term.IsTerminal(int(os.Stderr.Fd())) {
					fmt.Fprintln(os.Stderr, "\nWaiting for another catalog writer…")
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
	// Another worker can reach the serialized callback before scanner cancellation.
	// Never submit a failed batch again, including during error cleanup.
	var stageErr error
	summary, err := scanner.Run(ctx, job.Library, job.Scope, job.Lookup, &progress, func(record scanner.Record) error {
		if stageErr == nil {
			stageErr = job.StageContext(ctx, record)
		}
		if stageErr != nil {
			return stageErr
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
		if stageErr != nil || ctx.Err() != nil {
			return err
		}
		return errors.Join(err, job.FlushContext(ctx))
	}
	select {
	case finishedScan <- struct{}{}:
	case <-ctx.Done():
		return context.Cause(ctx)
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
