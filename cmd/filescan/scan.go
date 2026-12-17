package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/se0wtf/filescan/internal/catalog"
	"github.com/se0wtf/filescan/internal/config"
	"github.com/se0wtf/filescan/internal/library"
	"github.com/se0wtf/filescan/internal/scanner"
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

func runScan(args []string) error {
	if len(args) == 0 || args[0] == "" {
		return errors.New("expected a scan path")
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
	var clear bool
	c, err := config.LoadFlags(args[1:], func(flags *flag.FlagSet) {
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
	for _, p := range c.Roots {
		r, err := library.Inspect(p)
		if err != nil {
			return err
		}
		roots = append(roots, r)
	}
	if !safeStream(os.Stderr, roots, nil) {
		return errUnsafeStderr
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
		return err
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
	l, err := store.Register(ctx, request)
	if err != nil {
		return err
	}
	scope, err = scope.Resolve(l.Kind)
	if err != nil {
		return err
	}
	output := json.NewEncoder(os.Stdout)
	if err = output.Encode(struct {
		Type    string          `json:"type"`
		Library library.Library `json:"library"`
		scanner.Scope
	}{"scope", l, scope}); err != nil {
		return err
	}
	summary, err := scanner.Scan(ctx, l, scope, func(record scanner.Record) error { return output.Encode(record) })
	if err != nil {
		return err
	}
	if err = output.Encode(struct {
		Type string `json:"type"`
		scanner.Summary
	}{"summary", summary}); err != nil {
		return err
	}
	if summary.Errors != 0 {
		return errPartial
	}
	if summary.Files == 0 {
		fmt.Fprintln(os.Stderr, "No eligible files found. Check the mount and scan filters.")
	}
	return nil
}
