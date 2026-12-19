package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/se0wtf/filescan/internal/catalog"
	"github.com/se0wtf/filescan/internal/config"
	"github.com/se0wtf/filescan/internal/transfer"
	"golang.org/x/term"
)

var errPending = errors.New("delivery pending")
var errUsage = errors.New("invalid arguments, see filescan help")

func remote(action string, args []string) error {
	if len(args) == 0 || args[0] == "" {
		return errUsage
	}
	c, err := config.Load(args[1:])
	if err != nil {
		return err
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
	if action == "connect" {
		token := os.Getenv("FILESCAN_INGEST_TOKEN")
		if token == "" {
			token, err = promptToken(ctx)
			if err != nil {
				return err
			}
		}
		return transfer.Save(store, c, args[0], token)
	}
	if c.Offline {
		return errUsage
	}
	path, err := filepath.Abs(args[0])
	if err != nil {
		return err
	}
	return deliver(ctx, store, c, &catalog.Delivery{Path: path})
}

func promptToken(ctx context.Context) (string, error) {
	fd := int(os.Stdin.Fd())
	state, err := term.GetState(fd)
	if err != nil {
		return "", errors.New("use a terminal or set FILESCAN_INGEST_TOKEN")
	}
	// ReadPassword blocks in a terminal read. Restore echo on Ctrl+C as
	// well as on normal completion, before the CLI exits.
	defer term.Restore(fd, state)
	fmt.Fprint(os.Stderr, "Ingest token: ")
	defer fmt.Fprintln(os.Stderr)
	answer := make(chan string, 1)
	go func() {
		secret, err := term.ReadPassword(fd)
		if err != nil {
			close(answer)
			return
		}
		answer <- string(secret)
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case token, ok := <-answer:
		if !ok {
			return "", errors.New("could not read ingest token")
		}
		return token, nil
	}
}

// An explicit upload can also be a detached inventory from another machine.
func deliver(ctx context.Context, store *catalog.Store, c config.Config, single *catalog.Delivery) error {
	conn, loadErr := transfer.Load(c.Connection)
	if errors.Is(loadErr, os.ErrNotExist) {
		if single == nil {
			return nil
		}
		return errors.New("run filescan connect first")
	}
	interactive := !c.JSON && term.IsTerminal(int(os.Stdout.Fd()))
	log := logger(c, "upload")
	pending := false
	send := func(d catalog.Delivery) error {
		log.Debug().Msg("upload started")
		err := loadErr
		if err == nil {
			d.Accepted, err = conn.Send(ctx, &d, func(offset, rate int64) {
				if c.Quiet || rate <= 0 {
					return
				}
				eta := int64(math.Ceil(float64(d.Size-offset) / float64(rate)))
				if interactive {
					fmt.Fprintf(os.Stderr, "Uploading %s of %s, %s/s, about %d s remaining\n", units(uint64(offset), false), units(uint64(d.Size), false), units(uint64(rate), true), eta)
				} else {
					json.NewEncoder(os.Stderr).Encode(map[string]any{"type": "upload_progress", "scan_id": d.ID, "offset": offset, "size": d.Size, "bytes_per_second": rate, "eta_seconds": eta})
				}
			})
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if d.ID == "" {
			return err
		}
		d.Result = ""
		if err != nil {
			log.Warn().Msg("upload pending")
			pending = true
			d.Result = err.Error()
		}
		if err = store.SaveResult(ctx, d); err != nil {
			return err
		}
		event := transferEvent(d)
		if !interactive {
			return json.NewEncoder(os.Stdout).Encode(event)
		}
		if d.Accepted != "" {
			fmt.Printf("Accepted %q at %s\n", d.Path, d.Accepted)
		} else {
			fmt.Printf("Pending %q (%s)\nRetry with %s\n", d.Path, d.Result, event.Retry)
		}
		return nil
	}
	var err error
	if single != nil {
		err = send(*single)
	} else {
		err = store.Transfers(ctx, true, send)
	}
	if err != nil {
		return err
	}
	if pending {
		return errPending
	}
	return nil
}
