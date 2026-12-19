package main

import (
	"fmt"
	"runtime"
	"strings"
)

type command struct{ name, required, purpose, example, options string }

const scanOptions = `  --workers N       Concurrent hash readers (1–64, default 1)
  --rate N          Combined bytes/s limit (default 0, unlimited)
` + outputOptions

const resumeOptions = `  --workers N       Concurrent readers (1–64, saved value by default)
  --rate N          Combined bytes/s limit (saved value, 0 unlimited)
` + outputOptions

const outputOptions = `  --offline         Keep inventory locally and skip automatic delivery
  --quiet           Suppress progress and entries
  --json            Emit machine-readable records and numeric progress
  --no-estimate     Skip terminal discovery and ETA
  --yes             Allow an empty scan to replace the current view
`

var commands = []command{
	{"scan", "PATH", "Inventory a directory. Only PATH is required. FileScan never writes to the source. Later scans reuse its local library.", "/mnt/photos --name Photos --type external",
		`  --name NAME       New library name (default directory name)
  --type TYPE       local (default), external or network
  --library ID      Confirm an existing local ID after remounting.
                    Omit for new libraries. FileScan assigns the ID.
                    See filescan libraries.
  --mode MODE       incremental hashes new or changed files (local/external default)
                    full hashes every eligible file
                    quick reads metadata only (network default)
  --include-hidden  Include hidden entries (skipped by default).
                    Pass --include-hidden=false to opt out of an inherited
                    hidden-file preference from linking.
  --exclude GLOB    Replace saved exclusions. Repeat for more patterns.
                    Quote globs such as '*.tmp'. Directories skip whole trees.
  --clear-exclusions Remove saved exclusions instead of setting --exclude
  --scan-dir PATH   Inventory directory (default ~/.local/share/filescan/scan)
` + scanOptions},
	{"libraries", "", "List local filesystem libraries, IDs, roots and last scan dates.", "", "  --remote          List eligible remote libraries on the connected server\n"},
	{"link", "PATH", "Link a local folder to a remote imported library by UUID. Reviews and inherits the latest scan's filters. Requires explicit confirmation; declining leaves both catalogs unchanged.", "/Volumes/BigSpeedy --library UUID", "  --library ID      Remote library UUID (required)\n  --yes             Confirm without interactive prompt (required when not on a terminal)\n"},
	{"benchmark", "PATH", "Read a sample with 1, 2, 4 and 8 workers. No registration or upload.", "/mnt/photos", "  Reads contents even on network mounts. Up to 512 MB per trial, two rounds.\n  Up to 256 files, first 64 MB each. Cache effects can affect results.\n"},
	{"serve", "", "Start the private web service. Token file is DATABASE.token (Compose /state/filescan.db.token).", "--roots /mnt/photos", `  --listen ADDRESS  Bind address (default 127.0.0.1:8080)
  --retention N     Snapshots per library (default 10, -1 unlimited)
`},
	{"connect", "URL", "Save the server URL and ingest token via hidden prompt or FILESCAN_INGEST_TOKEN.", "https://filescan.home", ""},
	{"upload", "FILE", "Send a completed .filescan inventory to the connected server.", "drive.filescan", "  --quiet           Suppress upload progress\n  --json            Emit machine-readable transfer events\n"},
	{"status", "", "Show unfinished scans and pending deliveries.", "", ""},
	{"pause", "SCAN_ID", "Pause an active scan and keep checkpoints.", "SCAN_ID", ""},
	{"cancel", "SCAN_ID", "Cancel an unfinished scan and discard checkpoints.", "SCAN_ID", ""},
	{"resume", "SCAN_ID", "Continue an unfinished scan. Workers and rate default to the saved settings.", "SCAN_ID", resumeOptions},
	{"history", "LIBRARY_ID", "List retained scan IDs for a library.", "LIBRARY_ID", ""},
	{"snapshot", "SCAN_ID", "Print a retained inventory.", "SCAN_ID", ""},
	{"changes", "SCAN_ID", "Print changes recorded by a scan.", "SCAN_ID", ""},
	{"pin", "SCAN_ID", "Protect a snapshot from retention cleanup.", "SCAN_ID", ""},
	{"unpin", "SCAN_ID", "Allow retention cleanup of this snapshot.", "SCAN_ID", ""},
	{"retain", "LIBRARY_ID COUNT", "Set retention to a positive count, -1 for unlimited or default to clear the override.", "LIBRARY_ID 10", ""},
	{"disable", "LIBRARY_ID", "Prevent new scans and preserve history.", "LIBRARY_ID", ""},
	{"enable", "LIBRARY_ID", "Allow new scans again.", "LIBRARY_ID", ""},
	{"remove", "LIBRARY_ID --yes", "Delete library history. Source files remain untouched.", "LIBRARY_ID --yes", ""},
	{"backup", "FILE", "Create an online database backup at a new path. Save the token separately.", "backup.db", ""},
	{"restore", "FILE", "Restore a database backup while the server is stopped.", "backup.db", ""},
	{"version", "", "Print the FileScan and inventory versions.", "", ""},
}

func helpFlag(s string) bool { return s == "-h" || s == "--help" || s == "-help" }
func showHelp(name string) error {
	if name == "" || name == "help" {
		fmt.Println("FileScan — read-only file inventories\n\nStart with: filescan scan /mnt/photos\nRun filescan help COMMAND for options and examples.\n\nCommands and required inputs:")
		for _, c := range commands {
			fmt.Printf("  %-30s %s\n", strings.TrimSpace(c.name+" "+c.required), c.purpose)
		}
		return nil
	}
	for _, c := range commands {
		if c.name == name {
			req := c.required
			if req == "" {
				req = "none"
			}
			fmt.Printf("%s\n\nUsage: filescan %s\nRequired: %s\n", c.purpose, strings.TrimSpace(name+" "+c.required), req)
			if name != "version" {
				configHome := "~/.config"
				if runtime.GOOS == "darwin" {
					configHome = "~/Library/Application Support"
				}
				fmt.Print("\nOptional settings after required inputs:\n" + c.options + `  --config FILE     TOML (default ` + configHome + `/filescan/config.toml)
  --database FILE   Local catalog (default ~/.local/share/filescan/filescan.db)
  --roots PATHS     Protected absolute roots separated by : (default none)
  --log-level LEVEL debug, info (default), warn or error
                    Overrides FILESCAN_LOG_LEVEL and TOML log_level.
`)
			}
			if strings.Contains(req, "LIBRARY_ID") {
				fmt.Println("Find IDs with filescan libraries.")
			} else if strings.Contains(req, "SCAN_ID") {
				fmt.Println("Find scan IDs with filescan status or filescan history LIBRARY_ID.")
			}
			fmt.Printf("\nExample: filescan %s\n", strings.TrimSpace(name+" "+c.example))
			return nil
		}
	}
	return errUsage
}
