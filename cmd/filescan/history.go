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
	"strconv"
	"strings"
	"syscall"

	"github.com/se0wtf/filescan/internal/catalog"
	"github.com/se0wtf/filescan/internal/config"
	"github.com/se0wtf/filescan/internal/library"
)

func manage(action string, args []string) error {
	var id string
	if action != "status" && action != "libraries" {
		if len(args) == 0 {
			return errUsage
		}
		id, args = args[0], args[1:]
	}
	var yes, noEstimate bool
	var remoteList bool
	var override *int
	if action == "retain" {
		if len(args) == 0 {
			return fmt.Errorf("%w: expected a retention count, -1 or default", errUsage)
		}
		if args[0] != "default" {
			n, err := strconv.Atoi(args[0])
			if err != nil || n == 0 || n < -1 {
				return fmt.Errorf("%w: expected a positive count, -1 or default", errUsage)
			}
			override = &n
		}
		args = args[1:]
	}
	var workers int
	var rate int64
	c, err := config.LoadFlags(args, func(flags *flag.FlagSet) {
		if action == "resume" || action == "remove" {
			flags.BoolVar(&yes, "yes", false, "confirm operation")
		}
		if action == "resume" {
			flags.BoolVar(&noEstimate, "no-estimate", false, "skip estimates")
			flags.IntVar(&workers, "workers", -1, "hash workers")
			flags.Int64Var(&rate, "rate", -1, "bytes per second")
		}
		if action == "libraries" {
			flags.BoolVar(&remoteList, "remote", false, "list remote libraries")
		}
	})
	if err != nil {
		return err
	}
	if action == "resume" && (workers == 0 || workers < -1 || workers > 64 || rate < -1) {
		return fmt.Errorf("%w: use 1–64 workers and a nonnegative rate", errUsage)
	}
	c.NoEstimate = noEstimate
	if action == "libraries" && remoteList {
		return runRemoteLibraries(c)
	}
	if action == "libraries" {
		all, err := catalog.LocalLibraries(context.Background(), c.Database, c.Roots)
		if err != nil {
			return err
		}
		var roots []library.Root
		for _, l := range all {
			roots = append(roots, l.Root)
		}
		if err = checkStreams(c.Roots, roots, nil); err != nil {
			return err
		}
		fmt.Println("LIBRARY_ID  TYPE  LAST_SCAN  NAME  ROOT")
		for _, l := range all {
			date := "never"
			if l.Latest.ID != "" {
				date = l.Latest.Completed.Format("2006-01-02T15:04:05Z07:00")
			}
			fmt.Printf("%s  %s  %s  %q  %q\n", l.ID, l.Kind, date, l.Name, l.Root.Path)
		}
		return nil
	}
	store, err := catalog.Open(c.Database, c.Roots)
	if err != nil {
		return err
	}
	defer store.Close()
	if err = checkStreams(c.Roots, nil, store); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	emit := json.NewEncoder(os.Stdout).Encode
	retention, err := store.Retention(ctx)
	if err != nil {
		return err
	}
	keep := c.Retention(retention).Value
	switch action {
	case "disable", "enable":
		return store.Disable(ctx, id, action == "disable")
	case "remove":
		return store.Remove(ctx, id, yes)
	case "retain":
		return store.Retain(ctx, id, override, keep)
	case "status":
		if err = store.Jobs(ctx, emit); err != nil {
			return err
		}
		return store.Transfers(ctx, false, func(d catalog.Delivery) error { return emit(transferEvent(d)) })
	case "resume":
		job, err := store.Resume(ctx, id, workers, rate)
		if err != nil {
			return err
		}
		if job.Directory == "" {
			job.Directory = c.ScanDir
		}
		if err = store.ProtectOutput(filepath.Join(job.Directory, ".output"), c.Roots); err != nil {
			return err
		}
		return execute(ctx, store, job, keep, yes, c)
	case "pause", "cancel":
		return store.Interrupt(ctx, id, action == "cancel")
	case "history":
		return store.History(ctx, id, emit)
	case "changes":
		return store.Changes(ctx, id, emit)
	case "snapshot":
		return store.View(ctx, id, emit)
	case "pin", "unpin":
		return store.Pin(ctx, id, action == "pin", keep)
	default:
		return errors.New("unknown command")
	}
}

type deliveryEvent struct {
	Type  string `json:"type"`
	Retry string `json:"retry,omitempty"`
	catalog.Delivery
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }

func transferEvent(d catalog.Delivery) deliveryEvent {
	state, retry := "pending", "filescan upload "+shellQuote(d.Path)
	if d.Accepted != "" {
		state = "accepted"
		retry = ""
	}
	return deliveryEvent{state, retry, d}
}
