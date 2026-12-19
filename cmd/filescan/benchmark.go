package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/se0wtf/filescan/internal/catalog"
	"github.com/se0wtf/filescan/internal/config"
	"github.com/se0wtf/filescan/internal/library"
	"github.com/se0wtf/filescan/internal/scanner"
)

func recommend(trials []scanner.Trial) int {
	totals := map[int]time.Duration{}
	for _, t := range trials {
		totals[t.Workers] += t.Duration
	}
	best := time.Duration(1<<63 - 1)
	for _, d := range totals {
		best = min(best, d)
	}
	for _, n := range []int{1, 2, 4, 8} {
		if d, ok := totals[n]; ok && float64(d)*0.95 <= float64(best) {
			return n
		}
	}
	return 0
}

func benchmark(args []string) error {
	if len(args) == 0 {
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
	c, err := config.Load(args[1:])
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	all, err := catalog.LocalLibraries(ctx, c.Database, append(c.Roots, root.Path))
	if err != nil {
		return err
	}
	l := library.Library{Root: root, Kind: "local"}
	scope := scanner.Scope{Exclude: c.Exclude}
	overlap := false
	for _, old := range all {
		roots = append(roots, old.Root)
		if old.Root.FS == root.FS && old.Root.Relative == root.Relative && old.Root.Inode == root.Inode {
			l.Exclusions = old.Exclusions
			scope.IncludeHidden = old.Latest.IncludeHidden
		} else if old.Root.Contains(root) || root.Contains(old.Root) {
			overlap = true
		}
	}
	if err = checkStreams(c.Roots, roots, nil); err != nil {
		return err
	}
	if overlap {
		return errors.New("benchmark the registered library root to respect its exclusions")
	}
	fmt.Println("Sampling file contents read-only. Filesystem caches can affect results. Scan overhead is excluded.")
	log := logger(c, "benchmark")
	log.Debug().Msg("sampling started")
	result, err := scanner.Benchmark(ctx, l, scope)
	if err != nil {
		return fmt.Errorf("benchmark inconclusive: %w", err)
	}
	fmt.Printf("%d files, %s per trial (BLAKE3 + MD5)\n", result.Files, units(result.Bytes, false))
	for _, t := range result.Trials {
		fmt.Printf("%d workers  %s  %s/s\n", t.Workers, t.Duration.Round(time.Microsecond), units(uint64(float64(result.Bytes)/t.Duration.Seconds()), true))
	}
	fmt.Printf("Suggested for this sample: filescan scan %s --workers %d\n", shellQuote(args[0]), recommend(result.Trials))
	return nil
}
