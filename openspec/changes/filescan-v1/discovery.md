# Discovery record for FileScan V1

This index traces the owner's 88 answers to the [proposal](proposal.md), [design](design.md) and [acceptance checks](acceptance.md). Later clarifications supersede earlier suggestions. The capability specs govern behavior. The final five decisions resolve the retrospective review.

## Storage, history and scanning

[Library scanning](specs/library-scanning/spec.md) · [Inventory transfer](specs/inventory-transfer/spec.md)

| Questions | Outcome | Check |
|---|---|---|
| Q5, Q14, Q17, Q54, Q71 | Browse disconnected libraries. NAS and S3 scans run on the server. Users initiate laptop scans locally. | A5, A8 |
| Q6, Q67, Q72 | Always read-only. Recognize returning drives. Disable or remove catalog records only. | A1, A2 |
| Q12, Q31 | Stable library identity across mount changes. Refuse known overlap. | A2 |
| Q13, Q27 | Keep differential history, ten completed snapshots by default, configurable retention and pins. | A3 |
| Q20, Q21, Q28 | BLAKE3, quick/incremental/full filesystem modes, visible reuse and unexpected content changes. | A3 |
| Q22, Q29, Q30 | Manual jobs only, resumable checkpoints, pause/cancel and resource controls. | A3, A4 |
| Q24, Q25, Q26 | Exclude hidden paths by default, allow exclusions, index regular files including empty files, retain applicable metadata. Folder views derive from paths. | A2, A3 |
| Q32 | No external checksum manifest import or export. This does not preclude portable FileScan inventories. | Scope |
| Q47, Q48, Q51, Q53, Q59 | S3-compatible endpoint, ordinary unencrypted rclone objects, one bucket or prefix, current objects only. Mounted remote storage uses the network type. | A6 |
| Q49, Q60, Q61, Q64 | One read for both local hashes by default. S3 listing and selective HEAD only. Network content reads require opt-in. Actual provider checksum availability remains unconfirmed. | A3, A6 |
| Q68, Q69, Q77, Q78 | CLI progress and machine output, XDG storage with override, portable inventories, offline baselines and separate pending files. | A4, A5 |
| Q70 and final upload clarification | Finalize first. Automatically attempt delivery at completion when configured, even if offline at startup. Explicit offline mode makes no request. No progressive laptop upload or live remote monitoring. | A5 |
| Q73, Q79 | Warn for empty results. Confirm before replacing a populated view. No percentage threshold. An unavailable root is a failed scan. | A4 |

## Evidence and user workflows

[Coverage comparison](specs/coverage-comparison/spec.md) · [Inventory exploration](specs/inventory-exploration/spec.md)

| Questions | Outcome | Check |
|---|---|---|
| Q1, Q9, Q37 | Select one or more snapshots on each side, combine the targets, allow reversal. The NAS has no fixed role. | A7 |
| Q2, Q4, Q11 | Identify content independently of paths. A modified path and an original preserved elsewhere can coexist. | A7 |
| Q3, Q10 | Default to content coverage. Preserve optional copy counts and exact structure from the comparison builder. | A7 |
| Q7, Q15, Q36 | Search current and past paths across libraries. Browse one snapshot at a time, including disconnected storage. | A8 |
| Q19, Q34, Q43, Q56 | Keep lightweight totals, matching-copy lookup and every library's last scan. Defer the duplicate explorer and physical redundancy reports. | A8 |
| Q23, Q50, Q65 | Keep confirmed gaps, checksum evidence, probable matches and unknowns distinct. A basename plus size is sufficient for a probable match. | A6, A7 |
| Q33, Q35 | Dashboard, Libraries, Compare, Search, Activity and Settings. Defer groups and tags. | A8 |
| Q38, Q39 | Open with missing files. Show modified paths separately, provide file and folder views, evidence, filtering and rollups. | A7, A8 |
| Q40, Q41, Q42, Q55 | Temporary comparisons and reversible session-only acknowledgements without a reason. No saved reports, persistent acknowledgements or result exports. | A8 |
| Q44, Q45 | Responsive light and dark themes, keyboard use and modern web guidance. The server computes comparisons. Measure interactive latency independently. | A8, A10 |
| Q75 | Search and comparison are web workflows. CLI duties end at scanning, delivery and administration. | A5, A8 |

## Installation and delivery

[Installation](specs/installation/spec.md) · [Tasks](tasks.md)

| Questions | Outcome | Check |
|---|---|---|
| Q8, Q16 | Design for about 40 TB, Linux laptops and a Linux NAS with 20 GB RAM. File count drives inventory sizing. | A10 |
| Q18, Q66 | VPN-only browser access without login, one generated ingest token. Support hidden token entry and environment input for connect. The owner used `AUTH_TOKEN` as an example and left the variable name open. | A5, A9 |
| Q46, Q57, Q63, Q81 | One Go module and executable with embedded React/TypeScript UI. Standalone and centralized deployment in one repository. | A9 |
| Q52, Q62 | Configuration precedence runs from flags to environment, TOML, stored web settings and defaults. Keep stored S3 credentials server-side. | A6, A9 |
| Q58, Q74, Q76 | Embedded SQLite at a default or configured local path. Manual catalog backup and restore, no external database service. | A9 |
| Q80 | Linux and Docker AMD64 and ARM64, browser checks in Chrome, Firefox and Safari. | A8, A9 |
| Q82, Q83 | Ten milestones, real generated fixtures, Docker and browser journeys, separate query stress tests. | A1–A10 |

## Specification review follow-up

- Each library contributes at most one snapshot per side, so past observations cannot inflate copy counts. Test both sides and historical comparisons in A7 and A8.
- All pending inventories use the single configured FileScan server. Multiple server profiles and cross-server queue routing are outside V1. This leaves automatic delivery across drives unchanged.
- Start A10 with a ten-million-entry SQLite benchmark in M1. Keep the integrated release measurements in M10.

## Retrospective decisions

| Questions | Outcome | Check |
|---|---|---|
| Q84 | Show “Missing path, content unknown” by default alongside confirmed missing content. Keep its count separate. | A7, A8 |
| Q85 | Exact structure is directional. Extra target entries are reported and do not fail a complete source-to-target check. | A7 |
| Q86 | Reject a snapshot shared by both sides, including latest selections resolved to the same snapshot. Allow different snapshots of one library on opposite sides. | A7, A8 |
| Q87 | A quick scan carries metadata only. Earlier hashes and dates remain historical. Incremental scans may explicitly reuse eligible digests. | A3, A7 |
| Q88 | A normal configured CLI scan automatically attempts to deliver the new inventory and all pending inventories across libraries after finalization. Explicit offline runs defer delivery until a later connected run or manual upload. | A5 |
