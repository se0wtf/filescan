package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/se0wtf/filescan/internal/catalog"
	"github.com/se0wtf/filescan/internal/config"
)

func manage(action string, args []string) error {
	var id string
	if action != "status" {
		if len(args) == 0 {
			return errors.New("expected ID")
		}
		id, args = args[0], args[1:]
	}
	var yes bool
	var override *int
	if action == "retain" {
		if len(args) == 0 {
			return errors.New("expected a retention count, -1 or default")
		}
		if args[0] != "default" {
			n, err := strconv.Atoi(args[0])
			if err != nil || n == 0 || n < -1 {
				return errors.New("expected a positive count, -1 or default")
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
			flags.IntVar(&workers, "workers", -1, "hash workers")
			flags.Int64Var(&rate, "rate", -1, "bytes per second")
		}
	})
	if err != nil {
		return err
	}
	store, err := catalog.Open(c.Database, c.Roots)
	if err != nil {
		return err
	}
	defer store.Close()
	if !safeStream(os.Stderr, nil, store) {
		return errUnsafeStderr
	}
	if !safeStream(os.Stdout, nil, store) {
		return errors.New("unsafe output destination")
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
		return store.Jobs(ctx, emit)
	case "resume":
		job, err := store.Resume(ctx, id, workers, rate)
		if err != nil {
			return err
		}
		return execute(ctx, job, keep, yes)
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
