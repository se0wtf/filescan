# M10 release verification

The packaged code is `d53f58a378f5b8fb0f847417909e7b857d63df50` with browser fixture synchronization in `086e92d`, based on merged M9 `a8e6a75`. See the [installation and recovery guide](install.md), [scale measurements](benchmark-m10.md) and [approved acceptance criteria](../openspec/changes/filescan-v1/acceptance.md). Catalog schema 6 and inventory format 1 are unchanged.

All four synthetic sizes returned the expected counts. The 50M stress run took 3 h 06 min 19 s, with a warm p95 of 1.21 s for the missing list. At 1M and 10M this took 81 ms and 234 ms respectively. The [stress report](benchmark-m10.md#50m-stress-run) covers the resumed fixture and interrupted supplemental SQLite check.

**Release qualification remains open** for a real Safari smoke test and a repeat on a confirmed local SSD reference host. No live provider or personal files were used. This report covers local execution. Hosted Actions and production deployment were outside this run.

## Environment

The Linux AMD64 VM reported kernel 6.12.121+deb13-cloud-amd64, Ryzen Embedded R2514, a three-CPU quota, 5 GiB RAM limit and a 120 GiB Btrfs virtual disk. Other builds, tests and synthetic database generation shared the host. Go 1.26.12, modernc.org/sqlite v1.64.0, Node 24.24.0, npm 11.21.3, Python 3.11.2, Docker 29.10.2, Compose 5.8.1 and QEMU user mode 7.2.22 were used. ARM64 hardware was unavailable.

## Reproduce

Run as a non-root Linux user with Docker access, a C compiler, strace and static AArch64 QEMU. Use a disposable checkout, the toolchain above and browser dependencies. Chrome uses the installed stable channel. Build the previous binary from merged M9 in a separate checkout with `make setup build` for the optional cross-version check.

```sh
make setup
(cd web && npx playwright install chromium firefox webkit)
make lint test release-test docker-test
go test -count=1 -race -json ./... >bin/race-final.log
sh tests/arm-image.sh
FILESCAN_UPGRADE_FROM="$PWD/../filescan-m9/bin/filescan" python3 -B tests/install.py ./bin/amd64/filescan
for suite in install scan transfer comparison exploration s3
do
  TMPDIR=/dev/shm python3 -B "tests/$suite.py" "$(command -v qemu-aarch64-static)" ./bin/arm64/filescan
done
for browser in chromium firefox webkit chrome
do
  (cd web && FILESCAN_BROWSER="$browser" npx playwright test --output="test-results/release-$browser")
done
openspec validate filescan-v1 --strict
```

Local browser libraries were unpacked in the ignored build directory. This VM used `FILESCAN_BROWSER_PATH` to point to the unpacked Google Chrome binary and to launch Playwright WebKit's WPE MiniBrowser with its private library paths. The browser variable also works with the standard Playwright installations. The four engines ran serially in the final pass. Desktop was 1280 × 820 and the touch viewport was 375 × 812. Firefox uses the narrow viewport and touch events without mobile browser emulation.

## Acceptance results

| Check | Local evidence |
|---|---|
| A1 · Read-only | Scanner syscall tracing, generated writable fixtures and Docker read-only mounts. The control mutation was detected. Names, file types, permissions, ownership, sizes, mtimes, links and SHA-256 matched after restart. |
| A2 · Discovery | CLI and scanner fixtures exercised exclusions, unusual names, empty files, denied paths, links, special files, overlap, scope changes and remounts. |
| A3 · Hashes and history | Digest and read-count tests, edit and retention cases, pinning and storage checks passed. The storage test found 3,001 entry versions across six retained snapshots. See the [real-file run](benchmark-m10.md#real-file-throughput). |
| A4 · Failure recovery | The history and scanner suites covered interrupted scans, checkpoints, retries, incomplete roots, cancellation and empty confirmation. |
| A5 · Delivery | Offline and out-of-order imports, interrupted transfers, dropped receipts, duplicate ingestion, credential entry and automatic catch-up ran with generated credentials. The two-drive Docker client delivered both pending inventories. |
| A6 · Remote evidence | The disposable S3 request audit and controlled CLI responses covered listing, selective metadata, multipart objects and failures. The tests reject body downloads. Network fixtures exercised weaker evidence. Live Next compatibility is unverified. |
| A7 · Comparison | Three-root proof, copy and exact modes, 40 randomized directions, paging and concurrent ingestion. The added filtered one-item pages concatenate to the expected missing list with unchanged totals. |
| A8 · Web | See browser matrix below. Real Safari remains untested. |
| A9 · Installation | See package and recovery checks below. |
| A10 · Scale | See the [benchmark report](benchmark-m10.md) for measurements and limits. |

The expected [three-root results](m9-verification.md#three-root-proof) were checked before and after restoring the service. They include 3/5 verified contents, 12/20 KiB verified, two missing paths, two modified paths, one overlap between those categories, three missing copies, five unmet exact paths and two uncovered contents in reverse. Historical search and browsing ran with both client drives disconnected.

## Packages and recovery

Both archives contain the tested executable, `Dockerfile`, `compose.yaml`, `.dockerignore` and `install.md`. The Make target extracts the host archive, checks the service UID, the read-only mount and the token file, scans a generated file, queries it over HTTP, recreates the container and repeats the search. It exports a live backup, removes the isolated test volume and restores to a fresh volume using the documented service-user import. The source remains read-only. The ARM64 image runs the binary and BusyBox under static QEMU with no external network.

The native update check started M9, created a retained history and pin, began an authenticated upload and backed up after the first 512 bytes. It committed the remaining bytes before restarting on M10. The upgraded service kept the token, settings, pinned history and completed upload. The restored backup kept the original committed history and excluded the unfinished upload. Attempts to restore while serving, restore a truncated database or apply schema version 999 were rejected. The offline failures left the original bytes intact. Tests checked generated secrets against process output, HTTP responses, inventory and backup bytes.

## Browser matrix and diagnostics

The final build, Go formatting, vet, Prettier, TypeScript and strict OpenSpec validation passed. The uncached [race run](m10/race.txt) passed 26 tests in ten packages including the strace check. No individual test was skipped. The embedded web package has no Go tests. [Nine native integration scripts and two frontend tests](m10/native.txt) passed, as did [six emulated ARM64 scripts](m10/arm64.txt), the packaged Compose check, ARM64 container smoke and cross-version upgrade. Both [Docker browser runs](m10/docker.txt) passed, taking 22.1 s initially and 19.0 s after restoration.

All [112 browser cases](m10/browsers.txt) passed on the final run. The two Docker cases are counted separately.

| Linux browser | Desktop | Touch viewport | Total time |
|---|---:|---:|---:|
| Google Chrome stable 159.0.8154.112 | 14/14 | 14/14 | 2.2 min |
| Playwright Chromium 160.0.8195.19 | 14/14 | 14/14 | 1.7 min |
| Playwright Firefox 162.0 | 14/14 | 14/14 | 2.9 min |
| Playwright WebKit 27.2 | 14/14 | 14/14 | 5.6 min |
| Safari on Apple hardware | unavailable | unavailable | — |

The test suite audits console errors, failed requests, HTTP errors, horizontal overflow and serious or critical axe violations on inspected screens. The manual review covered the light desktop dashboard, missing results, dark narrow folder review and narrow file details with long hashes. The inspected screens fit the viewport. Chromium and Chrome verify the actual clipboard content. Firefox and WebKit verify the success or manual-copy UI and the selected value when fallback is needed.

### Failures during verification

The [sanitized Playwright trace excerpts](m10/console.jsonl) retain diagnostics and request paths. Full traces can contain generated credentials, uploaded inventories, DOM and storage state and are excluded from the repository.

- The non-interactive missing-credential test inherited a terminal. Instead of exiting, `connect` prompted and timed out after 30 seconds. Non-interactive cases now close stdin. The hidden-prompt test retains its own terminal.
- Chrome's first seven desktop cases failed the empty-console assertion on a 404 for `/favicon.ico`. The run was interrupted in case eight. An embedded SVG icon fixed the request.
- An isolated WebKit screenshot probe reproduced the browser rejecting Playwright's injected animation synchronization stylesheet under the app CSP. The harness allows that single WebKit stylesheet diagnostic only during a screenshot. The app policy stays unchanged.
- A WebKit run passed 27 of 28 cases. The folder review test reloaded the dashboard and cancelled the initial settings and overview requests. The fixture now waits for both responses before handing the page to a test. An intermediate URL pattern missed the overview query string, causing 22 setup timeouts with six passes. The corrected predicate checks the pathname.
