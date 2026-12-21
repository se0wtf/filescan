# Find a file and explore a snapshot

The server answers from its catalog, even after the drive leaves. Keep the service on a trusted network. Anyone who can reach these endpoints can see filenames and manage catalog records. The ingest token protects uploads. Never put it in search URLs.

## Recover a filename

Search for a filename fragment in the latest completed snapshot of each library. Repeat with history to include files that disappeared.

```sh
api=http://127.0.0.1:8080/api/v1
curl -fsSG "$api/search" --data-urlencode 'q=toto.txt'
curl -fsSG "$api/search" --data-urlencode 'q=toto.txt' --data 'presence=history'
```

Look at the returned `library_name`, `path`, `snapshot_id` and `last_seen`. A history search returns one row per library and exact path, using the latest **matching** retained observation. An older version can match a hash even if the same path now contains different data. `current` says whether the result comes from the latest snapshot. An older result alone does not establish deletion. Check the recorded changes, exclusions and scan errors.

`captured_at` is the scan start. As in the CLI snapshot view, `first_seen` and `last_seen` use scan completion times. `first_seen` tracks uninterrupted observation of the path. File modification and verification dates are separate.

Follow `history` and, when available, `copies` relative to `$api/`. The copies link searches current BLAKE3 matches, including the original if still present. Add `&presence=history` to include earlier matches. A quick observation has no verified copies link. Filename or size alone cannot prove identical contents.

### Search syntax

Combine filters on `GET /search`. All supplied conditions must match. URL-encode values, especially spaces, plus signs and wildcards.

| Parameter | Meaning |
|---|---|
| `q` | Case-insensitive basename fragment. With `*` or `?`, match the entire basename. `*` matches zero or more characters and `?` matches one. Brackets are literal. A pattern cannot cross a directory boundary. |
| `path` | Literal, case-sensitive fragment of the relative path. |
| `directory` | Exact relative directory and all its descendants. `photos` excludes `photos-old`. Omit for the whole library. |
| `extension` | Case-insensitive final extension, with or without the leading dot. |
| `hash` | Full hexadecimal BLAKE3 (64 digits) or MD5 (32 digits). MD5 is supplemental evidence. |
| `min_size`, `max_size` | Inclusive byte bounds. |
| `from`, `until` | File modification dates in UTC, formatted as `YYYY-MM-DD`. The start is inclusive and the end exclusive. |
| `library_id` | Restrict to one library. |
| `presence` | `current` by default, or `history` for retained versions. |
| `snapshot_id` | Scope to one retained snapshot. Omit `presence` when using this filter. |

For example, find PDF files of at least 1 MiB under a specific directory, modified in 2025.

```sh
curl -fsSG "$api/search" --data-urlencode 'q=report-*.pdf' \
  --data-urlencode 'directory=Work/Reports' --data 'min_size=1048576' \
  --data 'from=2025-01-01' --data 'until=2026-01-01'
```

### Pagination and path bytes

List responses contain `items`. Request `limit=1` through `200` (default 100). If `next_cursor` is present, repeat the same route, filters and limit with its value as `cursor`. Pages are independent reads. A publication or retention change may shift a live search between requests. Use a fixed, pinned snapshot to browse a stable inventory.

Use relative paths without a leading or trailing slash or dot segments. When `path_bytes` is present, the display string contains replacement characters. Send the original standard Base64 value as `path_bytes` for detail or history, or `directory_bytes` for a directory, in place of the text parameter. Preserve the value with `--data-urlencode`.

## Browse one snapshot

1. Read `GET /libraries` or `GET /overview`. Each library includes `id`, status, `last_scan` (capture time or null), optional `delivered_at` and the latest published totals. A registered library without a snapshot starts as `never_scanned`. Imported roots describe the client. No drive is probed for connectivity.
2. Choose a `scan_id` from `GET /libraries/{id}/snapshots`, newest first. The same ID identifies the snapshot.
3. Call `GET /snapshots/{id}/entries` for the root. Pass `directory` to expand one level. Add `folders=true` to page through subfolders only. The response includes breadcrumbs. Sort with `sort=name|size|files|mtime` and `order=asc|desc`. Names use original byte order. Folders sum file counts and bytes recursively and show the latest descendant modification time to the second. Folders are derived from indexed files, so an empty directory has no row.
4. Open `GET /snapshots/{id}/entry?path=docs/toto.txt` for recorded file metadata and evidence. Use `GET /libraries/{id}/history?path=docs/toto.txt` for observations, changes and recorded moves in either direction. A move links the other path via `from` or `to`.
5. Check `GET /scans/{id}/errors` for recorded per-entry issues, including inaccessible subtrees.

Dashboard totals are per library. `bytes` counts all indexed paths. `unique_verified_bytes` counts each verified BLAKE3 and size pair once. `duplicates` counts extra verified paths, including aliases. `unhashed` counts paths without a current digest. S3 paths with only a reliable MD5 appear under `checksum_only`. These counts cannot establish independent physical copies. Use the [comparison API](comparison-api.md) for coverage.

## Manage NAS scans

Configure absolute, canonical server roots at startup. For example, with a pre-existing, read-only fixture mount and a separate writable state directory, run `filescan serve --roots /fixtures/nas --database /state/filescan.db`. The server lists its choices in `roots`. All POST requests here use JSON. Browser mutations require same-origin access.

```sh
curl -fsS "$api/libraries" -H 'Content-Type: application/json' \
  -d '{"name":"NAS","type":"local","root":"/fixtures/nas"}'
# Substitute the returned library id.
curl -fsS "$api/scans" -H 'Content-Type: application/json' \
  -d '{"library_id":"LIBRARY_ID","mode":"incremental","workers":2}'
# Substitute the returned scan_id.
curl -fsSN "$api/scans/SCAN_ID/events"
```

For a bucket or prefix, follow the [S3 guide](s3.md). Filesystem registration accepts an exact configured root, optional name, type (`local`, `external` or `network`), library exclusion patterns in `exclude` and `library_id` to confirm a remount. A browser cannot scan an imported library. Laptop scans stay local until the completed inventory is uploaded.

`POST /scans` accepts `library_id`, optional `mode`, `include_hidden`, `workers` and `bytes_per_second`. Local and external scans default to incremental, network scans to quick. The response is HTTP 202. Read `GET /scans/{id}` for status or subscribe to `/events` for a `progress` event each second with files, bytes read and errors. Close the stream on a terminal or paused state. The server keeps live status for the latest attempt per library. Use snapshots for completed history after a restart.

| POST route | JSON and effect |
|---|---|
| `/scans/{id}/pause` | `{}` keeps checkpoints private. Wait for `paused` before resuming. |
| `/scans/{id}/resume` | `{}` resumes a server checkpoint, including after restart. Optionally adjust workers or rate. For `confirmation_required`, inspect the mount, then send `{"confirm_empty":true}` to allow empty replacement or cancel. |
| `/scans/{id}/cancel` | `{}` discards unfinished work. The previous snapshot stays published. |
| `/scans/{id}/retry` | `{}` starts a fresh traversal for the latest partial snapshot. Quick stays quick. Verified scans reuse unchanged proofs incrementally. This preserves the earlier error report subject to retention. |
| `/snapshots/{id}/pin` | `{"pinned":true}` protects a snapshot. Setting false reapplies retention immediately. |
| `/libraries/{id}/retention` | `{"retention":5}` keeps the newest five plus pins. Use -1 for unlimited or `{"inherit":true}` for the global policy. Reducing retention can prune history immediately. |
| `/libraries/{id}/disable` | `{"disabled":true}` blocks further scans and imports. Setting false enables the library. |
| `/libraries/{id}/remove` | `{"confirmed":true}` removes the library and its catalog history. Source files remain untouched. |

## Upgrading

Back up the catalog before upgrading. The first open upgrades schema 4 to 5 in a transaction and builds indexes from retained metadata. No source remount or rehash is needed. Budget local disk and startup time for the migration and its journal. The portable inventory format stays at version 1. Filename searches with a literal run of at least three characters use a trigram index and check the whole pattern. Shorter searches, broad history filters, large subtree totals and deep pages can take more work.

## Duplicate groups

`GET /snapshots/{id}/duplicates` returns groups ordered by descending number of paths, descending file size and then digest. Each item includes `hash` (BLAKE3), `size` in bytes, `paths` and an `example` path. The dashboard counts the sum of `paths - 1` across groups. Quick and checksum-only observations provide no verified duplicates.

Use `GET /snapshots/{id}/duplicates?hash=HEX&size=BYTES` to fetch the group's paths in byte order. Entries include `path_bytes` for non-UTF-8 names and `shared_inode` for known hard-link aliases. Use the normal entry endpoint for details. Both listings support `limit` and `cursor` independently. A pruned snapshot returns HTTP 404.

## Hide paths when inspecting duplicates

Both duplicate group and member requests accept an optional URL-encoded `hide` JSON object keyed by library ID. Use the same rules on both requests and reset the cursor on edits.

```json
{"LIBRARY_ID":[{"pattern":"Documents/*"},{"folder":"Photos/A*"}]}
```

A `folder` value is literal. A `pattern` uses the [review syntax](web.md#hide-paths-during-review). Use relative paths without empty, dot or parent segments. The limits are 64 rules per library, 1,024 UTF-8 bytes per value and 32 KiB of decoded JSON per request. Filters run before grouping and pagination. Omit the parameter to restore the complete view.
