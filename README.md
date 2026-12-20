# FileScan

FileScan helps locate files on disconnected drives and verify migrations to a NAS. [Web comparisons](docs/web.md#compare-drives-with-the-nas) separate confirmed losses from unresolved paths. The CLI scans drives locally and uploads completed inventories. The server indexes configured folders and S3-compatible storage, stores differential snapshots in SQLite and compares groups of libraries.

## Run the NAS server with Docker

Use [compose.yaml](compose.yaml) and [.env.example](.env.example) to pull `ghcr.io/se0wtf/filescan` for Linux AMD64 or ARM64. Copy the template to `.env`, set `FILESCAN_SOURCE` to an existing absolute folder and run `docker compose up -d --wait`. The dashboard defaults to [localhost](http://127.0.0.1:8080). Keep it on a trusted network.

Use `latest` for the latest successful main build or set `FILESCAN_TAG` to an exact published Git tag. See [Docker installation and every environment setting](docs/docker.md) for private access, S3, upgrades and recovery.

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

The executable includes the web UI. The archive also includes the [installation and recovery guide](docs/install.md), Dockerfile and Compose configuration. For a container install, set `FILESCAN_SOURCE` to an existing absolute path on the Docker host. It must be readable by UID 65532.

```sh
# In the extracted directory, put the path in .env to persist it across updates.
printf '%s\n' 'FILESCAN_SOURCE=/mnt/photos' > .env
docker compose -p filescan up --build --wait
```

Open [the local dashboard](http://127.0.0.1:8080) and select **/source** when adding a server folder. The source mount is read-only. The database and ingest token persist in the local `filescan_state` volume. The service has no login. Keep it private.

The workflow runs on pushes, pull requests and manual dispatches. Both archives come from the same build used for native, Compose and ARM64 tests. See [M10 release verification](docs/m10-verification.md) for environments tested, results and remaining gaps.

## Build locally

Build on Linux with Go 1.26.12 or later, Node 24, npm and Make. Tests also use Python 3, a C compiler for Go's race detector, Playwright Chromium and Docker Compose.

```sh
make setup build
./bin/filescan serve
```

Open [the dashboard](http://127.0.0.1:8080). The binary includes the React frontend and SQLite. Node is only required to build or test. Stop with Ctrl+C. Run `make arm64` to cross-compile the ARM64 executable.

The default listener is loopback. The web interface has no login. Anyone with access can start server scans, view paths, manage history and change unlocked preferences. Only expose it on a trusted private network. The upload API requires an ingest token.

## Scan a filesystem

Run `filescan help` to see required inputs and `filescan scan --help` for options, defaults and examples. A first scan only needs a directory. FileScan assigns the library ID automatically. Use `filescan libraries` to see filesystem libraries on this computer, including disconnected drives and the time of each last completed scan. Select the same `--database` if you keep several catalogs.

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

A terminal shows a human-readable scan summary. Pipe the output or use `--json` to get newline-delimited JSON. The first record gives the library and effective scope. Each following record describes an entry, an exclusion or a retryable error for a file or subtree. For invalid UTF-8 filenames, decode `path_bytes` from base64 to recover the exact relative path. The scan summary gives counts, logical bytes, bytes read and the inventory path. Transfer results follow separately. Treat output without a summary as incomplete. Exit code 4 means there were entry errors. An empty scan emits a warning. A quick scan carries no digest or verification date.

### Progress and recovery

Interactive scans and resumes use approximate totals from the last error-free snapshot when the root and filters still match. If the latest snapshot is unsuitable, **Discovering** counts eligible files and logical bytes without hashing. This costs an extra directory walk. Add `--no-estimate` to start immediately. Quiet, JSON and redirected runs skip discovery.

Progress uses decimal units (1 MB = 1,000,000 bytes). The recent rate covers up to 30 seconds. The average covers this scan attempt. After five seconds FileScan can show a remaining time based on bytes for full and first hashing scans, or completed files when it may reuse hashes or checkpoints. Large files, changes to the drive and cache effects can make it inaccurate. The ETA excludes finalization and upload.

To compare concurrency on the mounted drive, run `filescan benchmark /mnt/drive-a`. This reads file contents even on network drives. It follows current global exclusions, saved library exclusions and the most recent hidden-file setting. The default skips hidden entries. Use the registered root. The command hashes the same prefixes with BLAKE3 and MD5 in two rounds, first increasing then decreasing worker counts. Each trial reads up to 256 nonempty files, 64 MB per file and 512 MB overall. With eight trials this can read up to 4.096 GB.

The suggestion uses the fewest workers within 5% of the fastest aggregate throughput. Cached reads can overstate sustained throughput. The sample excludes enumeration and catalog work. Failed or unstable samples produce no suggestion. No scan is registered, uploaded or saved. Apply the result manually with `--workers`.

The JSON scope record includes `scan_id` and `library.id`. Save these IDs for the commands below. Each second the CLI reports files processed and content bytes read on standard error. Use `--workers 4` for up to four concurrent hash operations (default 1, maximum 64). Set an aggregate read limit in bytes per second with `--rate 52428800` for 50 MiB/s. Zero means unlimited. Use the same database for all commands.

| Command | Effect |
|---|---|
| `filescan status` | List unfinished scans, checkpoint counts, pending uploads and the last receipt. |
| `filescan pause SCAN_ID` | Request a pause from a second terminal. Ctrl+C or SIGTERM also preserves checkpoints and exits with code 130. |
| `filescan resume SCAN_ID` | Validate the root and walk it again using the saved mode and filters. Optionally override `--workers` and `--rate`. |
| `filescan cancel SCAN_ID` | Discard unfinished work, including a paused scan. Published snapshots remain available. |

There is one unfinished scan per library at most. Checkpoints live in the catalog outside the source. After a crash, use `status` and `resume`. Reconnect the original storage at the recorded path first. A resume emits a new complete stream with the same scan ID. It rechecks metadata, skips content reads for matching saved entries (`checkpoint: true`), rereads changed files and drops obsolete paths. An interrupted file starts again from the beginning. Byte counts cover the current attempt.

You can scan different libraries concurrently with one local catalog. If another writer blocks a checkpoint or publication, an active CLI scan or resume waits up to two minutes for that write. After five seconds the interactive terminal reports the wait. Press Ctrl+C to interrupt it. If the wait expires, use the printed `filescan resume SCAN_ID` command after the other writer finishes. Committed checkpoints survive. The last uncommitted batch may need rereading. This wait policy starts after the scan job is acquired and does not cover catalog startup or registration.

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

## Send inventories to the NAS

Run `filescan serve` on the NAS. Each laptop keeps a separate local catalog. Use the server's private `.token` file for the hidden prompt on the laptop. For the example URL, provide an HTTPS reverse proxy to the server on your VPN. Plain HTTP sends both the token and metadata in cleartext.

```sh
filescan connect https://filescan.home
filescan scan /fixtures/drive-a --type external --offline
filescan scan /fixtures/drive-b --type external
filescan status
```

The first scan stays local. You can disconnect drive A. When the second scan finishes, FileScan sends both completed inventories automatically. The same catch-up runs after each normal connected scan across all libraries in that local catalog. It runs once per scan, with no background agent. `connect` saves one destination and credential in `$XDG_CONFIG_HOME/filescan/connection.json` with mode 0600. It works offline and checks authentication on delivery. Changing the destination redirects all outstanding deliveries.

For automation, supply `FILESCAN_INGEST_TOKEN` only to `connect`. For example, with Bash tracing disabled and a private file already available locally, run

```bash
FILESCAN_INGEST_TOKEN="$(< /private/path/ingest.token)" filescan connect https://filescan.home
```

- **Local completion** produces a unique, standalone SQLite `.filescan` file with scan settings, timestamps, paths, metadata, evidence and errors. It contains no file contents or stored credentials. Filenames and paths can be sensitive. Keep the directory private and outside all libraries. The catalog retains the incremental baseline independently.
- **Offline collection** works with `--offline` or without a saved connection. A resumed scan remembers its original directory and offline flag. The next normal connected scan includes outstanding files even when their directories were set with different `--scan-dir` overrides.
- **Retry** with `filescan upload '/path/from/status.filescan'`. The original drive can stay disconnected. Status lists all pending deliveries with paths, results and retry commands plus the most recent receipt. Keep pending files in place. Acknowledged files stay on disk and are skipped automatically. You may remove those copies after confirming acceptance. Snapshot retention only prunes catalog history.
- **Output** separates the local `summary` from each `accepted` or `pending` delivery event. Use `--json` for newline-delimited events and `--quiet` to suppress progress and individual entries. Progress goes to standard error. Transfer estimates use acknowledged bytes. Interactive scan estimates are advisory.

| Exit | Meaning |
|---|---|
| 0 | Requested work succeeded, including deliberate offline collection |
| 1 | Operation failed |
| 2 | Invalid command or argument syntax |
| 3 | At least one requested delivery is unconfirmed, even if other uploads succeeded or the scan had entry errors |
| 4 | Scan completed with entry errors and no failed delivery |
| 130 | Interrupted |

### Upload API

Every request uses the ingest credential as a Bearer token. Initialize with `POST /api/v1/uploads` and JSON fields `scan_id`, `size` in bytes and `sha256` for the inventory. Read `offset` from the response or `GET /api/v1/uploads/{id}`. Send binary chunks up to 1 MiB with `PATCH /api/v1/uploads/{id}` and the matching `Upload-Offset` header. Finish with `POST /api/v1/uploads/{id}/complete`. A successful receipt includes `accepted_at`. An identical retry returns the saved receipt. A different digest for a committed ID returns HTTP 409.

The server checks the digest and validates the inventory before publishing the snapshot and receipt together. It orders history by capture time and records delivery time separately. Imported paths describe the scanning machine and are never opened on the NAS. The [web app](docs/web.md#add-a-library-and-run-a-scan) uses the same upload protocol.

## Index an S3-compatible backup

Configure a named connection on the NAS, register a bucket or prefix, and start a manual metadata scan. FileScan lists current objects and reads selected headers without downloading content. A reliable MD5 plus size gives checksum evidence. Only matching BLAKE3 digests count toward verified coverage.

See [S3 configuration and scanning](docs/s3.md) for credential handling, request costs, rclone metadata and provider limitations. Back up existing catalogs before upgrading. M11 keeps the M10 catalog schema and inventory format.

## Find a file on a disconnected drive

Search the latest inventories, then include retained history if the file no longer appears.

```sh
curl -fsS 'http://127.0.0.1:8080/api/v1/search?q=toto.txt'
curl -fsS 'http://127.0.0.1:8080/api/v1/search?q=toto.txt&presence=history'
```

Use the [exploration API guide](docs/exploration-api.md) to follow a match to its copies, browse a folder, filter by hash or date and manage a server scan.

## Compare snapshots

Open **Compare** in the web app. Put the drives you expect to have backed up under **Source** and the NAS under **Target**. Select **Run comparison**. You can also start a temporary comparison with `POST /api/v1/comparisons`. The default view lists confirmed missing files alongside unresolved missing paths, with separate totals. Content mode counts each distinct verified content once. Copy and exact modes check independent copies and relative paths. Reversal uses the same fixed observations.

See the [comparison API guide](docs/comparison-api.md) for a two-drive NAS example, coverage calculations, candidate evidence and paged file and folder queries.

## Settings

Explicit CLI flags take precedence over environment variables, TOML, stored web preferences and defaults. Startup paths and the listener are configured outside the browser. Snapshot retention is editable in **Settings** unless a higher-priority setting locks it. The global preference applies at the next scan to libraries without an individual override.

| Flag | Environment | TOML | Default |
|---|---|---|---|
| `--listen` | `FILESCAN_LISTEN` | `listen` | `127.0.0.1:8080` |
| `--database` | `FILESCAN_DATABASE` | `database.path` | `$XDG_DATA_HOME/filescan/filescan.db` |
| `--scan-dir` | `FILESCAN_SCAN_DIR` | `scan_dir` | `$XDG_DATA_HOME/filescan/scan` |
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

Use `--log-level debug|info|warn|error`, `FILESCAN_LOG_LEVEL` or top-level TOML `log_level` in descending priority. The default is `info`. Operational diagnostics on stderr use readable terminal output and structured JSON when redirected. Usage errors remain plain text. Keep stderr separate from JSON inventory streams.

First startup creates a private credential alongside the database with suffix `.token`. The startup info log gives the resolved file path and connection command. The token stays out of logs, the web response and database backups. Keep the token file private. The catalog uses WAL, one active writer and up to 32 admitted write requests. Excess writes return HTTP 503. The lock file coordinates backup and offline restore.

## Backup and recovery

```sh
./bin/filescan backup /path/to/new-backup.db
# Stop the service before restoring.
./bin/filescan restore /path/to/new-backup.db
```

Use a new backup path. The export can run while serving. Restore validates the staged copy's application ID, schema, version and integrity before replacing the local database. A running server, existing journal or unknown destination prevents replacement. For a damaged installation, restore to a fresh local path with `--database`. Preserve the original and its sidecars for recovery. Backups cover catalog data only. Preserve pending `.filescan` files separately along with configuration and credentials. Interrupted server transfers use the `.uploads` directory alongside the catalog. Clients can retransmit missing chunks.

## Verify

```sh
cd web && npx playwright install chromium && cd ..
make check release-test
make benchmark
```

- `make lint` checks Go formatting, vet, frontend formatting and TypeScript.
- `make package` builds both Linux archives under `bin/`. `make release-test` also extracts the host archive and checks installation, recreation and recovery on an isolated Compose network. On AMD64 with static QEMU, `sh tests/arm-image.sh` exercises the ARM64 image.
- `make test` runs Go race tests, packaged CLI installation, scan, recovery, offline delivery, HTTP fault, comparison, exploration and S3 request tests, and React component tests. Run as a non-root user for permission tests. Install `strace` to include the scanner syscall check.
- `make e2e` launches the actual binary on an ephemeral loopback port with an empty executable search path. Playwright checks desktop and phone layouts, accessibility, themes, retention, scan controls, resumable import, browsing and historical search.
- `make docker-test` generates three fixture trees in temporary Docker volumes, validates independent SHA-256 expectations, detects a deliberate control mutation, audits S3 requests against a disposable service and verifies scans on read-only mounts, remount confirmation, authenticated catch-up, disconnected browsing and search, NAS comparison, service startup, backup, restore and restart. The test image runs as a non-root user on an internal network without host source mounts. Playwright on the Linux host reaches the server through its private Docker bridge address to scan the NAS and compare two disconnected drives against it before and after restoring the service.
- `make benchmark` runs the [10M-entry SQLite baseline](docs/benchmark-m1.md). Run separately from quick checks. See [M10 measurements](docs/benchmark-m10.md) for the application workload and real-file scanner tests.
- For a Linux ARM64 smoke test under user-mode emulation run `python3 tests/install.py "$(command -v qemu-aarch64-static)" ./bin/filescan-arm64` after installing the emulator.

See the [M1 report](docs/m1-verification.md), [M2 report](docs/m2-verification.md), [M3 report](docs/m3-verification.md), [M4 report](docs/m4-verification.md), [M5 report](docs/m5-verification.md), [M6 report](docs/m6-verification.md), [M7 report](docs/m7-verification.md), [M8 report](docs/m8-verification.md), [M9 report](docs/m9-verification.md), [M10 report](docs/m10-verification.md) and [M11 report](docs/m11-verification.md) for results and limitations.

## Approved V1 plan

[Proposal and capability scenarios](openspec/changes/filescan-v1/proposal.md) · [Discovery](openspec/changes/filescan-v1/discovery.md) · [Technical design and decisions](openspec/changes/filescan-v1/design.md#decision-records) · [Acceptance plan](openspec/changes/filescan-v1/acceptance.md) · [Milestones](openspec/changes/filescan-v1/tasks.md) · [Glossary](GLOSSARY.md)

Run `openspec validate filescan-v1 --strict` and `openspec validate cli-usability --strict` to validate both changes.
