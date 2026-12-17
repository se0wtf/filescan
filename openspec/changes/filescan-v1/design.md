# FileScan V1 design

## Context

The main workload is a single private installation with several intermittent clients, about 40 TB of mixed storage and an S3-compatible photo backup. The number of indexed files, changes between scans and query patterns drive database cost. Only synthetic data may be used for development and tests.

## Goals / Non-Goals

Prioritize trustworthy coverage, independent local scanning, repeatable results and simple installation. A successful scan describes observed files within its recorded scope. It cannot certify excluded files or an atomic view of a live, changing filesystem. See the [proposal](proposal.md) for exclusions.

## Decisions

### Decision records

The [glossary](../../../GLOSSARY.md) defines the terms. The [discovery record](discovery.md) identifies which answers superseded earlier proposals. These records explain five decisions that would be expensive to reverse.

| Decision | Consequence |
|---|---|
| [One Go executable](../../../docs/adr/0001-go-single-binary.md) | The laptop and NAS share scanning behavior and the server ships with its UI. |
| [Embedded SQLite](../../../docs/adr/0002-embedded-sqlite.md) | Database writes are coordinated on one host. |
| [Dual hashing](../../../docs/adr/0003-dual-hashing.md) | Attached drives incur additional CPU cost to avoid a second read for future S3 checks. |
| [Metadata-only S3](../../../docs/adr/0004-metadata-only-s3.md) | A provider without usable checksums can leave coverage unresolved. |
| [Local-first delivery](../../../docs/adr/0005-local-first-ingestion.md) | The laptop needs local space and can finish a scan without connectivity. |

### Runtime and boundaries

One Go module provides a Linux CLI and server under cmd/filescan. Shared internal packages own configuration, scanner, hashing, inventory, SQLite storage, ingestion, comparison, search and HTTP API. The web workspace builds React and TypeScript with Vite into embedded assets. Keep migrations, tests, Docker packaging and OpenSpec alongside them. Use a Makefile for repeatable build and test commands.

Use Go for a single distribution and shared streaming code. Use embedded SQLite, a configurable local path and WAL with one bounded write queue, short transactions and independent read connections. Do not mount the database over NFS or SMB. No arbitrary library or row limits. In M1, run the [SQLite benchmark](acceptance.md#early-sqlite-benchmark) on the proposed schema and indexes. Use the results to evaluate query plans, write contention and checkpoint growth before building the full comparison and search features. Repeat with the finished application in M10.

### Source protection

Separate inventory outputs from read-only source access. Validate real roots and output ancestors, including aliases and nested or overlapping locations, before creating files. Use constrained root-relative reads with symlink traversal disabled. Revalidate opened file type and identity, size and timestamps across streaming reads. Never open devices or FIFOs for hashing. Refuse ambiguous root replacement until reviewed. A missing mount must not be interpreted as its empty parent directory. Deploy mounted sources read-only and restrict the service to configured roots. An imported client path never authorizes a NAS filesystem scan.

Register local, external, network and S3 roots. Use a UUID independent of device paths. Compare device or filesystem identity plus relative root where reliable. Check bucket, endpoint and prefix boundaries for S3, so photos/ and photos-old/ are distinct. Refuse known overlap and ask the user to resolve uncertain aliases. Do not synthesize physical redundancy from directory counts.

### Inventory and retention

| Entity | Durable facts |
|---|---|
| Library | UUID, type, name, policy, disabled state, filesystem or S3 identity, root, last observation |
| Scan | Stable scan ID, library, capture and completion times, mode, effective filters, errors, client, completion |
| Snapshot | Published view of a library for one scan, capture order, retention pin and recorded scope |
| Entry version | Original relative path, basename, extension, size, mtime, available birth/change times, file identity, applicable object metadata and presence interval |
| Digest | Algorithm, bytes, source, verification time and whether reused, linked to the observed version |
| Observation | First and last seen, error scope, retry outcome and tombstone when disappearance is established |
| Transfer | Stable scan ID, inventory digest, acknowledged offsets, receipt and publication state |

Preserve original Linux path bytes, safely encode for transport and escape display text. Derive folders from paths. Index library and parent, name, time, size, digest and snapshot membership. Use a measured substring index for filename search with a fallback for short queries. Keep only changes across server snapshots and validate unchanged versions by interval. Preserve necessary predecessor state when pruning. Default to ten most recent completed snapshots plus pins. Reconcile late deliveries by capture order without replacing newer work. Surface unresolved conflicts for review. Inaccessible subtrees are unknown, never inferred deleted.

### Local-first scanning

Default attached scans calculate BLAKE3-256 and MD5 over each buffer once. Bound hashing concurrency and support read-rate limits. Incremental reuse requires matching identity where available, size, timestamps and hash policy. Quick snapshots contain metadata only. Display any prior digest and verification time as history, never as evidence for that quick snapshot. Incremental scans may reuse eligible digests with their original verification time and a visible reuse label. Full scans recompute hashes. A network scan defaults to metadata only. Record exclusions and partial failures in every view.

For S3, list the configured bucket and prefix and fetch selective HEAD metadata. Read rclone mtime and base64 MD5 when valid. Distinguish reliable whole-file MD5 from opaque or multipart ETags. The Next endpoint's actual checksum behavior is unconfirmed. Keep an unknown state for unsupported metadata. No object-body downloads, even for probing. Restrict credentials to the server and never persist them in an inventory.

### CLI and transfer protocol

| Command | Contract |
|---|---|
| filescan serve | Start standalone or NAS service with the embedded UI |
| filescan connect URL | Accept the ingest token through hidden input or a documented environment variable and store a protected client connection |
| filescan scan PATH | Identify or create a library, finalize locally, then automatically send the new and all pending inventories if configured |
| filescan resume | Resume a checkpoint after checking identity and previously processed files |
| filescan upload FILE | Retry pending inventory delivery without drive access |
| filescan status | Report local jobs, last transfer outcome and pending paths |
| filescan backup FILE / restore FILE | Create a consistent backup or validate and restore while stopped |
| filescan version | Report build and inventory format versions |

Use XDG config, data and cache paths. Default inventory directory is $XDG_DATA_HOME/filescan/scan or ~/.local/share/filescan/scan. Support --scan-dir, --offline, --json, --quiet, --yes, scan mode and resource settings. Proposed exit codes are 0 for successful requested work, 1 for failure, 2 for usage, 3 for completed scan with delivery pending, 4 for completed scan with entry errors and 130 for interruption. Report both outcomes in JSON when combined. Use code 3 when a requested batch still has unconfirmed uploads, even if the latest inventory succeeded. Deliberate offline collection alone is a success.

A scan produces an inventory. On a laptop this inventory is a full portable file, allowing independent offline use. The server validates the inventory and publishes a snapshot, storing only changes against the prior observations. A server-side scan uses the same publication rules locally. Retention of server snapshots and deletion of local pending files are separate concerns.

Write checkpoint state outside the source. Finalize a standalone SQLite file atomically with no dependency on WAL sidecars. Keep the last successful baseline locally. Reserve unique paths for pending scans to prevent overwrite. Explicit offline and unconfigured scans end locally and leave the completed inventory queued. The NAS has no live visibility into laptop scans before delivery.

V1 uses one configured FileScan server for all CLI inventory deliveries. After a configured scan finishes normally, include the new inventory and every completed pending inventory across libraries in one automatic delivery attempt. This includes earlier --offline scans. Track pending inventory IDs and paths independently of drive mounts and scan directory overrides. Never transfer raw source files, incomplete checkpoints, unrelated files or previously acknowledged baselines.

Record receipts per inventory. Retry interrupted transfers from acknowledged offsets. If one inventory is rejected, continue with the others while the service is available. Preserve and report all unconfirmed paths with retry commands. A lost receipt may cause a retry, so server acceptance must remain idempotent.

Proposed HTTP contracts under /api/v1 use opaque IDs, JSON except file chunks and event streams, explicit errors and bounded cursor pagination.

| Resource | Operations |
|---|---|
| /libraries and /libraries/{id}/snapshots | Register, list, disable, confirm removal, list snapshots and pin |
| /scans and /scans/{id}/events | Trigger server jobs, pause, resume, cancel, retry errors and stream progress via SSE |
| /uploads and /uploads/{id} | Authenticate, initialize by scan ID, byte length and digest, query offset, append a chunk at expected offset |
| /uploads/{id}/complete | Validate the complete inventory, publish atomically and return a durable receipt |
| /snapshots/{id}/entries and /search | Browse one directory, retrieve detail and search across selected history |
| /comparisons and /comparisons/{id}/results | Start a temporary job on fixed snapshots, report progress, page results or folder totals |
| /settings and /overview | Show effective configuration origins, edit permitted settings and retrieve dashboard counts |

CLI and web import use the same authenticated ingest path. Never expose a stored token to the browser. Require the user to supply it for import. Treat uploaded SQLite as untrusted. Limit size and resources, validate integrity, schema, version and data, disable extension loading, reject executable schema objects, read only known tables and copy validated values into owned tables. Never execute submitted SQL. An identical retry returns the prior receipt. A conflicting payload for one ID fails.

### Comparison and UI

Resolve latest selections once, then fix snapshot IDs for the run, including reversal. In the UI and on the server, require unique library IDs within each side and reject a snapshot ID shared across sides. This prevents a single copy observed twice from satisfying two required copies. A historical comparison can still use one snapshot of a library on each side when their IDs differ. Query indexed digest and size groups on the server, then path matches, then filename candidates. Use exact relative paths after stripping the configured root or prefix. Prefer exact paths when assigning limited copies and never reuse a target instance to meet two required copies. Collapse hard-link aliases within the same known file identity. Exact structure checks every required source copy at its expected relative path. Report extra target entries without failing the forward check. Keep path findings independent of content findings.

Treat comparison direction, evidence and path findings separately. The source defines the requirement. The combined target supplies candidates. A match can establish coverage even if the expected path is modified.

| Evidence for one candidate | Finding | Counts toward verified content |
|---|---|---|
| Equal BLAKE3 for consistent sizes | Verified, with path change if applicable | Yes |
| Reliable whole-file MD5 and size agree, no stronger contradiction | Checksum match | No |
| Only relative path and size agree | Probable match | No |
| Only filename and size agree | Probable match, show all candidates | No |
| Different sizes or contradictory comparable digests at the expected path | Modified, continue looking elsewhere | No |
| Candidate evidence is incomplete | Unverified, show uncertainty | No |

Calculate content coverage twice, once by count of distinct source BLAKE3 digests and once by summing the byte length of one entry per distinct digest. Use matched content in the numerator and all distinct source content with BLAKE3 evidence in the denominator. Report the count and size of unhashed source entries separately. A ratio for a hashed subset cannot certify the whole selection. Display an unavailable percentage for any zero denominator, including bytes for a collection of empty files.

For example, two copies of a 1 MiB photo and one 9 MiB video make two distinct contents totaling 10 MiB. If only the photo has a verified match, coverage is 50% by content count and 10% by bytes. A missing second photo copy matters in copy mode. Acknowledging the video only changes the browser view.

An unresolved target that could hold missing content prevents a definitive absence claim. Show “Missing path, content unknown” by default in a separate section when an absent path leaves the original content unresolved. Exclude these paths from confirmed missing counts and bytes in both views. Keep acknowledgements in browser memory only.

The dashboard lists every library and last scan. Browse one snapshot at a time. Search spans history. Compare opens on missing findings with a file table and expandable folder totals. Use TanStack Query and Table, server pages and measured virtualization where necessary. Use accessible HTML, responsive CSS, explicit labels and restrained motion. Review against [Modern Web Guidance](https://github.com/GoogleChrome/modern-web-guidance), [Emil Design Engineering](https://aiforui.dev/skills/emil-design-eng) and [Unslop](https://github.com/heydamir/unslop).

### Configuration and trust

Apply flags over environment over TOML over stored UI settings over defaults. Lock higher-priority values in the UI. Keep secrets in protected server files or runtime secret inputs. Generate the ingest token once, separate from inventories. Bind standalone use to loopback by default. Expose the service only through a private network boundary. Anyone with web access can operate its controls. Restrict state changes to same-origin requests, avoid accepting arbitrary host paths and never pass tokens in URLs.

## Owner review

The [retrospective decisions](discovery.md#retrospective-decisions) resolve Q84–Q88. The full V1 package still requires owner approval before implementation.

## Risks / Trade-offs

- Cached hashes can miss metadata-preserving edits. Display last verification and provide full rehashing.
- Single-writer contention can stall ingestion. Benchmark mixed workloads, queue depth, query latency and WAL growth.
- Keeping laptop baselines costs space. Never evict unsent files automatically. Report insufficient disk space without invalidating the previous inventory.
- Read-only source access does not prevent OS-managed access-time changes on ordinary writable mounts. Use read-only mounts for strong filesystem enforcement.
- Review details proposed here include exit codes, token entry for web import, exact path matching, retention of pins beyond the normal window and the benchmark method. These are draft choices pending owner approval.
