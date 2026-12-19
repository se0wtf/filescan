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
	"strings"
	"syscall"
	"time"

	"github.com/se0wtf/filescan/internal/catalog"
	"github.com/se0wtf/filescan/internal/comparison"
	"github.com/se0wtf/filescan/internal/config"
	"github.com/se0wtf/filescan/internal/exploration"
	"github.com/se0wtf/filescan/internal/transfer"
	"github.com/se0wtf/filescan/web"
)

func main() {
	syscall.Umask(0077)
	if err := run(os.Args[1:]); err != nil {
		if !errors.Is(err, errUnsafeStderr) {
			fmt.Fprintln(os.Stderr, "filescan:", err)
		}
		if errors.Is(err, errUsage) || errors.Is(err, config.ErrArguments) {
			if len(os.Args) > 1 {
				for _, c := range commands {
					if c.name == os.Args[1] {
						fmt.Fprintf(os.Stderr, "Usage: filescan %s %s\nSee filescan help %s\n", c.name, c.required, c.name)
					}
				}
			}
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
		return showHelp("")
	}
	action, args := args[0], args[1:]
	for _, arg := range args {
		if helpFlag(arg) {
			return showHelp(action)
		}
	}
	switch action {
	case "version":
		if len(args) != 0 {
			return errUsage
		}
	case "help", "-h", "-help", "--help":
		if len(args) > 1 {
			return errUsage
		}
	case "serve", "libraries", "status":
	default:
		if len(args) == 0 || args[0] == "" || strings.HasPrefix(args[0], "-") {
			return errUsage
		}
	}
	var path string
	switch action {
	case "help", "-h", "-help", "--help":
		if len(args) == 0 {
			return showHelp("")
		}
		return showHelp(args[0])
	case "benchmark":
		return benchmark(args)
	case "libraries", "retain", "enable", "disable", "remove", "status", "resume", "cancel", "pause", "snapshot", "changes", "history", "pin", "unpin":
		return manage(action, args)
	case "connect", "upload":
		return remote(action, args)
	case "scan":
		return runScan(args)
	case "version":
		fmt.Printf("FileScan M11 (inventory format %d)\n", catalog.InventoryVersion)
		return nil
	case "backup", "restore":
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
	if err = checkStreams(c.Roots, nil, app.store); err != nil {
		return err
	}
	log := logger(c, "serve")
	log.Debug().Msg("catalog ready")
	log.Info().Str("token_file", c.Database+".token").Msg("Ingest token ready. Run filescan connect URL on the client and enter it at the hidden prompt.")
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
