# FileScan

FileScan helps locate files on disconnected drives and verify migrations to a NAS. **M1 provides the server foundation.** It serves an embedded status page, persists the retention preference, provisions an ingest credential and supports catalog backup and restore. Scanning starts in M2. Uploads, search and comparisons are later milestones.

## Run locally

Build on Linux with Go 1.26.12 or later, Node 24, npm and Make. Tests also use Python 3, a C compiler for Go's race detector, Playwright Chromium and Docker Compose.

```sh
make setup build
./bin/filescan serve
```

Open [the server overview](http://127.0.0.1:8080). The binary includes the React frontend and SQLite. Node is only required to build or test. Stop with Ctrl+C. Run `make arm64` to cross-compile the ARM64 executable.

The default listener is loopback. The web interface has no login. Anyone with access can change unlocked preferences. Only expose it on a trusted private network. The ingest token is reserved for the upload protocol in M4.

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
- `make test` runs Go race tests, packaged CLI installation checks and React component tests.
- `make e2e` launches the actual binary on an ephemeral loopback port with an empty executable search path. Playwright checks desktop and mobile layouts, console errors, accessibility, theme switching and persistence.
- `make docker-test` generates three fixture trees in temporary Docker volumes, validates independent SHA-256 expectations, detects a deliberate control mutation and verifies read-only mounts, service startup, backup, restore and restart. The test image runs as a non-root user on an internal network without host source mounts.
- `make benchmark` runs the [10M-entry SQLite baseline](docs/benchmark-m1.md). Run separately from quick checks.
- For a Linux ARM64 smoke test under user-mode emulation run `python3 tests/install.py "$(command -v qemu-aarch64-static)" ./bin/filescan-arm64` after installing the emulator.

See the [M1 verification report](docs/m1-verification.md) for results and limitations.

## Approved V1 plan

[Proposal and capability scenarios](openspec/changes/filescan-v1/proposal.md) · [Discovery](openspec/changes/filescan-v1/discovery.md) · [Technical design and decisions](openspec/changes/filescan-v1/design.md#decision-records) · [Acceptance plan](openspec/changes/filescan-v1/acceptance.md) · [Milestones](openspec/changes/filescan-v1/tasks.md) · [Glossary](GLOSSARY.md)

Run `openspec validate filescan-v1 --strict` to validate the change structure.
