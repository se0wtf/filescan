# M4 verification

[Tasks 4.1–4.4](../openspec/changes/filescan-v1/tasks.md) build on M3 commit `d7c8c37`. The [CLI guide](../README.md#send-inventories-to-the-nas) covers connection, offline operation, retries and exit codes. Tests use synthetic files, disposable credentials and real SQLite catalogs.

## Results

| Case | Observed behavior |
|---|---|
| A1 · Read-only operation | A separate non-root CLI container scanned two read-only drive mounts. The server had no access to those drives. The first inventory stayed offline and both received receipts after the second scan. All 11 fixture checksums passed again. The scanner syscall trace, source mutation controls, backup, restore and service restart passed. |
| A4 · Interruption | An interrupted offline scan exited 130. Resume kept the saved output directory and made no request despite live connectivity. The earlier checkpoint and cancellation cases also passed. |
| A5 · Portable inventory | A copied inventory opened in SQLite immutable mode without sidecars. It passed integrity checking and carried the completion marker, format version and original digest. The generated source payload was absent. The second offline scan read zero content bytes and left both pending files intact across different directories. |
| A5 · Automatic batch | Two drives were disconnected after separate offline scans. Connectivity returned during a third scan. All three finalized files existed before the first upload request. The proxy rejected one older scan and the CLI reported two accepted and one pending, with exit 3. The next batch contained only the retry and fourth scan. Four distinct server snapshots remained with no pending uploads. |
| A5 · Interrupted upload | The proxy dropped the connection halfway through the second 1 MiB chunk. No snapshot was visible. The next process resumed at byte 1,048,576 with the source disconnected. A separate test reopened the server catalog and recovered a 1,024-byte partial upload. |
| A5 · Lost acknowledgement | After the server committed, the proxy dropped the receipt. An explicit retry recovered it without sending another chunk. Reusing an accepted ID for a different file returned HTTP 409. Pruning history and submitting an expired scan again did not restore it. |
| A5 · Late observations | Three scans arrived newest first, including changed content and a reused proof. The pinned newest snapshot kept its capture time, digest and position. Both older views reconstructed correctly. A duplicate upload created no extra snapshot. |
| A5 · Rejections | Tests bypassed client validation with a future version, incomplete manifest, wrong totals, missing proof, invalid path, extra JSON field, extra table and trigger. No snapshot was published. A corrected upload succeeded. Wrong offsets, premature completion, damaged bytes and unauthorized requests were rejected. A combined file error and authentication failure returned 3 with both outcomes visible. |
| A9 · Credentials and settings | The CLI accepted a generated secret through a hidden terminal prompt and the environment. Echo recovered after interruption. Insecure connection permissions failed. File permissions, XDG defaults, flag and environment precedence, JSON progress, quiet output and retry commands passed. No generated token appeared in the inspected output, inventories or server backup. |

## Reproduce

Run as a non-root Linux user with the [build and test dependencies](../README.md#build-locally), including strace and QEMU user-mode ARM64 emulation.

```sh
make check arm64
python3 tests/install.py "$(command -v qemu-aarch64-static)" ./bin/filescan-arm64
python3 tests/scan.py "$(command -v qemu-aarch64-static)" ./bin/filescan-arm64
python3 -B tests/transfer.py "$(command -v qemu-aarch64-static)" ./bin/filescan-arm64
openspec validate filescan-v1 --strict
```

The native run passed lint, 20 Go tests with the race detector and zero skips, six Python suites, one React test, two Chromium journeys and Docker Compose. The ARM64 binary passed the installation, scanner and inventory transfer suites under QEMU. Both packaged Linux archives matched their tested executables byte for byte.

## Boundaries

- Each local scan produces a full portable copy. Acknowledged files remain on disk until the operator removes them. The server keeps differential history. Late arrival can require rebuilding the retained history for that library in one transaction.
- M4 limits an inventory to 256 GiB and individual SQLite values to 2 MiB on import. The server accepts one ingestion request at a time and allows 30 minutes for completion. An interrupted transfer retains its partial file for retry. No automatic cleanup of abandoned transfers is included.
- Verification used loopback HTTP, an isolated Docker network and emulation. No physical ARM device, personal NAS, real VPN or 40 TB dataset was used. Full-scale performance remains unmeasured. Browser import belongs to task 8.2.
