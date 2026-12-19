package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/se0wtf/filescan/internal/catalog"
	"github.com/se0wtf/filescan/internal/config"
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
	case "link":
		return runLink(args)
	case "libraries", "retain", "enable", "disable", "remove", "status", "resume", "cancel", "pause", "snapshot", "changes", "history", "pin", "unpin":
		return manage(action, args)
	case "connect", "upload":
		return remote(action, args)
	case "scan":
		return runScan(args)
	case "version":
		fmt.Printf("FileScan M12 (inventory format %d)\n", catalog.InventoryVersion)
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
	case "serve":
		return runServe(c)
	}
	return errUsage
}
