## Purpose

Inventory local, external, network and S3 storage without changing it, and retain trustworthy history while devices are disconnected.

## ADDED Requirements

### Requirement: Library identity and scope
Each named library SHALL have a stable UUID, type, root, scan policy and last known device or endpoint identity. FileScan MUST reject detected overlapping roots, including aliases on the same filesystem and nested bucket prefixes, and request confirmation for ambiguous identification.

#### Scenario: Drive moves
- **WHEN** a recognized filesystem and relative root return at a different mount point
- **THEN** reuse the library after confirmation and preserve its history

#### Scenario: Same root through an alias
- **WHEN** a new root covers any part of another registered root on the same storage
- **THEN** reject it and identify the conflicting library

### Requirement: Read-only discovery
FileScan MUST never mutate monitored storage or write application data there, including identification markers, temporary files and scan inventories. It SHALL index only regular files, including empty files, without following symbolic links. Hidden paths are excluded by default. Global and per-library exclusions, hidden-file policy and effective scope SHALL be recorded per scan.

#### Scenario: Mixed filesystem entries
- **WHEN** the default scan encounters a hidden subtree, broken link, link outside the root, FIFO, excluded filename and empty regular file
- **THEN** only the empty regular file among those entries is inventoried and no outside content is read

#### Scenario: Unsafe output
- **WHEN** the inventory, database, cache, backup or temporary destination resolves inside a monitored root
- **THEN** reject the configuration before writing there

#### Scenario: Remove a library from the catalog
- **WHEN** the owner confirms removal of a registered library
- **THEN** remove only FileScan records for that library and leave all monitored files, directories, metadata and S3 objects untouched

#### Scenario: A file leaves the scan scope
- **WHEN** a previously observed path is now explicitly excluded
- **THEN** disclose the exclusion, retain prior observations under the retention policy and do not infer deletion from the new scope

### Requirement: Hashing and scan modes
Quick scans SHALL collect metadata only and keep previous digests historical. Incremental scans SHALL hash new and apparently changed files and identify reused digests. Full verification SHALL recompute every eligible digest. Local and external libraries default to incremental BLAKE3-256 and MD5 in one pass. Network libraries default to metadata only with explicit hashing opt-in.

#### Scenario: Select a library type
- **WHEN** registering local, external, network and S3 libraries
- **THEN** offer the configured filesystem scan modes for attached and network storage and restrict S3 to metadata access regardless of global hashing defaults

#### Scenario: Quick scan after verification
- **WHEN** a quick scan observes the same path, size and timestamps as a prior full scan
- **THEN** retain the prior digests and verification date in history without using them as current evidence for the quick snapshot

#### Scenario: Unchanged attributes conceal an edit
- **WHEN** bytes change without size or modification time changing and full verification runs
- **THEN** expose the hash difference, previous and current digests and verification times, and flag an unexpected change

#### Scenario: Concurrent edit or read failure
- **WHEN** a file changes during hashing or cannot be read consistently
- **THEN** retry within a bounded limit or record a retryable error without claiming a verified digest

### Requirement: S3 inventory
The server SHALL index current objects on a configured S3-compatible endpoint under a bucket and optional prefix using paginated listings and selective HEAD requests only. It MUST never fetch object bodies, restore, write or delete objects. Store available keys, sizes, timestamps, ETags, storage class and checksum provenance. Use only reliable whole-object checksums.

#### Scenario: Separate bucket prefixes
- **WHEN** a library for photos/ exists on a particular endpoint and bucket
- **THEN** reject a nested photos/2024/ root or the entire bucket as overlapping, allow photos-old/ and derive relative paths within each prefix

#### Scenario: Mixed rclone uploads
- **WHEN** listings contain a multipart ETag, a documented whole-object MD5 and an opaque ETag
- **THEN** inspect available rclone metadata, retain reliable MD5 values and mark missing evidence unknown without inferring an MD5 from ETag shape

#### Scenario: Incomplete listing
- **WHEN** pagination fails permanently midway
- **THEN** report the failed scope and preserve the previous completed snapshot as current

### Requirement: Progress and snapshot promotion
Scans SHALL support pause, resume, cancellation, configurable read rate and concurrency, bounded memory and per-entry errors. Incomplete work MUST remain separate. Empty results SHALL trigger a warning and require confirmation before replacing a populated inventory. Unavailable roots MUST fail.

#### Scenario: Interrupted scan
- **WHEN** a process exits partway and resumes after a file changes
- **THEN** validate the root and checkpoints, reprocess changed entries and publish only after finalization

#### Scenario: Empty or unavailable
- **WHEN** a populated library yields zero eligible files
- **THEN** offer cancellation or confirmation if enumeration succeeded, and refuse promotion if the root was inaccessible or the expected mount was absent

### Requirement: Differential history
FileScan SHALL retain ten completed snapshots per library by default, configurable globally and individually including unlimited retention and pinning. History SHALL expose first and last observations, additions, removals, moves, changes and recorded errors. Disabling or removing a library MUST affect only application data, with removal requiring confirmation.

#### Scenario: Prune an ancestor
- **WHEN** retention expires an earlier snapshot used by a pinned or current snapshot
- **THEN** every retained view still reconstructs its exact entries, metadata, scope and digest history without storing a full duplicate per scan
