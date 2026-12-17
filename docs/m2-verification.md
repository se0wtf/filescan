# M2 verification

M2 covers the filesystem scanner in [tasks 2.1–2.3](../openspec/changes/filescan-v1/tasks.md). All inputs came from generated files, disposable local catalogs and isolated Docker volumes. See the [scan guide](../README.md#scan-a-filesystem) for defaults, scope and output.

| Check | Observations |
|---|---|
| A1 · Read-only access | The Go tests traced file operations with `strace` during full and quick scans. No source mutation attempts were observed. Inotify detected a deliberate control write and no scanner mutations or reads of the linked outside file. The packaged CLI preserved the fixture manifest, including metadata and link targets. |
| A1 · Output placement | Tests reject nested and symlinked catalog destinations, backup and restore destinations under a registered root, and redirected manifest output inside the active or another registered library. Restore checks the backup's library roots before creating the destination lock. |
| A2 · Identity | SQLite schema 2 retained an M1 retention value through upgrade. CLI restarts preserved UUID, type and filters. Overlapping paths and a replaced root failed. Docker mounted one volume at two paths and required the original UUID to confirm the new path. |
| A2 · Scope | Exact path sets cover hidden and excluded trees, duplicate names, hard links, Unicode, spaces, newlines, raw path bytes, broken and looping symlinks, FIFO and empty files. Denied files and directories yielded distinct retryable errors and exit 4. An inaccessible root failed. An exclusion was reported explicitly on a subsequent scan. |
| A3 · Hashing | BLAKE3-256 and MD5 matched independent Python blake3 1.0.12 and hashlib vectors for 0, 262143, 262144, 262145 and 16777217 bytes. The scanner uses one 256 KiB read buffer. Inotify saw one content open and close for an attached file and zero for the network default. |
| A3 · Evidence | Quick output after a full scan had zero bytes read and no current digest or verification time. The prior manifest still held its original evidence. Full verification distinguished equal-length edits with restored mtime. Replacing a file between reads with the same size and mtime failed verification. |
| Docker | Non-root tests checked all 11 generated files on three read-only mounts, matched per-path MD5 values against BusyBox, checked quick output, and verified independent SHA-256 expectations before and after scanning. The tests repeated after backup, restore and restart. |

## Reproduce

Run as a non-root user on Linux with procfs and `strace` available. The syscall test skips if the executable is absent. The native run passed 15 Go tests with the race detector and zero skips, one React test and both desktop and mobile Playwright cases. Go formatting, vet, TypeScript, Prettier, native installation and scanner checks passed. The frontend build reported non-fatal lucide-react directive warnings.

```sh
make setup
(cd web && npx playwright install chromium)
make check arm64
python3 tests/install.py "$(command -v qemu-aarch64-static)" ./bin/filescan-arm64
python3 tests/scan.py "$(command -v qemu-aarch64-static)" ./bin/filescan-arm64
```

The ARM64 checks use QEMU user-mode emulation. The scanner falls back to the kernel mount ID from `/proc/self/fdinfo` when `statx` omits it. Physical ARM hardware, removable drives and actual network filesystems were outside this test run.

## Boundaries

These results cover the M2 portions of A1–A3. The scanner emits observations and exclusions without inferring deletions. M3 adds retained views, hash reuse, unexpected-change reporting, pinning, pause and recovery. M4 adds portable files and delivery. A live filesystem can change during traversal. A successful scan describes observed entries within its scope.
