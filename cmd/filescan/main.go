package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/se0wtf/filescan/internal/catalog"
	"github.com/se0wtf/filescan/internal/comparison"
	"github.com/se0wtf/filescan/internal/config"
	"github.com/se0wtf/filescan/internal/exploration"
	"github.com/se0wtf/filescan/internal/transfer"
	"github.com/se0wtf/filescan/web"
)

const usage = `FileScan
  filescan serve [--listen ADDRESS] [--retention COUNT]
  filescan scan PATH [--name NAME] [--type local|external|network] [--library UUID]
                     [--mode quick|incremental|full] [--include-hidden]
                     [--exclude PATTERN ... | --clear-exclusions]
                     [--workers N] [--rate BYTES_PER_SECOND] [--yes]
  filescan connect URL  (hidden prompt or FILESCAN_INGEST_TOKEN)
  filescan upload FILE
  filescan status
  filescan pause|cancel SCAN_ID
  filescan resume SCAN_ID [--rate BYTES_PER_SECOND] [--workers N] [--yes]
  filescan history LIBRARY_ID
  filescan snapshot|changes|pin|unpin SCAN_ID
  filescan retain LIBRARY_ID COUNT|-1|default
  filescan disable|enable LIBRARY_ID
  filescan remove LIBRARY_ID --yes
  filescan backup FILE
  filescan restore FILE
  filescan version

Scan and resume: --offline --quiet --json  (scan also accepts --scan-dir PATH)
Options after these commands: --config FILE --database FILE --roots PATH[:PATH...]
Serve defaults to 127.0.0.1:8080. Restore requires a stopped server.`

func main() {
	syscall.Umask(0077)
	if err := run(os.Args[1:]); err != nil {
		if !errors.Is(err, errUnsafeStderr) {
			fmt.Fprintln(os.Stderr, "filescan:", err)
		}
		if errors.Is(err, errUsage) || errors.Is(err, config.ErrArguments) {
			os.Exit(2)
		}
		if errors.Is(err, errPending) {
			os.Exit(3)
		}
		if errors.Is(err, errPartial) {
			os.Exit(4)
		}
		if errors.Is(err, context.Canceled) {
			os.Exit(130)
		}
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		fmt.Print(usage)
		return nil
	}
	action, args := args[0], args[1:]
	var path string
	switch action {
	case "help", "-h", "--help":
		fmt.Print(usage)
		return nil
	case "retain", "enable", "disable", "remove", "status", "resume", "cancel", "pause", "snapshot", "changes", "history", "pin", "unpin":
		return manage(action, args)
	case "connect", "upload":
		return remote(action, args)
	case "scan":
		return runScan(args)
	case "version":
		fmt.Printf("FileScan M10 (inventory format %d)\n", catalog.InventoryVersion)
		return nil
	case "backup", "restore":
		if len(args) < 1 {
			return errUsage
		}
		var err error
		path, err = filepath.Abs(args[0])
		if err != nil {
			return err
		}
		args = args[1:]
	case "serve":
	default:
		return errUsage
	}
	c, err := config.Load(args)
	if err != nil {
		return err
	}
	switch action {
	case "backup":
		return catalog.Backup(c.Database, path, c.Roots)
	case "restore":
		return catalog.Restore(c.Database, path, c.Roots)
	}
	ln, err := net.Listen("tcp", c.Listen)
	if err != nil {
		return err
	}
	defer ln.Close()
	c.Listen = ln.Addr().String()
	app, err := openServer(c)
	if err != nil {
		return err
	}
	defer app.store.Close()
	defer app.comparisons.Close()
	defer app.explorer.Close()
	srv := http.Server{Handler: app.handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv.BaseContext = func(net.Listener) context.Context { return ctx }
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	fmt.Printf("FileScan listening on http://%s\n", c.Listen)
	select {
	case <-ctx.Done():
		timeout, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(timeout)
	case err := <-done:
		return err
	}
}

type server struct {
	explorer    *exploration.Service
	comparisons *comparison.Service
	store       *catalog.Store
	handler     http.Handler
}

func openServer(c config.Config) (*server, error) {
	s, err := catalog.Open(c.Database, c.Roots)
	if err != nil {
		return nil, err
	}
	if err = catalog.EnsureToken(c.Database, c.Roots); err != nil {
		s.Close()
		return nil, err
	}
	mux := http.NewServeMux()
	if err = transfer.Register(mux, s, c); err != nil {
		s.Close()
		return nil, err
	}
	comparisons := comparison.Register(mux, s, c)
	explorer := exploration.Register(mux, s, c)
	mux.Handle("/", web.Assets())
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if _, err := s.Retention(r.Context()); err != nil {
			http.Error(w, "unavailable", 503)
			return
		}
		fmt.Fprintln(w, "ok")
	})
	mux.HandleFunc("/api/v1/settings", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		switch r.Method {
		case http.MethodPut:
			if c.Retention(0).Locked {
				http.Error(w, "retention is locked", 409)
				return
			}
			if typ, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); typ != "application/json" {
				http.Error(w, "expected JSON", 415)
				return
			}
			var update struct {
				Retention int `json:"retention"`
			}
			decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&update) != nil || decoder.Decode(new(any)) != io.EOF || update.Retention == 0 || update.Retention < -1 {
				http.Error(w, "invalid retention", 400)
				return
			}
			if err := s.SetRetention(r.Context(), update.Retention); err != nil {
				http.Error(w, "cannot save settings", 503)
				return
			}
		case http.MethodGet:
		default:
			w.Header().Set("Allow", "GET, PUT")
			http.Error(w, "method not allowed", 405)
			return
		}
		stored, err := s.Retention(r.Context())
		if err != nil {
			http.Error(w, "catalog unavailable", 503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"retention": c.Retention(stored), "listen": c.Listen, "database": filepath.Base(c.Database)})
	})
	protected := http.NewCrossOriginProtection().Handler(mux)
	return &server{explorer, comparisons, s, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'")
		protected.ServeHTTP(w, r)
	})}, nil
}
