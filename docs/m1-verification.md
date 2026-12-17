# M1 verification

The owner approved the [V1 package](../openspec/changes/filescan-v1/proposal.md) at revision `021670c` on 2026-12-17. M1 implements foundation tasks 1.1–1.5. All test state came from generated data in disposable directories or volumes.

| Check | Evidence |
|---|---|
| Build and lint | `make setup check arm64` built embedded Linux binaries. Go formatting, vet, TypeScript and Prettier passed. Vite reported non-fatal “use client” directive warnings from lucide-react. |
| Go | Seven tests across four packages passed with the race detector. Coverage includes layered settings, token persistence and redaction, cross-origin rejection, recovery, protected roots, reserved filenames and synthetic SQL counts. |
| Install | `python3 tests/install.py` passed on AMD64 and under QEMU user-mode ARM64 emulation. Checks start a real binary with no Node on PATH, change a setting, restart with a locked override, snapshot a running catalog, reject an incompatible schema, restore to a fresh path and verify the saved value. |
| Browser | One React component test and two Chromium Playwright journeys passed. Inspected desktop and mobile layouts in light and dark themes. Checks include keyboard submit, refresh, saved preferences, overflow, network failures, console errors and serious or critical axe violations. |
| Docker | Non-root Compose services used an internal network and disposable volumes. Eleven generated files matched independent SHA-256 expectations before and after backup, restore and restart. Deliberate modification in an isolated control copy was detected. Only the NAS fixture is mounted into the server, read-only. |
| SQL scale | [Ten-million-entry benchmark](benchmark-m1.md) passed known counts with idle and concurrent reads. The test binary uses the same SQLite driver as the application. |

## Boundaries

These checks establish installation behavior. M1 does not scan or ingest files. The Docker control test proves the fixture verifier detects a changed file. Scanner write-attempt instrumentation and the end-to-end migration comparison remain later milestones. The installation tests exercise the settings schema available today. Library history recovery, token authentication for uploads, real ARM hardware, Firefox and Safari need later verification.
