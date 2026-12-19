# M11 CLI verification

The [approved change](../openspec/changes/cli-usability/proposal.md) builds on merged M10 (`f57c753`). The catalog schema and inventory format are unchanged. Tests used generated data on Linux AMD64 with Go 1.26.12, Node 24.24.0 and Docker 29.10.2.

## Terminal and scanner checks

- [CLI integration tests](../tests/cli.py) exercise the four help forms on all 22 commands, top-level aliases, missing arguments, local ID recovery, an incorrect mount and reuse of a generated ID. Help, listing and a fresh benchmark leave an empty home free of catalog state.
- Startup checks verify the token file path, permissions, restart stability and hidden prompt. Generated sentinels stay out of captured output at debug, info, warn and error levels. Tests also cover flag, environment and TOML priority, quiet output, JSON counters and stderr redirected into a source.
- Linux inotify counted two directory opens and eight content opens for an interactive first scan of eight regular files. The unchanged rescan took one walk and zero content opens. Changing hidden-file scope in quick mode took two walks with zero content opens. Quiet, JSON, piped and opted-out scans each took one walk. Tests also cover incomplete discovery and interactive resume.
- In an additional manual check, SIGINT during discovery of 5,000 generated files returned 130 and left zero staged entries, versions, proofs and snapshots. A rate-limited 8 MB file showed an ETA during the first file on an 80-column terminal. Its path, size, BLAKE3 and MD5 matched a full scan with estimates disabled.
- [Clock and formatting tests](../cmd/filescan/progress_test.go) cover decimal scaling, 6.30 GB and 157.4 MB/s, the rolling window, stalls, overruns, advisory percentages and the 5% worker selection rule.
- The [benchmark tests](../internal/scanner/benchmark_test.go) exercise ascending and descending trials, exclusion rules, cancellation, insufficient samples and the 256-file limit. [Sparse-file tests](../internal/scanner/hash_test.go) verify the 64 MB prefix and 512 MB sample caps and reject changed files. The read-only Docker fixture runs a benchmark before connecting or creating any catalog.

## Regression results

| Check | Result |
|---|---|
| Go formatting, vet, web formatting and type checking | Passed |
| Go race suite | All 10 packages with tests passed |
| Native integration | All 10 Python scripts passed |
| Vitest | 2 passed |
| Chromium | 14 desktop and 14 mobile tests passed |
| Docker | S3 audit, read-only fixtures, remount, offline catch-up and source manifest passed. Both browser checks passed before and after recovery. |
| Packaging | Both Linux archives built. Native Compose installation, recreation and recovery passed. |
| ARM64 with QEMU | Native binary installation and scan scripts passed. Packaged image scan and HTTP search passed. |
| OpenSpec | Both changes validated in strict mode |

The first Docker run checked for an absent catalog after connecting the client. The fixture now runs the benchmark before connection. The repeat passed and confirmed the benchmark created no catalog.

## Reproduction

Run from the feature checkout with Docker access, Chromium for Playwright and static AArch64 QEMU available on PATH.

```sh
make setup
make check release-test
python3 tests/install.py "$(command -v qemu-aarch64-static)" ./bin/filescan-arm64
python3 tests/scan.py "$(command -v qemu-aarch64-static)" ./bin/filescan-arm64
sh tests/arm-image.sh
openspec validate cli-usability --strict
```

## Interpretation and limits

A usage error such as a missing operand or malformed flag returns 2. Existing scan validation and safety refusals, including an out-of-range worker count, invalid mode or mismatched drive, retain their earlier exit code 1. This preserves existing integration contracts where the general invalid-input wording in [acceptance 1](../openspec/changes/cli-usability/acceptance.md) overlaps with exit-code compatibility.

No physical USB4 or APFS-FUSE drive, personal library or cloud provider was used. The benchmark measures bounded sample reads with the operating system cache intact. It cannot establish the best worker count for a particular enclosure. Estimates exclude discovery, finalization and delivery. The browser regression suite uses Chromium. Hosted CI and deployment are outside this local verification.
