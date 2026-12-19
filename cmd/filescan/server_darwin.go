//go:build darwin

package main

import (
	"errors"

	"github.com/se0wtf/filescan/internal/config"
)

// The NAS service, web interface and S3 scans remain Linux-only per the
// M12 specification. The Darwin client provides scan, benchmark, link,
// libraries, history and delivery commands.
func runServe(c config.Config) error {
	return errors.New("the filescan serve command requires Linux; the NAS service and S3 scans are not available on macOS")
}
