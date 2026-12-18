# M9 verification

[Tasks 9.1–9.3](../openspec/changes/filescan-v1/tasks.md) build on merged M8 at `de17b1b`. The [web guide](web.md#compare-drives-with-the-nas) explains the workflow and [API guide](comparison-api.md) documents the additional sorting and direct-file options. The catalog stays at schema 6 and the portable inventory at format 1.

## Three-root proof

The [independent fixture](../tests/docker/tree) generates 11 regular files with 4,096 bytes each and one modification time. The non-root CLI and server use separate writable state and read-only mounts. After checking authenticated offline catch-up, the CLI runs a full online scan of each drive. Each produces one automatic delivery receipt. The client exits before the server-side comparison. The server sees only the NAS mount. The [browser test](../web/e2e/docker.spec.ts) scans the NAS, browses drive A, searches all three libraries and compares the two drives against the NAS. After backup, shutdown, restore and restart it repeats the investigation from the stored inventories without rescanning the NAS.

| Check | Expected | Observed before and after restart |
|---|---|---|
| Search | A and B have copies of toto.txt and the NAS has one | Three results. Browsing A linked to B and the NAS. |
| Content coverage | A, B and F survive out of A, B, C, D and F | 3 of 5 contents and 12 of 20 KiB, both 60% |
| Missing | C and D | docs/gone.txt and docs/edit.txt, 2 paths and 8 KiB |
| Modified | D replaced by E, F replaced by G | Both edit.txt and save.txt appeared. Only edit.txt was also missing. The evidence dialog showed the original F at old/save.txt and the modified file at docs/save.txt. |
| Relocation | B renamed | photos/original.jpg linked to albums/renamed.jpg |
| Copy count | One extra A required, plus C and D | 3 short and 12 KiB, including copy/toto.txt |
| Exact structure | Only docs/toto.txt matches in place | 5 unmet paths and 20 KiB |
| Reverse | E and G uncovered | docs/edit.txt and docs/save.txt, 2 paths and 8 KiB |

The fixture checks independent SHA-256 values and detects a deliberate change in a disposable copy. The pre-scan and final manifests agreed on names, types, permissions, ownership, sizes, modification times, link targets and content hashes. The native scanner test traced full and quick scans of a separate writable fixture with `strace` and found no attempted source changes. The HTTP proxy test independently checked that automatic delivery waited for finalized inventories, including the fourth scan and its retry batch.

## Other acceptance cases

- **A7** compared 40 randomized directions against an exhaustive reference matcher. The unequal-size case covered 1 of 2 contents and 1 of 10 MiB. Pagination stayed fixed during concurrent ingestion and pruning. The suite also checked hard links, collisions, empty and mixed evidence, direct children, group order, extras and copy deficits.
- **Q84** used a 4 KiB photo and an 8 KiB document against an unhashed 4 KiB file under a different name. The browser showed one confirmed loss of 8 KiB and one unresolved path of 4 KiB in both views. Reversal showed an inconclusive outcome and unavailable percentages. A separate pair of ambiguous filename matches exposed both candidates. Suppressing probable matches preserved the unresolved finding.
- **Q86** used one selector per library per side. Explicit and latest choices that referred to the same snapshot disabled the run. Comparing two capture dates of one drive succeeded. Marking a folder in one capture left that folder visible in the other after reversal.
- **A8** exercised file and folder acknowledgements, hiding, undo, a fresh comparison, extension filtering, keyboard input, grouping and long paths. The 52-path case paged at 50. Refresh preserved the original report after another scan. The next comparison found only one missing path.

## Reproduce

Run from the repository root with the dependencies in the [README](../README.md).

```sh
make setup
go mod verify
make check arm64
go test -json -race ./... >bin/race.log
for suite in install scan transfer comparison exploration s3
do
  TMPDIR=/dev/shm python3 -B "tests/$suite.py" "$(command -v qemu-aarch64-static)" ./bin/filescan-arm64
done
openspec validate filescan-v1 --strict
git diff --cached --check
```

## Results and limitations

The checks ran in separate groups. A combined browser run and the first ARM64 comparison run received SIGTERM. Browser reruns covered the full suite in two groups. The final UI adjustment removed an inherited indentation rule that narrowed deep trees. The Docker proof preceded that layout adjustment.

- Module verification, formatting, vet, TypeScript, both Linux builds and strict OpenSpec validation passed. The native run passed 26 Go race tests with no test skips, nine packaged Python suites and two React tests.
- All 28 Chromium tests passed, with 12 comparison journeys and 16 existing journeys split equally across 1280 × 820 and 375 × 812 viewports. Both Docker browser runs passed. The 32 inspected states had no serious or critical axe violations or horizontal overflow. Browser audits found no unexpected failed requests, console errors or uncaught exceptions.
- Manual review covered the light report, dark folder tree, matching and modified evidence together, snapshot selection and narrow screens. A regression test expands ten folder levels and checks that the file label still has room to wrap.
- All six ARM64 suites passed under QEMU. The comparison rerun completed all 40 randomized directions and the pagination check during ingestion.
- Both Linux archives extracted to executables byte-identical to their builds and reported M9 with inventory format 1.

The runs used generated fixtures, Chromium with emulated touch and QEMU. No personal storage, live provider, physical ARM64 board or 40 TB dataset was involved. Scale and additional browser coverage remain part of M10.
