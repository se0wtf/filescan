# M3 verification

[Tasks 3.1–3.3](../openspec/changes/filescan-v1/tasks.md) build on merged M2 at `e91a2cd`. The [CLI guide](../README.md#progress-and-recovery) covers recovery and retention. Tests use synthetic data in temporary directories, local SQLite files and disposable Docker volumes.

## Results

| Acceptance case | Observed behavior |
|---|---|
| A1 · Read-only operation | The non-root Docker checks verified the 11 source files before and after scanning, pinning, disabling and removing catalog data. They repeated after a service restart. The writable fixture manifest stayed identical through library controls, backup, removal and restore. The scanner syscall trace and inotify controls passed. |
| A3 · Verification | Quick views omitted hashes. Incremental scans reused eligible digests with their original verification time and read zero unchanged content. Full verification identified same-size, restored-mtime edits, including an edit first observed by a quick scan. Change records exposed the old and new digests and dates. |
| A3 · History | Twelve scans exercised additions, removals, edits and moves. Tests checked paths and MD5 against the actual files using Python hashlib and compared every retained file record with its scan stream. The ten newest snapshots and one older pin reconstructed after pruning. Releasing the old pin expired it. Per-library unlimited, finite and inherited retention passed. |
| A3 · Storage | On 3,000 generated files, four unchanged rescans added zero metadata, proof or change rows. The sixth scan read only the eight-byte replacement and increased each count from 3,000 to 3,001. No staged rows remained after publication. |
| A4 · Recovery | The CLI was killed after emitting a checkpoint and interrupted with Ctrl+C during another run. A replacement root was refused. Resuming the original root reused the stable checkpoint and reprocessed an edited file. Pause, concurrent resume rejection and cancellation of active and stopped jobs passed. Incomplete work never replaced the last completed view. |
| A4 · Scope and promotion | Excluded or inaccessible subtrees produced no false removals. A scan with zero eligible files and enumeration errors failed even with confirmation. A genuinely empty replacement required confirmation. Both cancellation and confirmed resumption passed. |
| Resource controls | Four workers processed 320 files across 17 directories under the Go race detector. A shared limit of 60 bytes/s took at least 200 ms to read 12 bytes across four workers. A throttled CLI scan emitted progress on standard error. |
| Upgrade and recovery | The M1 upgrade test retained settings. A separate local upgrade using the previous M2 binary preserved a generated library's UUID, name, type and filters. Restoring a backup recovered a pinned snapshot after confirmed removal. |

## Reproduce

Run as a non-root Linux user with procfs, strace, Playwright Chromium, Docker Compose and QEMU user-mode ARM64 emulation available.

```sh
make setup
(cd web && npx playwright install chromium)
make check arm64
python3 tests/install.py "$(command -v qemu-aarch64-static)" ./bin/filescan-arm64
python3 tests/scan.py "$(command -v qemu-aarch64-static)" ./bin/filescan-arm64
python3 -B tests/history.py "$(command -v qemu-aarch64-static)" ./bin/filescan-arm64
```

All 17 Go tests passed with the race detector and zero skips. Native and emulated ARM64 installation, scan and history checks passed. The frontend build emitted non-fatal lucide-react directive warnings. The packaged CLI tests run in separate processes. The recovery tests synchronize on emitted records and signals. The storage test inspects counts in the completed catalog. The normal check includes lint, Go race tests, native installation, scanner, history and storage tests, one React test, desktop and mobile Chromium journeys and Docker Compose.

## Boundaries

Checkpoints operate at file boundaries. Scans re-enumerate the source on resume and rehash an interrupted file. An active scan needs temporary SQLite space for its observations. Published snapshots share unchanged intervals. Publication is one SQLite write transaction, so competing writers may wait during finalization. The small storage check does not establish full-scale performance on 40 TB.

No physical ARM machine, external drive, network share or personal NAS was used. M3 stores history locally. Portable inventories and upload recovery belong to M4, with browser history and controls in later milestones.
