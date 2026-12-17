# FileScan

FileScan helps locate files on disconnected drives and verify migrations to a NAS. **M2 adds read-only filesystem scanning.** The CLI streams a manifest and saves library registrations in the local catalog. The server provides an embedded status page, retention settings, an ingest credential and catalog backup and restore. Snapshots, uploads, search, comparisons and S3 indexing are later milestones.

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
- Local and external libraries default to `incremental`. M2 has no saved baseline yet, so all eligible entries are hashed. Both this first-pass mode and `full` stream each file once through BLAKE3-256 and MD5. Network libraries default to `quick`, which reads metadata only. Explicitly select a hashing mode to read network file content.
- Scans include empty and nonempty regular files. Each hard link has its own path and shares an inode with its aliases. A root argument can resolve through a symlink. Traversal skips symlinks, special files and nested mounts. Dot-prefixed entries and their descendants are hidden unless you pass `--include-hidden` for that run.
- Set global exclusions in the top-level TOML `exclude` array. Repeated `--exclude` flags replace that library's saved list. Use `--clear-exclusions` to remove it. Patterns use Go `path.Match` syntax. Patterns with a slash match a root-relative path, others match a basename at any depth. Matching directories prune the entire subtree.

Standard output is newline-delimited JSON. The first record gives the library and effective scope. Each following record describes an entry, an exclusion or a retryable error for a file or subtree. For invalid UTF-8 filenames, decode `path_bytes` from base64 to recover the exact relative path. The final summary gives counts, logical bytes and bytes read. Treat output without a summary as incomplete. Exit code 4 means there were entry errors. An empty scan emits a warning. A quick scan carries no digest or verification date.

M2 persists registrations and policies only. The stream is for inspecting the scanner. M3 adds checkpointing, incremental reuse and historical snapshots. M4 adds portable inventories and delivery.

## Settings

Explicit CLI flags take precedence over environment variables, TOML, stored web preferences and defaults. Startup paths and the listener are configured outside the browser. Snapshot retention is editable from the overview unless a higher-priority setting locks it. The preference takes effect when history is implemented.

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
- `make test` runs Go race tests, packaged CLI installation and scan checks, and React component tests. Run as a non-root user for permission tests. Install `strace` to include the scanner syscall check.
- `make e2e` launches the actual binary on an ephemeral loopback port with an empty executable search path. Playwright checks desktop and mobile layouts, console errors, accessibility, theme switching and persistence.
- `make docker-test` generates three fixture trees in temporary Docker volumes, validates independent SHA-256 expectations, detects a deliberate control mutation and verifies scans on read-only mounts, remount confirmation, service startup, backup, restore and restart. The test image runs as a non-root user on an internal network without host source mounts.
- `make benchmark` runs the [10M-entry SQLite baseline](docs/benchmark-m1.md). Run separately from quick checks.
- For a Linux ARM64 smoke test under user-mode emulation run `python3 tests/install.py "$(command -v qemu-aarch64-static)" ./bin/filescan-arm64` after installing the emulator.

See the [M1 report](docs/m1-verification.md) and [M2 report](docs/m2-verification.md) for results and limitations.

## Approved V1 plan

[Proposal and capability scenarios](openspec/changes/filescan-v1/proposal.md) · [Discovery](openspec/changes/filescan-v1/discovery.md) · [Technical design and decisions](openspec/changes/filescan-v1/design.md#decision-records) · [Acceptance plan](openspec/changes/filescan-v1/acceptance.md) · [Milestones](openspec/changes/filescan-v1/tasks.md) · [Glossary](GLOSSARY.md)

Run `openspec validate filescan-v1 --strict` to validate the change structure.
