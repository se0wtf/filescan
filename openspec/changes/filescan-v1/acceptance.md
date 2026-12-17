# V1 acceptance and test strategy

**Approved acceptance plan.** Test outcomes are recorded separately in the [M1 report](../../../docs/m1-verification.md). The scenarios in the five capability specs define expected behavior. This plan specifies how to demonstrate it. Every run uses generated data and isolated state. No personal mounts, storage accounts, NAS data or production credentials.

## First end-to-end proof

Generate three real directories in a fresh temporary workspace. Each letter below is a distinct, deterministic 4,096-byte payload. Equal letters mean byte-for-byte copies. Store the expected manifest outside all roots. Set the same modification time on A through G to catch shortcuts. The fixture generator must not call the production matching code.

| External drive A | External drive B | NAS | Expected finding from drives to NAS |
|---|---|---|---|
| docs/toto.txt (A) | — | docs/toto.txt (A) | Exact |
| photos/original.jpg (B) | — | albums/renamed.jpg (B) | Exists at another path and name |
| — | docs/gone.txt (C) | — | Missing |
| — | docs/edit.txt (D) | docs/edit.txt (E) | Modified and original content missing |
| docs/save.txt (F) | — | docs/save.txt (G), old/save.txt (F) | Modified path with preserved original |
| — | copy/toto.txt (A) | — | Duplicate source, one target copy |

1. Generate the trees at test time and compute the expected hashes with independent reference tools or published vectors. Keep a second manifest of names, types, permissions, ownership, sizes, modification times, link targets and content hashes. Exclude operating-system access times from comparisons.
2. Run the packaged CLI and server as separate non-root containers, with distinct source mounts read-only and application state writable elsewhere. The server cannot see the external drives. Start from an empty real SQLite file and run the actual migrations.
3. Run two normal CLI scans. Assert zero ingestion requests before each inventory is finalized. Assert automatic delivery without a manual upload command. Scan the NAS through the UI. Disconnect the drives and restart the service.
4. In Playwright, browse A, search for toto.txt across libraries and compare A plus B against the NAS. Verify five distinct source contents, three verified (60% by count and bytes), C and D uncovered, two modified paths and no false loss of F. The missing list must include D even when also marked modified. Copy mode also reports one missing A copy. Reverse the comparison and check E and G are uncovered.
5. Check every source against its pre-run manifest. Verify the scanner reported no denied write attempts. Inspect attempted mutating operations independently as described in A1. Destroy only test-owned volumes and directories.

## Cases that distinguish similar outcomes

| ID | Generated case | Expected evidence |
|---|---|---|
| A2 | Include a file in one scan, then exclude its directory. | Show the scope change. The earlier entry remains searchable in retained history. No deletion is inferred. |
| A3 | Hash an empty regular file and compare it to an identical empty file. | One distinct verified content, zero bytes and no division by zero. |
| A5 | Capture two inventories in explicit offline mode. Import the newer one first, then the older one. | The older receipt cannot replace the newer current view or change the newer observation date. |
| A6 | Compare identical filenames and sizes in different directories without hashes, then introduce conflicting primary digests. | First a probable match, then no content match for that pair. A different path alone is insufficient to identify a modification. |
| A6 | Include prefixes photos/ and photos-old/ on one endpoint, then try photos/2024/. | Accept the sibling, reject the nested root, and strip only the registered prefix from each relative path. |
| A7 | Use two source copies of a 1 MiB photo and one distinct 9 MiB video. Target only one copy of the photo. | Verified content count is 1 of 2. Verified bytes are 1 of 10 MiB. Copy mode also identifies one missing photo copy. |
| A7 | Source has one verified match plus a second entry without a digest. | Disclose the unknown entry separately. Never label the entire comparison verified. |
| A8 | Expose a library's older capture date and newer ingestion date, then change comparison views. | Dashboard uses capture time. Results preserve the filtered selection when switching to folders. |

## Retrospective cases

| Decision | Generated case | Required result |
|---|---|---|
| Q84 · A7, A8 | Source contains a 4 KiB photo and an 8 KiB document. The completely listed network target contains only an unhashed 4 KiB object under another name. | The first view shows one “Missing path, content unknown” and one confirmed missing document. Only 8 KiB contribute to confirmed missing bytes. Check file and folder counts. |
| Q85 · A7 | Compare two fully hashed trees with all required entries present at identical paths and one extra target file of unique content. Reverse the comparison. | Exact structure passes forward and reports the extra. Reversal reports that file as missing. |
| Q86 · A7, A8 | Mix explicit and latest choices that resolve to the same snapshot on opposite sides. Then replace one with an earlier snapshot of the same library. | The browser and direct API both reject the overlap before execution. The historical comparison runs. |
| Review · A7, A8 | Select two dates of one NAS library on the target side, then repeat on the source side. Include an explicit date plus “latest”. Try two distinct libraries as a control. | The UI and direct API reject either repeated library before counting copies. Two different libraries on one side remain valid. Q86 still permits different dates on opposite sides. |
| Q87 · A3, A7 | After a full scan, run a quick scan on unchanged files. Compare both snapshots separately to a verified reference. Also test incremental reuse against the full baseline. | Quick reads no content and supplies no current digest. Earlier hashes and dates remain historical. The incremental control labels reused hashes. |
| Q88 · A5 | Run two explicit offline scans in separate processes on different drives. Disconnect both drives. Complete a third scan online. Reject one older inventory while accepting the other two. Repeat with a fourth normal scan. | No request until the third scan finalizes. All three are attempted automatically. Keep the rejected inventory pending. The next batch contains only the retry and fourth inventory. Confirm four distinct server snapshots and no outstanding deliveries. |

## Acceptance matrix

| ID | Test setup and trigger | Required observable result |
|---|---|---|
| A1 · Read-only | Run real trees on read-only Docker mounts and again on disposable writable roots. Exercise cancellation, retry, failed ingestion, removal and output aliases. Instrument filesystem operations in Go tests and observe filesystem mutations on writable fixtures. | No attempted mutation of sources, transient creations, outside reads through links or persistent changes. Misplaced outputs fail before creation. Only test harness code changes fixtures between scans. |
| A2 · Discovery | Generate hidden trees, per-library exclusions, empty files, nested directories, Unicode, spaces, newlines, equal basenames, hard links, broken links, a symlink loop, FIFO and denied entries. Run as a non-root user. | Exact eligible set, errors and scope match fixture. No FIFO blocking. Empty regular files hash correctly. Aliases do not inflate copy counts. Detect overlaps and moved mounts. |
| A3 · Hashes and history | Use independent BLAKE3 and MD5 vectors, chunk-boundary sizes and a large streamed file. Add, move, remove and modify entries across 12 scans. Include same-length edits with restored mtime, a concurrent edit and one pinned snapshot. | Verify bytes read in quick, incremental and full modes, digest provenance, stable-file checks, unexpected changes and retained history. Reconstruct each retained view against its expected manifest. Unchanged scans do not duplicate all file rows. |
| A4 · Failure recovery | Interrupt at controlled checkpoints, restart, pause, cancel, remove a mount, deny enumeration, present an actual empty root, then decline or accept confirmation. | No partial or unavailable inventory becomes current. Empty confirmation works. Checkpoint reuse detects changed files. Unreadable paths remain unresolved and retryable. |
| A5 · Delivery | Start offline, reconnect before completion, finish offline, explicitly request offline mode, supply an invalid token, drop a connection mid-chunk and drop a receipt after commit. Submit duplicate, stale and damaged files. | At end only, online scans auto-upload. Offline or failed uploads persist with actionable status. Resume upload without source access. All completed pending inventories are automatically retried after normal configured scans until acknowledged. One snapshot per scan ID. No current-view regression or token leakage. |
| A6 · Remote evidence | Seed a disposable S3-compatible service with synthetic objects from a separate setup identity. Use a request recorder and controlled responses for pagination, rclone HEAD metadata, missing checksums, multipart ETags, failures and unsupported fields. Exercise a metadata-only network library too. | Permit bucket listing and object HEAD only. Fail on any object GET including range reads, or any mutation from FileScan. No network file content reads by default. Opaque ETags never verify content. Confirm uncertain, probable, checksum and conflicting matches. |
| A7 · Comparison | Run the three-root proof above, a split-target case, a many-to-many case, path collisions, metadata ambiguity, unreadable candidates and zero eligible files. Compare small randomized snapshots with an independent, exhaustive reference matcher. | Counts, bytes, classifications, exact and copy deficits, folder rollups, reversal and both evidence directions match the expected results. No double-counting or false 100% on unknown or empty inputs. |
| A8 · Browser | Run the real embedded UI against the packaged server. Exercise scan controls, disconnected browsing, historical and filtered search, folder and file findings, keyboard flow, temporary acknowledgements, undo, refresh, long paths and settings. | Capture desktop and phone layouts in light and dark modes. Check focus, labels, contrast, reduced motion and keyboard use. Fail on unexpected console errors, uncaught exceptions, failed requests and serious accessibility violations. Manually inspect representative screens. |
| A9 · Installation | Start native binaries and container images, vary config precedence, test hidden and environment-based token entry, restart, back up during ingestion and restore into a fresh location. Try corrupt and unsupported backups. | Preserve settings, identity, committed snapshots and pins. Rejected restores leave original data intact. Run CLI and HTTP smoke tests on AMD64 and ARM64. Inspect logs and artifacts for a generated secret sentinel. |
| A10 · Scale | Use a repeatable generator for 100K, 1M, 10M and 50M synthetic indexed entries with known overlap, edits and duplicates. Include concurrent ingestion, search, retention and comparisons. | Report database and index size, temporary disk usage, peak RSS, throughput, latency, result counts and query plans. Show bounded buffering and pagination. Report stress failures explicitly. |

## Early SQLite benchmark

Run the first A10 measurement in M1, using a local on-disk database, representative schema and indexes, and ten million synthetic entries split across libraries. Use a fixed seed and record expected overlaps, duplicate counts and gaps independently. Exercise representative SQL directly so the baseline does not depend on later API or UI work.

- Measure indexed BLAKE3 hits and misses, filename substring searches and comparisons between large libraries. Check result counts against the generated expectations.
- Repeat reads during batched ingestion. Record latency, ingestion throughput, query plans, peak memory, database and index sizes, and WAL growth.
- Record the command, hardware, seed, timings and any unexpected scans or contention. Use the findings to review indexing and transaction sizes. M10 repeats the baseline and runs the full A10 matrix against the integrated application.

## Test execution and evidence

- **On every change** run formatting, lint, Go unit and race tests, frontend type checks and component tests, real temporary filesystem and on-disk SQLite integration tests. Use fixed seeds, fresh directories and deterministic failure triggers instead of sleeps.
- **Before merge** run the Docker acceptance stack from clean images with isolated networking, generated credentials, ephemeral local volumes and no personal host paths. Require the three-root proof, ingestion faults, S3 request audit and Playwright critical journeys. No privileged containers or host Docker socket inside tests. No unavailable suite counts as a pass.
- **For release** run the complete matrix, current Chrome and Firefox, WebKit automation and a real Safari smoke check. WebKit alone does not establish Safari compatibility. Verify both Linux architectures. Include a separate real-file throughput workload with small files and large streaming data. Database-only generated rows measure query scale and cannot establish scanner throughput.
- **Performance targets** use a documented local SSD reference host and the 1M and 10M datasets. Report cold starts separately and measure warm p95 over at least 30 runs. Target dashboard under 2 s, first search page and result filtering under 1 s, folder and file detail under 500 ms, active progress updates every 1–2 s. Report total comparison time separately. Use 50M as a stress test. Record hardware, software versions, seed, concurrency and any missed targets before making support claims.
- **Diagnostics** publish exact commands, commit, counts, skips, failures, stdout stripped of credentials, fixture seed, failed expected/actual diff and sanitized Playwright traces. Explicitly record untested environments and provider-specific uncertainty. Local S3 compatibility tests cannot certify the live Next provider.

## Approval checklist

- [x] Record the [retrospective decisions](discovery.md#retrospective-decisions) in the draft scenarios and acceptance plan.

- [x] Owner accepts capability scenarios, the generated fixture and release checks.
- [x] Owner accepts the design details called out in [design.md](design.md).
- [x] Owner accepts [proposal](proposal.md) and [implementation tasks](tasks.md) before coding.
