# Design

## Context

On a synthetic eight-byte file, M10 rejected a new UUID, accepted the same scan without the UUID and read zero file bytes in quick mode. A subsequent default external scan read eight bytes. `scan --help` tried to inspect a path named --help. Top-level `-help` returned an argument error.

## Goals / Non-Goals

Users should be able to scan, identify a library and connect a laptop using terminal help alone. Token rotation, remote library lookup and changing library identity are outside this change.

## Decisions

Handle help before opening any catalog or inspecting paths. Use one command description per command for targeted usage errors and help. Keep the top level short. Lead with the shortest valid invocation. The following excerpt shows the proposed format.

```text
filescan scan PATH [options]

Required
  PATH            Directory to inventory. FileScan never writes to it.

Optional
  --no-estimate   Skip discovery and time estimates
  --name NAME     New library name. Defaults to the directory name.
  --type TYPE     local (default), external or network
  --library ID    Confirm an existing local library after a remount.
                  Omit on first scan. FileScan generates the ID.
  --mode MODE     incremental hashes new or changed files (local/external default)
                  quick reads metadata only (network default)
                  full hashes every eligible file
```

This excerpt illustrates wording. Full help must cover every applicable option. Show `filescan libraries` for local IDs, names, storage types, roots and last scan dates. Distinguish library and scan IDs. Resolve IDs against the active local catalog. Unknown ID guidance should say to omit the option only for a new library and check the catalog for an existing one. For a known ID with different storage, advise verifying the mount. Never fall back to creating another library. Preserve existing explicit remount confirmation.

Use github.com/rs/zerolog for operational events on stderr. Default to info, human-readable on a terminal and structured JSON when redirected. Support debug, info, warn and error through --log-level, FILESCAN_LOG_LEVEL and TOML log_level in descending precedence. Keep human-facing usage errors readable and preserve machine stdout, server listening line, quiet mode and exit codes. Emit operation, status, duration and aggregate counts when relevant. Avoid per-file logs. Use an allowlist of fields. Never log raw arguments, environments, headers, signed URLs or secrets. Check safe output destinations before logging.

After successful token initialization report the resolved token path and the hidden-prompt connect command. Preserve the existing owner-only file and omit its value everywhere, including debug. No automatic token printing or token display command.

Use decimal units (B, kB, MB, GB, TB, PB, EB) for interactive scan and resume progress and completion. Choose the unit independently for totals and speed. Use whole bytes, two decimals for larger totals and one for larger rates. Label speed as the average since this run started. Keep the existing update cadence, quiet behavior, numeric JSON fields and --rate input in bytes per second.

## Risks / Trade-offs

Redirected stderr may be parsed by scripts. Document the change. A local listing can disclose paths, so keep it explicitly requested and protect output destinations. The proposed listing and logging defaults need owner approval.

## Long scans

**Q91 · Owner chose option C.** Use the last suitable snapshot if available. Otherwise count eligible files and bytes first. Allow an immediate start with `--no-estimate`.

The following details are proposed for approval. Limit automatic estimation to interactive CLI scan and resume. Preserve the existing single traversal for quiet, JSON and redirected output. No extra server or S3 work.

1. Resolve the local library and effective selection first. An error-free completed snapshot for the same library, root identity, hidden-file policy and effective exclusions supplies approximate totals. Changes in worker count or rate do not invalidate them. Label the source as the previous snapshot and show its date.
2. With no suitable baseline, show **Discovering** with live file and byte counts. Stream metadata through the scanner's scope and safety checks, retaining aggregate counters only. Never read file contents, stage entries, save proofs, publish snapshots or upload during discovery. Support cancellation. A partial count cannot establish completeness. The real scan revalidates the root and entries and owns all errors and empty-root confirmation.
3. During **Scanning**, refresh one terminal display each second with files, errors, bytes read, recent and average rates, elapsed time and, when reliable, approximate percent and remaining time. Keep a compact form on narrow screens. Show counts and rates without estimates when disabled.
4. For full scans and first scans that hash every file, estimate from remaining bytes and recent throughput. Count partial reads of large files. For quick scans, incremental rescans and resumes with unknown reuse, use completed files and recent files per second. A snapshot's logical bytes are a poor estimate of bytes left to hash. Display the basis and count reused entries once. Restart rate measurement on resume.
5. Use a proposed 30-second rolling window after five seconds of observations. Avoid division by zero. During stalls, incomplete discovery or unexpectedly changed totals, suppress unreliable predictions and keep reporting actual work. Never declare completion based on estimates. Distinguish finalizing and uploading from scan time.

Example of a compact display during a full scan:

```text
BigSpeedy · full · 4 workers · estimated from previous snapshot
40% · 57,238 / ~142,382 files · 1.14 / ~2.84 TB read · 0 errors
92.4 MB/s recent · 90.7 MB/s avg · elapsed 3h 29m · ~5h 07m left
```

Discovery costs an extra directory walk on a first scan, including on slow mounts. `--no-estimate` skips that cost. Prior totals can become stale. All estimates are advisory.

## Worker benchmark

**Q92 · Owner wants a read-only way to choose the worker count.** Proposed syntax is `filescan benchmark PATH` to match other subcommands. The benchmark runs only when explicitly requested. It must never start a real scan or change worker defaults.

- Sample regular files on a mounted path using the same exclusions, hidden-file rules, stable-file checks, source and stream protections as scanning. Use the local library's scope when registered. Exclude S3. Explain that this command reads file contents even where normal network scans default to quick mode.
- Proposed budget per trial is up to 256 files and 512 MB in total. Limit bytes per file to 64 MB. Reuse identical byte ranges across trials, distribute work by file and stream through bounded buffers. Expose actual sampled files and bytes, elapsed time and throughput. No file contents, names or digest values in results.
- Compare 1, 2, 4 and 8 workers using the real combined BLAKE3 and MD5 read path. Run twice in opposite orders to reduce order bias. Report both trials. Recommend the smallest count within 5% of the best aggregate throughput across comparable trials, with an example `--workers` invocation. Skip counts exceeding the number of usable files and withhold a recommendation if samples change, reads fail or fewer than two counts can be compared.
- Disclose cache effects and the distinction between sample throughput and end-to-end scan time. Never flush the OS cache, write test files, create a catalog, update checkpoints, enqueue inventories, upload or persist a recommendation. Protect cancellation and errors like a normal scan. Keep separate per-algorithm diagnostics and automatic tuning outside this draft.
