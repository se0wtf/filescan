# Verification — 2026-12-20

Ran on Linux amd64 with Go 1.26.12, local synthetic files, temporary catalogs and offline scans. Cross-built Linux arm64 and Darwin arm64. Neither ARM64 binary was executed. No physical external drives, live uploads or production data were used for contention tests.

## Acceptance results

1. The original CLI passed the no-delay control and failed during delayed publication with SQLITE_BUSY. With the change, both processes completed in both cases. The regression test checks 3,000 and 600 distinct paths, sizes, MD5 values, unique output records, one snapshot and one readable queued inventory per scan. The pending checkpoint stalled output within the 256-record batch limit.
2. Holding the writer during resumed publication for seven seconds produced one interactive waiting notice after finalization started and one publication after release. Separate six-second contention runs produced only the summary in quiet mode and 3,002 valid stdout records in JSON mode for 3,000 files. Redirected progress remained JSON.
3. Catalog tests with a 100 ms budget exercised both checkpoint and publication exhaustion. Each retained two committed records, created no snapshot, queue entry or partial file, and reread only the six changed bytes on resume. A separate CLI run held the writer for the production budget. It exited with code 1 after 120.02 seconds and printed the correct resume command. Resume completed all 600 files with 2,396 of 2,400 bytes read, reusing the first four-byte checkpoint.
4. SIGINT exited with code 130 within two seconds while the other connection still held the writer lock. The first checkpoint survived and the same job resumed successfully.
5. The tests exercise a read-only writer, an invalid job during the transaction and an independent reader blocking commit under rollback journaling. Each failure propagated. A single-connection pool retained its original five-second timeout. Existing same-library exclusion, cancellation and server tests passed.

## Checks

- `make lint` and `make test` passed, including the Linux CLI build, Go race tests, 14 Python integration scripts and two web unit tests.
- `python3 -B tests/contention.py` passed again after tightening the redirected output assertions.
- Final `go vet ./...` and `go test -race ./...` passed across all ten packages with tests, including the busy commit regression.
- `npm --prefix web run e2e` passed all 28 desktop and mobile Chromium tests.
- Strict OpenSpec validation and Git whitespace checks passed.
