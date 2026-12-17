# FileScan

FileScan helps locate files on disconnected drives and verify migrations to a NAS. **M3 adds resumable scans and local snapshot history.** The CLI streams a manifest and publishes completed scans in the local SQLite catalog. The server provides an embedded status page, retention settings, an ingest credential and catalog backup and restore. Portable inventories, uploads, search, comparisons and S3 indexing are later milestones.

## Download a Linux build

Sign in to GitHub and open [Test and build FileScan](https://github.com/se0wtf/filescan/actions/workflows/test-and-build.yml). Choose a successful run for the branch and commit you trust. Under **Artifacts**, download the archive for your machine. Use `uname -m` to check the architecture.

| Machine | Artifact |
|---|---|
| `x86_64` (AMD or Intel) | `filescan-linux-amd64.tar.gz` |
| `aarch64` (ARM64) | `filescan-linux-arm64.tar.gz` |

Extract the archive into an empty directory. For example, on an AMD or Intel machine run

```sh
tar -xzf filescan-linux-amd64.tar.gz
./filescan version
./filescan serve
```

The executable includes the web UI. The workflow runs on pushes, pull requests and manual dispatches. It uploads both builds after `make check arm64` and the ARM64 installation and scanner tests pass.

## Build locally

Build on Linux with Go 1.26.12 or later, Node 24, npm and Make. Tests also use Python 3, a C compiler for Go's race detector, Playwright Chromium and Docker Compose.

```sh
make setup build
./bin/filescan serve
```

Open [the server overview](http://127.0.0.1:8080). The binary includes the React frontend and SQLite. Node is only required to build or test. Stop with Ctrl+C. Run `make arm64` to cross-compile the ARM64 executable.

The default listener is loopback. The web interface has no login. Anyone with access can change unlocked preferences. Only expose it on a trusted private network. The ingest token is reserved for the upload protocol in M4.

## Scan a filesystem

Run the CLI on the Linux computer that has the drive mounted. Keep FileScan state and any redirected output outside the sources. A shell can truncate a redirected file before FileScan starts. Use read-only mounts for additional protection.

```sh
./bin/filescan scan /fixtures/drive-a --type external --name Photos --exclude '*.tmp'
./bin/filescan scan /fixtures/drive-a --mode quick
./bin/filescan scan /fixtures/network --type network
./bin/filescan scan /fixtures/network --mode full --include-hidden
```

- A new library defaults to `local`. A returning library keeps its UUID, name, type and library exclusions. FileScan checks the filesystem, relative root and inode. If a mount moves, confirm with `--library UUID` using the ID from the diagnostic. Conflicting roots, unavailable sources and replacements fail. On a first scan, check that the expected drive is mounted.
- Local and external libraries default to `incremental`. The first scan streams each eligible file once through BLAKE3-256 and MD5. Incremental scans reuse both hashes only for matching paths, inode, size and timestamps, including birth time where available. Reused entries include `reused: true` and the original verification date. Use `--mode full` to recompute every digest. Network libraries default to `quick`, which reads metadata only. Explicitly select a hashing mode to read network file content.
- Scans include empty and nonempty regular files. Each hard link has its own path and shares an inode with its aliases. A root argument can resolve through a symlink. Traversal skips symlinks, special files and nested mounts. Dot-prefixed entries and their descendants are hidden unless you pass `--include-hidden` for that run.
- Set global exclusions in the top-level TOML `exclude` array. Repeated `--exclude` flags replace that library's saved list. Use `--clear-exclusions` to remove it. Patterns use Go `path.Match` syntax. Patterns with a slash match a root-relative path, others match a basename at any depth. Matching directories prune the entire subtree.

Standard output is newline-delimited JSON. The first record gives the library and effective scope. Each following record describes an entry, an exclusion or a retryable error for a file or subtree. For invalid UTF-8 filenames, decode `path_bytes` from base64 to recover the exact relative path. The final summary gives counts, logical bytes and bytes read. Treat output without a summary as incomplete. Exit code 4 means there were entry errors. An empty scan emits a warning. A quick scan carries no digest or verification date.

### Progress and recovery

The scope record includes `scan_id` and `library.id`. Save these IDs for the commands below. Each second the CLI reports files processed and content bytes read on standard error. Use `--workers 4` for up to four concurrent hash operations (default 1, maximum 64). Set an aggregate read limit in bytes per second with `--rate 52428800` for 50 MiB/s. Zero means unlimited. Use the same database for all commands.

| Command | Effect |
|---|---|
| `filescan status` | List unfinished scan IDs, attempt numbers and saved record counts. |
| `filescan pause SCAN_ID` | Request a pause from a second terminal. Ctrl+C or SIGTERM also preserves checkpoints and exits with code 130. |
| `filescan resume SCAN_ID` | Validate the root and walk it again using the saved mode and filters. Optionally override `--workers` and `--rate`. |
| `filescan cancel SCAN_ID` | Discard unfinished work, including a paused scan. Published snapshots remain available. |

There is one unfinished scan per library at most. Checkpoints live in the catalog outside the source. After a crash, use `status` and `resume`. Reconnect the original storage at the recorded path first. A resume emits a new complete stream with the same scan ID. It rechecks metadata, skips content reads for matching saved entries (`checkpoint: true`), rereads changed files and drops obsolete paths. An interrupted file starts again from the beginning. Byte counts cover the current attempt.

Only successful publication changes the current snapshot. A completed scan can contain retryable errors. If enumeration fails for the root or no files are readable and there are errors, publication fails. If an empty result would replace a populated snapshot, inspect the mount and filters. Use `filescan resume SCAN_ID --yes` to recheck and confirm the empty result or `filescan cancel SCAN_ID` to discard the attempt. A first empty scan emits a warning.

### Local history

| Command | Effect |
|---|---|
| `filescan history LIBRARY_ID` | List completed snapshots, newest first, with scope, timestamps, pins and totals. |
| `filescan snapshot SCAN_ID` | Stream a retained snapshot, including first and last observation times, errors and exclusions, with the drive disconnected. |
| `filescan changes SCAN_ID` | Show added, removed, changed and moved paths, scope changes and errors. An unexpected change shows previous and current digests and verification times when size and mtime concealed an edit. |
| `filescan pin SCAN_ID` / `filescan unpin SCAN_ID` | Protect a snapshot from pruning or return it to normal retention. Unpinning may immediately expire it. |
| `filescan retain LIBRARY_ID 20` | Set a per-library count. Use `-1` for unlimited or `default` to inherit the global policy. Changing this setting applies it immediately. |
| `filescan disable LIBRARY_ID` / `filescan enable LIBRARY_ID` | Block or allow new scans while keeping history. Finish or cancel outstanding work first. |
| `filescan remove LIBRARY_ID --yes` | Permanently remove the registration and its catalog history, including pins. Source files remain untouched. |

The default is the ten latest snapshots plus any older pins. Metadata and verifications have separate validity intervals. For quick scans, inspect an earlier verified snapshot to see historical hashes. Move detection pairs unique additions and removals with matching inode, size and mtime and no conflicting hashes. Other cases remain separate. Enumeration errors and exclusions do not establish deletions.

M3 saves history on the machine that runs the scanner. M4 adds portable inventories and delivery.

## Settings

Explicit CLI flags take precedence over environment variables, TOML, stored web preferences and defaults. Startup paths and the listener are configured outside the browser. Snapshot retention is editable from the overview unless a higher-priority setting locks it. The global preference applies at the next scan to libraries without an individual override.

| Flag | Environment | TOML | Default |
|---|---|---|---|
| `--listen` | `FILESCAN_LISTEN` | `listen` | `127.0.0.1:8080` |
| `--database` | `FILESCAN_DATABASE` | `database.path` | `$XDG_DATA_HOME/filescan/filescan.db` |
| `--retention` | `FILESCAN_RETENTION` | `retention` | 10, or set -1 to keep all |
| `--roots` | `FILESCAN_ROOTS` | `roots` | No protected paths registered yet |

Use `--config FILE` or the optional `$XDG_CONFIG_HOME/filescan/config.toml`. XDG fallbacks are `~/.config` and `~/.local/share`. Example for a disposable installation with existing synthetic source directories:

```toml
listen = "127.0.0.1:8080"
roots = ["/fixtures/drive-a", "/fixtures/drive-b"]
retention = 10
exclude = ["*.part", "cache/private"]

[database]
path = "/state/filescan.db"
```

Use absolute root paths, colon-separated in flags and environment variables. Keep them configured for all commands. Output checks reject paths inside protected roots, symlinks in output paths and existing hard-linked destinations. Roots must resolve. Mount sources read-only for filesystem enforcement. Keep application state in a separate private, writable local directory outside monitored storage. Network-mounted SQLite databases are unsupported.

First startup creates a private credential alongside the database with suffix `.token`. It stays out of the web response and database backups. Keep the token file private. The catalog uses WAL, one active writer and up to 32 admitted write requests. Excess writes return HTTP 503. The lock file coordinates backup and offline restore.

## Backup and recovery

```sh
./bin/filescan backup /path/to/new-backup.db
# Stop the service before restoring.
./bin/filescan restore /path/to/new-backup.db
```

Use a new backup path. The export can run while serving. Restore validates the staged copy's application ID, schema, version and integrity before replacing the local database. A running server, existing journal or unknown destination prevents replacement. For a damaged installation, restore to a fresh local path with `--database`. Preserve the original and its sidecars for recovery. Backups cover catalog data only. Keep configuration and credentials separate.

## Verify

```sh
cd web && npx playwright install chromium && cd ..
make check
make benchmark
```

- `make lint` checks Go formatting, vet, frontend formatting and TypeScript.
- `make test` runs Go race tests, packaged CLI installation, scan and recovery checks, and React component tests. Run as a non-root user for permission tests. Install `strace` to include the scanner syscall check.
- `make e2e` launches the actual binary on an ephemeral loopback port with an empty executable search path. Playwright checks desktop and mobile layouts, console errors, accessibility, theme switching and persistence.
- `make docker-test` generates three fixture trees in temporary Docker volumes, validates independent SHA-256 expectations, detects a deliberate control mutation and verifies scans on read-only mounts, remount confirmation, service startup, backup, restore and restart. The test image runs as a non-root user on an internal network without host source mounts.
- `make benchmark` runs the [10M-entry SQLite baseline](docs/benchmark-m1.md). Run separately from quick checks.
- For a Linux ARM64 smoke test under user-mode emulation run `python3 tests/install.py "$(command -v qemu-aarch64-static)" ./bin/filescan-arm64` after installing the emulator.

See the [M1 report](docs/m1-verification.md), [M2 report](docs/m2-verification.md) and [M3 report](docs/m3-verification.md) for results and limitations.

## Approved V1 plan

[Proposal and capability scenarios](openspec/changes/filescan-v1/proposal.md) · [Discovery](openspec/changes/filescan-v1/discovery.md) · [Technical design and decisions](openspec/changes/filescan-v1/design.md#decision-records) · [Acceptance plan](openspec/changes/filescan-v1/acceptance.md) · [Milestones](openspec/changes/filescan-v1/tasks.md) · [Glossary](GLOSSARY.md)

Run `openspec validate filescan-v1 --strict` to validate the change structure.
