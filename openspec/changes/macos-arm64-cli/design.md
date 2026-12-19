# Design

## Context

The Linux client depends on statx, mountinfo, procfs descriptor paths, openat2 and Linux file locks. The receiver currently validates an imported UUID against one filesystem key, relative root, inode and library kind. A mount label cannot establish any of these. An APFS-FUSE root may include a directory component absent on macOS.

## Goals / Non-Goals

Keep one chronological NAS history and separate client baselines. Preserve source safety, offline completion, identity validation and evidence quality. Cross-machine checkpoint transfer and retrospective reconciliation are outside M12.

## Decisions

### Native client

Build a Darwin ARM64 entry point with shared client commands. Isolate Linux service dependencies and platform operations behind Go build constraints. Retain the Linux executable, defaults and protected output checks. Include local history, retention, backup and restore on Mac. Explain the Linux requirement for server-only commands.

Use native volume identity and directory identity, separate from the current mount location. Check the volume and root again on resume and publication. Traverse relative to pinned directories, reject symlink substitutions, skip nested mounts and special files, and verify the opened file and its original name before and after reads. Apply the same safeguards to benchmarking. Use native locking for exclusive maintenance and per-library ownership, including process death. Verify aliases, case variants, hard links and redirected descriptors before writing any state or logs. Fail closed if safety cannot be established. Where identity or timestamp precision is insufficient for reuse, rehash. Never write a marker, change a mount or request elevated access.

Support mounted APFS, HFS+, exFAT, SMB and NFS. Default network libraries to quick mode. Hash the data stream once with BLAKE3 and MD5. Exclude extended attributes, Finder metadata and resource forks from digests. Ordinary dotfiles follow the recorded hidden-file policy. Keep M11 discovery, progress, benchmark limits and cancellation. Document Mac state paths, permissions and first launch. Publish a CLI archive without Developer ID signing or notarization. Retain any platform-required ad hoc signature.

### CLI workflow

```sh
filescan connect https://filescan.home
filescan libraries --remote
filescan link /Volumes/BigSpeedy --library "$LIBRARY_ID"
filescan benchmark /Volumes/BigSpeedy
filescan scan /Volumes/BigSpeedy --offline
```

Local listing stays local. Link by UUID after showing the NAS name, type, ID, last scan date, local folder, inherited filters and any previous local association. Explain that the operator confirms equivalent logical roots, even if relative paths differ. Require explicit confirmation. Declining leaves both catalogs unchanged. A link does not start a scan. A future ordinary scan reuses the saved association.

For a new interactive registration with a configured connection, use one bounded remote lookup before creating state. Match the requested or default name after NFC normalization, case folding and trimming outer whitespace. Present all matches with IDs and dates. Offer link, create separately or cancel. Never guess which disk to use. A failed lookup permits local work. No lookup for existing registrations, explicit offline use, benchmarks, quiet, JSON or redirected runs. Preserve noninteractive contracts. These limits avoid introducing prompts or network dependencies into scripts.

### Receiver and local state

Add authenticated routes under the existing ingest service. Keep the private web interface and its trust boundary unchanged.

| Method and route | Contract |
|---|---|
| GET /api/v1/uploads/libraries | Bounded pages of eligible imported filesystem libraries with UUID, name, kind and latest completed scan date only |
| GET /api/v1/uploads/libraries/{id}/scope | Latest completed snapshot ID, effective exclusions and hidden-file setting for the selected target only |
| POST /api/v1/uploads/libraries/{id}/links | Confirm target, reviewed snapshot ID, kind and client root identity. Revalidate eligibility and scope atomically. Repeated identical requests are idempotent. |

Require the existing ingest token on all three routes. Exclude disabled, server-managed and S3 targets. Return no source paths, file listings, digests or credentials through discovery. Treat exclusion patterns as sensitive. Do not log request bodies or filters. If scope changed during review, refresh and reconfirm. A failed explicit link must never fall back to creating another library.

Preserve the original import identity. Add a table of explicitly authorized alternate root identities per imported UUID. Check kind, filesystem key, relative root and inode against one complete authorized tuple on every import. No wildcard, no bypass for a known UUID. Bind to the confirmed NAS connection. Preserve the existing inventory envelope and validate with existing readers. The receiver can verify the registered tuple, while the owner establishes that the two folders represent the same content. No hardware attestation is implied.

Store the chosen UUID as the active local registration. For B → A, archive B's local registration for historical access and remove it from active root resolution in the same transaction that activates A. Maintain source output protection for retained roots. Never repurpose B's snapshots, receipts, pending deliveries or proofs. Refuse an unfinished job on B, a conflicting local binding for A, an overlap with another active root or an identity change. Require completion or cancellation of the job first. Retrying an interrupted link must converge without duplicate registrations. Verify the root before local commit. A server authorization alone must not publish or redirect a scan.

Copy the reviewed effective exclusions into the linked library and persist its initial hidden-file preference. Apply current local global exclusions as well, disclose additional filters before confirmation and preserve explicit per-run overrides. Permit opting out of inherited hidden inclusion. No background policy refresh. The first incremental scan on this client reads eligible data independently. Later scans reuse only local evidence. Preserve automatic delivery of every pending inventory with its original UUID, chronological insertion by capture time, idempotent receipts, per-library retention and rejection of conflicting or disabled targets.

### Unicode comparisons

Keep raw path bytes, names, display, history keys, exclusions and evidence intact. Compute case-sensitive NFC keys for valid UTF-8 path components and basenames in comparison scratch storage on Linux. Invalid byte sequences retain bytewise identity. Use normalized keys consistently in both directions for structure, modification and probable matches. Prefer raw equality. When distinct raw paths in a snapshot collapse to one key, preserve each observation, allow unambiguous raw matches and flag ambiguous normalized matches as unresolved. Never satisfy multiple required copies from one entry. Equal verified content still counts for content coverage. Keep case folding confined to duplicate-name suggestions.

## Risks / Trade-offs

- Wrong manual pairing can mix unrelated snapshots. Show both identities and require confirmation. Do not merge old data.
- Metadata differences can increase differential storage. Do not relax verification to hide this cost.
- A disconnected second machine can create B. Preserve that timeline even after linking. Normal retention still applies.
- Back up catalogs before schema upgrades. Test upgrades from M11 and recovery with a matching binary and backup. Older receivers remain usable for ordinary compatible uploads. Unsupported link operations must give actionable upgrade guidance.

## OpenSpec dependency

The installation requirement currently lives in the unarchived filescan-v1 change. Archive filescan-v1 before archiving M12 so the MODIFIED credential requirement applies to its approved baseline. Do not silently replace the V1 requirement or publish contradictory ADDED credentials.
