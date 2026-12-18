# M6 verification

[Tasks 6.1–6.3](../openspec/changes/filescan-v1/tasks.md) build on merged M5 at `a90f1f6`. The [exploration API guide](exploration-api.md) covers search syntax, paths, pagination, the schema upgrade and NAS scan controls. All fixtures were synthetic.

## Observations

| Case | Result |
|---|---|
| A1/A8 · Disconnected browsing | After detaching a drive, the old snapshot showed two files totaling six bytes under `old`. Expanding `old/letters` returned the full breadcrumb path. The current snapshot no longer had that folder. Docker also found `docs/toto.txt` through browsing and search after the client exited, with neither external drive mounted on the server. |
| A3/A8 · Find a lost file | Current search excluded the removed `old/letters/toto.txt`. Historical search returned its path, library, capture time, last observation and removal event. Its BLAKE3 link found the surviving `copy`. A separate move connected both old and new names. A quick scan supplied no current digest links. |
| A2/A8 · Filters | Tested case folding, single-character and variable-length wildcards, short fragments, literal brackets, extension, size, date, path, exact directory boundaries, library, snapshot, both digests and invalid inputs. Two directories with invalid UTF-8 bytes remained distinct when opening their identically named files. |
| A3/A9 · Upgrade and retention | Reopened a schema 4 fixture after detaching the root. All 1,031 matching PDFs appeared exactly once over six pages. Reusing the cursor with another filter failed. Pinning protected a historical hit at retention one. Unpinning pruned it. Confirmed removal left the source copy intact. |
| A5/A8 · Laptop | The dashboard stayed empty through offline scans. An upload published the library with separate scan and delivery times. Two late uploads preserved the latest capture and returned the right earlier version for a historical digest. Server scanning of an imported library was refused. |
| A3/A8 · Dashboard | A registered root appeared as never scanned. Two identical four-byte paths gave eight indexed bytes, four unique verified bytes and one duplicate. A subsequent quick scan reported two unhashed items and zero verified bytes. |
| A1/A4 · Server controls | A rate-limited run produced repeated live progress events. Pause, restart, resume and cancel left no published partial work. Another resumed job picked up modified files. Empty replacement needed confirmation. A missing root was refused. Shared-catalog tests prevented the CLI and server from taking over each other's checkpoints. |
| A2/A4 · Errors | A permission-denied synthetic file produced a partial snapshot with one retryable error. Restoring access and retrying completed a new snapshot with three files. The earlier error remained inspectable. |

## Commands

Run as a non-root user with the [build and test dependencies](../README.md#build-locally), strace, Docker Compose and QEMU user-mode ARM64 emulation.

```sh
make setup build
make check arm64
go test -json -race ./... >bin/race.log
for suite in install scan transfer comparison exploration
do
  python3 -B "tests/$suite.py" "$(command -v qemu-aarch64-static)" ./bin/filescan-arm64
done
openspec validate filescan-v1 --strict
git diff --cached --check
```

Local lint, 24 Go race tests (zero skips), eight packaged Python suites, one React test, two Chromium journeys and Docker Compose passed. All five ARM64 suites passed under QEMU. The Linux AMD64 and ARM64 archives extracted to the same executable bytes as the tested builds.

## Query plans and limits

A local HTTP diagnostic on the 1,031-PDF fixture exposed repeated filename lookups for each version when filtering by library. Reading the trigram index first reduced observed times across the six pages from about 0.77–0.95 seconds per page to about 6–9 milliseconds. The Go query plan test checks the outer index lookup for scoped filename search, history, BLAKE3 and MD5. This small diagnostic gives no production latency guarantee.

The first schema upgrade indexes retained versions and requires local disk space. Broad history queries and deep pages can be slower. Live searches may change across requests during publication. The browser checks covered the existing UI. The explorer, search and scan control screens are scheduled for M8. No physical ARM device, personal NAS, 40 TB dataset, live S3 service or M10 scale run was used.
