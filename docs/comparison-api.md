# Compare inventories

Use the server on a trusted network. The comparison API reads catalog metadata, including private filenames, with the same access policy as the overview. The ingest token is only for uploading inventories. A comparison never opens a library root to read files.

## Start with the missing files

Pick the source and target libraries. Use the `library.id` and `scan_id` from JSON scan output or `filescan history LIBRARY_ID`. All selected inventories need to be on the server. They can come from disconnected drives.

This example checks two drives against the latest NAS snapshot. Replace the three library IDs with your own.

```sh
api=http://127.0.0.1:8080/api/v1/comparisons
curl -fsS "$api" -H 'Content-Type: application/json' -d '{
  "source": [{"library_id":"DRIVE_A"}, {"library_id":"DRIVE_B"}],
  "target": [{"library_id":"NAS"}],
  "mode": "content"
}'
```

The server returns HTTP 202 and a job `id`. Set `job` to that value. Poll the first URL until `state` is `complete`, then read the result pages.

```sh
job=JOB_ID
curl -fsS "$api/$job"
curl -fsS "$api/$job/results"
curl -fsS "$api/$job/results?view=folders"
curl -fsS "$api/$job/results?finding=modified"
curl -fsS "$api/$job/results?finding=extra"
curl -fsS "$api/$job/results?mode=copy&limit=50"
curl -fsS "$api/$job?reverse=true&mode=exact"
```

Omit `snapshot_id` or specify `"latest"` with a library ID for the latest completed observation. To pick an earlier snapshot, use `{"snapshot_id":"SCAN_ID"}`. If both IDs are supplied, they must agree. Each side requires at least one selection and permits one observation per library. A snapshot shared between sides returns HTTP 400. Comparing two dates of one library is supported.

The two selections are fixed together when the server accepts the job. A new scan, pruning or late delivery cannot change a page or the reverse comparison. The response includes both sets of resolved snapshots, their scope, dates, exclusions and totals. During computation, `state` and `outcome` are `pending`. The `processed` count tracks extracted observations and `phase` reports reading, indexing, matching, assigning or summarizing. Result requests during this period return the pending status.

## Restrict a comparison before matching

Each source or target choice can include `folders`. For example, to check two trees against one destination, post the following request.

```json
{
  "source": [{"library_id":"DRIVE_A","folders":["Photos","Videos"]}],
  "target": [{"library_id":"NAS","folders":["Backup"]}],
  "mode": "exact"
}
```

Omit `folders` for the whole library. Use snapshot-relative directory names without leading or trailing slashes. For a non-UTF-8 path, use an object containing `path_bytes` from the directory listing in place of a string. Null, empty lists, invalid paths and missing roots are rejected. An ancestor includes all descendants once. The same snapshot remains invalid across sides even with disjoint folders.

Each selected tree contributes paths relative to its own root. Selections combine without positional pairing. The original paths remain available for display and result filters. The completed response reports canonical `folders` and `selected_totals` alongside original scan `totals` for restricted choices. No file contents are read during comparison. The result query parameter `folder` filters already computed findings and cannot change the matching scope.

## Understand coverage

Every run computes both directions. Pass `reverse=true` to exchange the two fixed selections and `mode=content`, `copy` or `exact` to override the initial mode on a status or results request. These options apply to that request only.

| Mode | Requirement |
|---|---|
| `content` (default) | One verified instance anywhere across the combined target for each distinct source content. |
| `copy` | Enough independent verified target copies for each source content. Paths sharing a known filesystem and inode count as one copy of that content. Exact paths get first choice. |
| `exact` | The required copies must also occupy the expected relative paths, including filenames. Additional target entries appear as extras and do not fail this direction. |

`outcome` is `verified` when every requirement is proved, `incomplete` when a confirmed gap exists, `inconclusive` when unresolved evidence prevents a decision, or `empty` when the source has nothing eligible. A confirmed gap takes precedence over uncertainty. Check both kinds of findings even when the outcome is incomplete.

- `summary.contents` counts distinct source BLAKE3 digests with consistent lengths. Each contributes its size once. `summary.verified` counts the subset with the same digest and length on the target. `count_percent` and `byte_percent` use these two denominators in every mode. A zero denominator yields JSON `null`.
- For two copies of a 1 MiB photo and a single 9 MiB video, one matching photo covers 1 of 2 contents and 1 of 10 MiB. That gives 50% by count and 10% by bytes. Copy mode also reports the second photo copy short.
- `unhashed` reports source entries outside those ratios. A verified hashed subset can coexist with an inconclusive overall result. `missing` in the summary counts confirmed absent **distinct contents**. `missing_files` and filtered file and folder totals count **paths**, including repeat occurrences. Overlapping findings never add another entry to a denominator.
- `copies` counts known source instances with primary evidence. `copy_short` includes all confirmed deficits, including copies of absent content. `exact_short` reports unmet path requirements. `copy_unknown` and `exact_unknown` flag unresolved requirements. The top-level `extra` uses the selected mode in the opposite direction.

## Investigate a finding

The default page combines confirmed missing files and `missing_path_unknown` (“Missing path, content unknown”). The latter never increases confirmed missing totals. A same-size unhashed candidate under a different name can leave content unresolved. A target read error can also prevent a definitive absence claim. Scope exclusions delimit what the scan observed.

Each row has a numeric job-local `id`, a library and snapshot ID, the original scan record and independent findings. For example, a modified path can have its original bytes verified elsewhere. Inspect `GET /api/v1/comparisons/{id}/candidates?entry=ROW_ID` for the actual paths, digests, verification dates and reuse labels. Candidate matches are evidence, and several source rows may point to the same candidate. Copy assignment uses each physical instance at most once.

| Candidate evidence | Interpretation |
|---|---|
| `blake3` | Verified at equal size. The path can be exact or relocated. |
| `md5_size` | Reliable whole-file MD5 and size agree without a stronger contradiction. Checksum evidence never increases verified coverage. |
| `path_size`, `filename_size` | Probable match with no comparable digest. All qualifying candidates are available, with relative paths ranked before basenames. |
| `modified` | The expected path contains different bytes according to size or the strongest comparable digest. |

### Page controls

- `finding` accepts `all`, `missing`, `missing_path_unknown`, `unverified`, `modified`, `exact`, `relocated`, `duplicate`, `checksum`, `probable`, `ambiguous`, `copy_short`, `copy_unknown`, `exact_short`, `exact_unknown` or `extra`. Use `error` or `excluded` to inspect scan records on both sides. Set `probable=false` to suppress probable labels and candidates while keeping uncertainty visible.
- Filter by `library_id`, `extension` including the dot or `folder` as a root-relative directory. Use URL-encoded base64 `folder_bytes` for non-UTF-8 paths. Sort by `path` (default), `size` descending or `library`. File pages also support `sort=directory` and `sort=extension`. Both group across the entire selection before pagination.
- `view=files` returns the filtered subtree. `view=folders` groups the same files by library and immediate subfolder. A row with `direct=true` represents files directly in the requested directory. Expand a subfolder by passing its path as `folder`. Include its `library_id` to avoid combining drives. For the direct group, request `view=files&direct=true` with the same folder and library filters to omit deeper descendants. Folder coverage includes all hashed files in that folder's scope before the finding filter. Each folder deduplicates content independently.
- File, folder and candidate pages accept `limit` from 1 to 200, default 100. Keep the same query and append `cursor` with the returned `next` value until it disappears. `total` covers the entire filtered selection, including pages yet to be read.

## Temporary storage

The server runs up to two comparisons concurrently and keeps up to 16 jobs in total. Additional requests receive HTTP 503 at capacity. Completed jobs expire after 30 minutes or on service shutdown. Use `DELETE /api/v1/comparisons/{id}` to discard a completed job sooner. This only removes temporary results.

Allow local disk space beside the catalog for each comparison's private SQLite working file, including its selected metadata and indexes. The service releases its catalog read transaction after extraction. An abrupt process kill can leave an orphaned `.comparison-*` file. No comparison is reopened on restart.

## Hide paths after matching

Both `results` and `candidates` accept the [hide query parameter](exploration-api.md#hide-paths-when-inspecting-duplicates). Each rule applies to its library's original paths in either direction. Filtered page totals and folder summaries reflect visible rows. Job totals, evidence classification and coverage remain unchanged. Candidate pages include a positive `hidden` count when rules remove matches, even if no items remain. Changing rules invalidates cursors and reuses the same job.
