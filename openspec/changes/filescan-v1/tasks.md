# Implementation tasks

Owner approval recorded on 2026-12-17 for the [proposal](proposal.md), [design](design.md), scenarios, [acceptance criteria](acceptance.md) and this checklist. Use separate feature branches and worktrees. Agree on interfaces before parallel work. No direct push to main, merge or deployment. Test IDs refer to the acceptance matrix.

## 1. Foundation and installation

[Verification report](../../../docs/m1-verification.md) · [SQLite results](../../../docs/benchmark-m1.md)

- [x] 1.1 Scaffold the Go module, web workspace, embedded assets and build targets. Verify one binary serves a smoke page without a Node runtime.
- [x] 1.2 Implement configuration precedence, protected paths, token generation and local binding. Test overrides, secret redaction and restart persistence in A9. Document standalone setup.
- [x] 1.3 Add SQLite migrations, local path selection, WAL, bounded writes and backup/restore. Exercise clean creation, migrations and damaged restore in A9.
- [x] 1.4 Build deterministic temporary fixture and Docker isolation harnesses. Verify fixture hashes independently and show the harness detects a deliberate test-only mutation in a disposable control tree.
- [x] 1.5 Run the initial A10 SQLite benchmark on 10M synthetic entries. Check BLAKE3 lookups, substring search and comparison counts with and without concurrent ingestion. Record reproducible timings, plans, disk and memory use per the [acceptance plan](acceptance.md#early-sqlite-benchmark).

## 2. Read-only scanning

[Verification report](../../../docs/m2-verification.md)

- [x] 2.1 Implement identity, overlap rejection, mount checks, scope changes and output isolation. Exercise A1 and A2 including aliases and inaccessible directories.
- [x] 2.2 Implement regular-file traversal, hidden policy, exclusions and scoped errors. Assert exact generated manifests in A2 and document scan scope.
- [x] 2.3 Implement bounded single-pass hashing and metadata mode. Check A3 vectors, read counts, quick-scan history isolation and network defaults including empty and large files.

## 3. Scans and snapshots

[Verification report](../../../docs/m3-verification.md)

- [x] 3.1 Add checkpoints, pause, cancellation, resumption, limits and progress. Run A4 interruption cases and document recovery.
- [x] 3.2 Implement incremental reuse, full verification, change history, retention and pinning. Compare reconstructed snapshots with A3 manifests.
- [x] 3.3 Add empty-result confirmation, atomic promotion and disable/remove behavior. Check A1 and A4 preserve source files and previous views on failure.

## 4. CLI and transfer

[Verification report](../../../docs/m4-verification.md)

- [x] 4.1 Add interactive and machine-readable commands, saved connection and XDG paths. Test exit status, interruption, hidden and environment token entry, redaction and offline use. Document the chosen environment variable and CLI examples.
- [x] 4.2 Create portable inventory finalization, latest local baseline and isolated pending files. Open copied inventories without sidecars and run sequential offline scans in A5.
- [x] 4.3 Implement authenticated resumable transfer, validation, atomic commit and receipts. Check A5 malformed input and deduplication including a lost receipt and out-of-order delivery.
- [x] 4.4 Automatically upload all completed pending inventories across libraries after finalization. Verify offline deferral, receipt tracking, partial rejection, manual retry and recovery across CLI restarts in A5.

## 5. Comparison engine

[Verification report](../../../docs/m5-verification.md)

- [x] 5.1 Resolve and validate snapshot IDs, reject repeated libraries within a side and shared snapshots across sides, and implement evidence priority and independent path findings. Pass A7 fixture and randomized reference checks.
- [x] 5.2 Add content, copy and directional exact modes, extras, inverse runs, unknowns, counts and bytes. Document coverage denominators and verify the unequal-size, empty and mixed-evidence cases in A7 and A3.
- [x] 5.3 Expose temporary background jobs and filtered folder and file pages. Verify stable pagination and exact totals during concurrent ingestion.

## 6. Browsing and search

[Verification report](../../../docs/m6-verification.md) · [Exploration API](../../../docs/exploration-api.md)

- [x] 6.1 Add single-snapshot directory, detail and matching-copy queries. Verify offline fixture navigation and computed folder sizes.
- [x] 6.2 Implement filtered current and historical search. Verify removed-file search, wildcard boundaries and large pages. Document search syntax.
- [x] 6.3 Expose library controls, lightweight dashboard summaries and live server events. Assert never-scanned libraries appear and laptop progress is absent until upload.

## 7. S3-compatible storage

[Verification report](../../../docs/m7-verification.md) · [S3 guide](../../../docs/s3.md)

- [x] 7.1 Implement named connections, prefix validation and paginated listing. Test A6 with generated objects and isolated credentials. Document provider limitations.
- [x] 7.2 Add selective metadata requests, provenance and retry handling. Enforce the A6 request audit, including multipart uploads and failures.

## 8. Web application

[Verification report](../../../docs/m8-verification.md) · [Web guide](../../../docs/web.md)

- [x] 8.1 Build the responsive shell, themes, dashboard, activity, settings and scan controls. Test keyboard operation and overrides in A8.
- [x] 8.2 Implement library creation, token-protected import, lifecycle controls and snapshot explorer. Verify A1 and A8 with real containers and disconnected sources.
- [x] 8.3 Add global search, details and identical copies. Verify historical discovery in A8 and document browsing workflows.

## 9. Missing-file workflow

[Verification report](../../../docs/m9-verification.md) · [Web guide](../../../docs/web.md#compare-drives-with-the-nas)

- [x] 9.1 Build multi-library selection, mode choice, snapshot selection and reversal. Assert one snapshot per library per side, shared snapshot rejection and valid historical comparisons in Playwright.
- [x] 9.2 Implement missing-first reports with a separate visible section for unresolved missing paths, folder and file views, filters, modified details, evidence and temporary acknowledgements. Run A7 and A8 and document the classifications.
- [x] 9.3 Run the full three-root proof from generation through UI, repeat after restart and record expected versus observed results.

## 10. Release verification

[Verification report](../../../docs/m10-verification.md) · [Installation](../../../docs/install.md) · [Scale measurements](../../../docs/benchmark-m10.md)

The local matrix includes all four dataset sizes. Release qualification still needs real Safari and a confirmed SSD reference host. ARM64 ran under QEMU.

- [x] 10.1 Package both Linux architectures and Docker Compose with read-only mounts. Verify installation, update and recovery instructions on clean targets using A9.
- [x] 10.2 Repeat the M1 baseline and measure all A10 datasets, peak resources and cold and warm timings. Record reproducible commands, hardware, supported ranges and remaining bottlenecks.
- [x] 10.3 Run build, lint, race, integration, Docker, accessibility and browser suites. Inspect desktop and mobile layouts and console. Publish exact results, unresolved failures and skipped environments against A1–A10.
