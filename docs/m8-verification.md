# M8 verification

[Tasks 8.1–8.3](../openspec/changes/filescan-v1/tasks.md) build on merged M7 at `83245a4`. The [web guide](web.md) describes the user workflows. Tests use synthetic data, temporary catalogs and the embedded production build. M8 keeps catalog schema 6 and portable inventory format 1.

## Browser observations

| Scenario | Observed behavior |
|---|---|
| A8 · First launch and settings | The empty dashboard offered registration and import. Light and dark themes rendered on desktop and phone. Reload preserved the chosen theme and retention. Refresh discarded an unsaved change. An environment override disabled the retention input and identified its origin. |
| A1/A4 · Scan controls | A rate-limited 1 MiB file showed progress in Activity. Pause, resume and cancel left the library without a snapshot. A subsequent scan completed. Empty replacement required confirmation. Cancelling preserved the completed snapshot. |
| A6 · Named connection | The browser registered a bucket and normalized prefix with the server's named connection. The scan dialog offered metadata only. Missing credentials produced a visible failure that could be cancelled. The separate S3 audit checks the requests. |
| A5 · Delivery | The CLI created two inventories. After removing the source fixture, the browser sent the newer inventory first. A component fixture also checked a January capture with a February upload. The latest view stayed current. A separate 3,000-file inventory resumed at byte 1,048,576. Sending it again required no extra chunks and left one snapshot. |
| A3/A8 · History | Switching snapshots recovered the original folder. A pin protected the older snapshot at retention one. Disable, enable and confirmed removal worked on the imported catalog. |
| A8 · Explorer | Expanding a folder in place loaded its children. Opening it changed the breadcrumbs. A 54-file directory produced 50 rows on page one. Sorting by size brought a three-byte long filename to the first row. A scoped search combined a wildcard, UTC date bounds and MD5. |
| A8 · Lost file | Ctrl+K focused filename search. The latest view excluded the removed path. Including history and filtering by library, path, extension and byte limits located `docs/toto.txt` and its last observation. Details showed the removal and linked to `copy.txt`. Clipboard readback matched the path. Escape restored focus to the file. |
| A1/A8 · Containers | The laptop container exited before browser inspection. The UI ran a full scan on the read-only NAS mount. Opening `a/docs/toto.txt` showed current matches on drive B and the NAS. An HTTP origin without clipboard access exposed selectable path text. Docker verified all 11 fixture files against independent checksums, including after backup and restore. |

## Reproduce

Use the [build dependencies](../README.md#build-locally), strace, Linux Docker Compose with a host-reachable private bridge, Playwright Chromium and QEMU user-mode ARM64 emulation.

```sh
make setup
go mod verify
make check arm64
go test -json -race ./... >bin/race.log
for suite in install scan transfer comparison exploration s3
do
  python3 -B "tests/$suite.py" "$(command -v qemu-aarch64-static)" ./bin/filescan-arm64
done
openspec validate filescan-v1 --strict
git diff --cached --check
```

Playwright records screenshots under `web/test-results`. Import journeys disable traces to keep credentials out of artifacts. The browser checks flag uncaught errors, console errors, failed requests, HTTP errors, horizontal overflow and serious or critical axe violations on inspected screens.

## Results

The initial combined run received SIGTERM during Playwright. I reran the browser and Docker suites separately against the same embedded build, with a different Docker screenshot output directory to avoid concurrent cleanup. Two ARM64 comparison runs received SIGTERM. The complete comparison suite then passed under QEMU with its synthetic temporary directory on tmpfs (`TMPDIR=/dev/shm`).

- Build, module verification, Go vet, formatting and TypeScript checks passed. The native run passed 26 Go race tests with zero skips, nine packaged Python suites and two React tests.
- All 16 packaged Chromium journeys passed, eight per viewport. The additional Docker Chromium journey, read-only fixture checks, S3 audit, comparison, backup and recovery passed. The 17 inspected browser states had zero serious or critical axe violations. There were no unexpected HTTP failures, console errors or uncaught exceptions in the passing journeys.
- All six packaged ARM64 suites passed under QEMU, including the 40 randomized comparison directions and pagination during concurrent ingestion.
- Both Linux archives extracted to executables byte-identical to their tested builds. Both reported M8 and inventory format 1.

## Review and scope

The UI review used [Modern Web Guidance](https://github.com/GoogleChrome/modern-web-guidance), [Emil Design Engineering](https://aiforui.dev/skills/emil-design-eng) and [Unslop](https://github.com/heydamir/unslop). It covered native dialogs, focus return, reduced motion, legibility and spacing. Manual inspection caught a narrow Filters button that wrapped one character per line. A new height assertion covers this case. Folder navigation also exposed a table pagination reset loop. The table now uses server pagination with stable empty rows while requests load.

The browser runs used Chromium at 1280 × 820 and 375 × 812. The phone viewport emulates touch. No live Next connection, personal storage, physical ARM64 device or 40 TB dataset was used. The missing-file comparison screens and acknowledgements belong to M9. Release browser coverage, including Firefox and real Safari, and scale measurements remain in M10.
