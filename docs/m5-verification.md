# M5 verification

[Tasks 5.1–5.3](../openspec/changes/filescan-v1/tasks.md) build on merged M4 at `e1de48a`. The [comparison API guide](comparison-api.md) describes the interface, evidence, coverage denominators and operational limits. All checks used synthetic data.

## Results

| Case | Observed behavior |
|---|---|
| A7 · Three roots | Two drives supplied six paths with five distinct contents. The NAS covered three contents and 12,288 of 20,480 distinct bytes (60% for both ratios). The default result contained `docs/gone.txt` and `docs/edit.txt`. The latter was also modified. `docs/save.txt` was modified but its original content survived at `old/save.txt`. Copy mode added the short second A copy. Reversal found E and G missing. |
| A1/A7 · Docker | A non-root CLI delivered both drive inventories, then exited. The separate server container had only the read-only NAS mount. Its local CLI recorded the NAS snapshot. The HTTP comparison reproduced the two missing and two modified paths by count and checked the missing filenames. All 11 fixture checksums passed after restart. |
| A7 · Selections | The API rejected overlapping snapshots after resolving latest, repeated libraries on either side, mismatched IDs, nonexistent observations and an empty selection. Two dates of one library on opposite sides passed. |
| A3/A7 · Evidence | Quick observations had no current digest. Incremental matches retained the earlier verification date and reuse label. Synthetic catalog observations tested MD5-only evidence in both directions, conflicting primary hashes despite equal MD5 and matching primary hashes despite different MD5. Two equal basenames produced two ambiguous metadata candidates. |
| A7 · Uncertainty | A 4 KiB renamed, unhashed possibility stayed separate from one confirmed 8 KiB missing document across file and folder pages. A denied target file prevented a definitive absence. Three verified contents plus two unhashed source entries produced an inconclusive outcome. |
| A7 · Denominators | The unequal-size fixture gave 50% by content count and 10% by bytes. An empty file covered by an empty file gave 100% by count and a null byte ratio. An empty source gave no percentage. |
| A7 · Copies and exact paths | Hard links counted once per identity. Two paths on one target inode could not satisfy two independent source copies. A split target with sufficient instances passed. An alias case with competing path assignments passed. An extra entry allowed forward exact success and became missing on reversal. |
| A7 · Independent reference | Python seed 83 generated 20 four-library cases. Exhaustive assignments using original payload bytes agreed in all 40 directions on counts, bytes, copy and exact deficits. Individual rows agreed on exact, relocated, modified and missing classifications. |
| A7 · Ingestion and retention | A writer pruned a snapshot while a catalog reader held the resolved selection. Extraction still read the old filename. In the packaged test a remote upload replaced the only retained snapshot while 240 files were paged in groups of 17. All sizes from 240 down to 1 appeared exactly once. Twelve folder groups totaled 28,920 bytes. Reversal and a repeat of page one stayed unchanged. Invalid cursor reuse was rejected. |
| A7 · Lifecycle | Discarding a completed comparison returned its ID to HTTP 404. Normal shutdown cleaned the remaining temporary comparison files. |

## Commands

Run as a non-root user with the [build and test dependencies](../README.md#build-locally), strace, Docker Compose and QEMU user-mode ARM64 emulation.

```sh
make setup build
make check arm64
for suite in install scan transfer comparison
do
  python3 -B "tests/$suite.py" "$(command -v qemu-aarch64-static)" ./bin/filescan-arm64
done
openspec validate filescan-v1 --strict
git diff --check
```

Local lint, 22 Go tests with the race detector (zero skips), seven packaged Python suites, one React test, two Chromium journeys and Docker Compose passed. Installation, scanning, transfer and comparison passed on the emulated ARM64 binary. Both Linux archives extracted to the same executable bytes as the tested builds.

## Boundaries

A local diagnostic with 2,500 empty files per side with the same set of relative paths exposed repeated scans of one large digest group. Constraining the path join and indexing weaker evidence reduced a single observed comparison from about 19.9 s to 0.46 s on this host. This small diagnostic does not establish a performance target. Temporary metadata and indexes consume local disk space. Matching memory depends on the largest group of competing path assignments, especially for hard links. Deep pages and folder totals can require additional SQLite work.

The browser checks cover the existing overview. Comparison screens and acknowledgements are scheduled for M9. No physical ARM device, personal NAS, live S3 service, 40 TB workload or full M10 scale matrix was used.
