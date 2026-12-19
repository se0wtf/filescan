# M12 Verification

## Environment

- OS: Linux (implementation and test host), x86_64
- Go: 1.26.12
- Cross-compile target: darwin/arm64 (verified Mach-O arm64 output)
- Native macOS testing: CI job on the `macos-15` arm64 runner (implemented this
  session; has not executed yet — no Apple Silicon hardware on this host)
- Docker: available (release-test passed)
- Playwright: chromium cached (28 e2e tests passed)

## Completed This Session

### A5/A6: Link command hardening (cmd/filescan/linking.go, internal/catalog/linking.go)

- [x] `performLink` now preflights the local side **before any remote
      authorization** via the new `Store.PreflightLink`: unfinished jobs on the
      library being replaced, overlapping active roots and conflicting target
      bindings refuse the link before the remote is asked to change anything.
      `LinkLibrary` re-runs the same checks atomically inside the commit
      transaction (shared `preflightLink` helper).
- [x] The confirmation display shows the **prior association** (the local
      library that will be archived, with the note that its history and pending
      uploads stay under that ID) and **additional local filters** (global
      config exclusions applied on top of the inherited ones).
- [x] The root is **re-inspected before remote authorization and again before
      the local commit** (`verifyRoot`); a changed root or mount refuses the
      link. A remote authorization alone never publishes or redirects a scan.
- [x] **Explicit confirmation in every mode**: interactive runs prompt for
      `link`; non-terminal runs without `--yes` are refused with an actionable
      error instead of proceeding silently.
- [x] `runLink` protects **output paths and streams** (`checkStreams`) against
      the source root and the catalog.
- [x] **Pagination beyond 256** for explicit `--library` selection
      (`findRemoteLibrary` pages until found or exhausted) and for
      `libraries --remote`; the interactive duplicate lookup stays **bounded**
      to two pages.
- [x] **Proper Unicode case folding** (`cases.Fold`, not `strings.ToLower`) in
      `normalizeName`, after NFC and trimming; covered by `TestNormalizeName`
      (sharp s → ss, final sigma, composed accents).
- [x] The A5 scan-time link path clears the requested name/kind after linking
      so they cannot conflict with the linked registration.
- [x] Help text documents the confirmation requirement and the
      `--include-hidden=false` opt-out.

### A5: Interactive PTY tests (tests/linking_pty.py, stdlib pty only)

- [x] Duplicate-name warning on a real PTY: **cancel** leaves no registration,
      **create** registers separately, entering a candidate ID **links** and the
      scan then runs under the linked library.
- [x] Case-folded matching verified end-to-end (`straße` matches remote
      `STRASSE` via ß → ss folding).
- [x] `link` command on a PTY: cancellation leaves both catalogs unchanged;
      non-terminal runs without `--yes` are refused; explicit confirmation
      succeeds and displays the inherited hidden policy and local filters.
- [x] **Hidden opt-out**: after linking a scope with `include_hidden=true`,
      default scans include hidden files and `--include-hidden=false` excludes
      them again.
- [x] **Endpoint binding**: the root authorization exists only on the
      confirmed NAS connection — the same inventory is accepted on the linked
      server and rejected on a second server holding the same library.

### A7: Unicode comparison collisions (internal/comparison/engine.go, copies.go)

- [x] `normCount` no longer counts rows across the side. Ambiguity is now
      evaluated as **distinct raw spellings per snapshot** on either side:
      repeated copies of one spelling across libraries/snapshots no longer look
      like a collision, while two spellings in one snapshot do.
- [x] **Source-side collisions** are detected: a normalized match is refused
      when the entry's own snapshot holds another spelling of the same key, so
      one target entry cannot satisfy two source observations.
- [x] `copies.go` edges gained an **NFC fallback branch** (raw edges always take
      precedence) guarded by `noRawMatch`, the per-snapshot target collision
      check and a **side-wide source collision** check that makes it impossible
      for one target unit to satisfy two source units in independent path
      groups (the `paired` uniqueness constraint is never violated).
- [x] Tests (`internal/comparison/nfc_collision_test.go`): collisions in both
      directions (target-side, source-side, raw match preferred inside a
      collision), repeated copies across libraries, copy/exact pairing across
      spellings with capacity ordering and the one-target-one-source guard,
      folder pagination with raw display bytes, probable matches on normalized
      names, and raw preference over normalized matches. Verified non-vacuous
      against the pre-fix engine and edges.
- [x] Folder rollups intentionally keep **raw byte groups** (distinct
      observations are never merged); pagination stability and raw spelling
      preservation are tested.

### CI and Darwin filesystem identity (tests/macos_apfs.py, tests/exchange.py, workflow)

- [x] Runner moved from `macos-14` (Intel, retired) to **`macos-15` (arm64)**.
- [x] `tests/macos_apfs.py` builds synthetic **APFS** and **case-sensitive
      APFS** images with `hdiutil`, mounts them read-only, and verifies:
      manifest stability across scans (no source mutation), quick mode with
      zero content reads, full-mode digests matching an independently computed
      manifest, resource forks/xattrs excluded from digests, symlinks never
      followed (internal, loop and escaping links), **stable volume identity
      across remount** (same library ID on a read-only re-attach), a symlinked
      root path resolving to the same registration, firmlinked `/tmp` scans, a
      UDRO read-only image, case variants coexisting on the case-sensitive
      image, and the **unpacked release archive** running from a clean home.
      It produces `bin/exchange/` (inventory + independent manifest).
- [x] `tests/exchange.py` + new `test-exchange-linux` job: the Darwin artifact
      is downloaded on Ubuntu, imported into a Linux receiver via the CLI, and
      asserted to match the independent manifest (paths, sizes, data-fork
      digests, raw unicode names, no symlink leakage). The receiver flow was
      verified locally with a simulated artifact; the Darwin side runs on CI.
- [x] `internal/library/root_darwin.go` `mountPath` rewritten as a
      **device-boundary walk-up**: the filesystem root is the highest ancestor
      on the same device. This fixes the unclean `/.' relative root when
      scanning `/` and the firmlink failure for `/private/tmp` (the old
      getfsstat walk could not prefix firmlinked access paths and errored).
- [x] `internal/library/root_darwin_test.go` (runs on the CI runner): clean
      `/` relative root, firmlink path inspection with symlink/resolved
      identity equality, re-inspection stability, symlinked root resolution.

### Upgrade and recovery from a real M11 backup (tests/upgrade.py)

- [x] Builds the **M11 binary from `git archive 2943263`** into a temporary
      directory (no worktree), creates a synthetic M11 world with the M11 CLI
      only (imported library on the receiver, pinned snapshot, queued offline
      delivery on the client), and backs up both catalogs with the M11 CLI
      (verified schema v6).
- [x] Restores both backups with the **M12 CLI `restore`** (never copyfile),
      verifies migration to schema v8 on first open, and revalidates: histories,
      pins, queued deliveries (byte-for-byte unchanged inventory, chronological
      ingestion, one receipt per scan), linking on the upgraded catalogs,
      ordinary legacy inventory ingestion, **rejection of an unregistered
      replacement root** (HTTP 409; the unmodified inventory is accepted), and
      protected outputs (no diagnostic written inside the source).
- [x] `tests/linking.py` recovery section now restores via the CLI instead of
      `shutil.copyfile`.

## Verification Results (this session, Linux host)

```sh
# Static checks
gofmt -l cmd internal web/embed.go    # clean
go vet ./...                           # clean
GOOS=darwin GOARCH=arm64 go vet ./...  # clean
make lint                              # pass (incl. web tsc/prettier)

# Builds
go build ./...                         # OK
GOOS=darwin GOARCH=arm64 go build ./... # OK (Mach-O arm64 verified with file(1))
make package                           # OK (Linux amd64/arm64 + Darwin arm64)

# Go tests (race detector)
go test -race -count=1 ./...          # all 10 packages pass

# Python integration tests (all against the freshly built binary)
tests/install.py                       # PASS
tests/cli.py                           # PASS
tests/scan.py                          # PASS
tests/history.py                       # PASS
tests/transfer.py                      # PASS
tests/linking.py                       # PASS (CLI restore recovery)
tests/linking_pty.py                   # PASS (new, stdlib pty)
tests/upgrade.py                       # PASS (new, real M11 build + backup)
tests/delivery.py                      # PASS
tests/comparison.py                    # PASS
tests/exploration.py                   # PASS
tests/s3.py                            # PASS
tests/history_storage.py               # PASS

# Web tests
npm --prefix web test                  # 2 passed
make e2e                               # 28 Playwright tests passed

# Packaging
make release-test                      # PASS (Docker Compose install/recreation/recovery)
```

## Remaining Limitations

1. **Native macOS execution is still pending.** The CI job (`macos-15` arm64)
   now builds natively, runs the Go tests including the new Darwin library
   tests, exercises synthetic APFS images, remounts, firmlinks and the
   unpacked archive, and feeds the Linux exchange job — but it has not executed
   in this session (no Apple Silicon hardware here). Cross-compilation alone
   cannot qualify a native release; the CI run must pass first. The remount
   identity assertion additionally depends on APFS fsid stability, which only
   the runner can confirm.
2. **HFS+, exFAT, SMB and NFS native fixtures are not yet in CI.** The APFS
   script covers APFS and case-sensitive APFS only; the other filesystems
   remain covered by design and Linux-side tests, not by native runs.
3. **Folder rollups keep raw byte groups by design.** Canonically equivalent
   directory spellings appear as separate groups (distinct observations are
   never merged); this is intentional per the design, not a gap.
4. **`tests/macos_apfs.py` and `tests/exchange.py` are CI-only scripts.** They
   are invoked from the workflow, not from `make test` (the former exits 77
   off Darwin; the latter needs the Darwin artifact).
