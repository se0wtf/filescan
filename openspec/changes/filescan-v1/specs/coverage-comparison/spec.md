## Purpose

Determine which selected source files are accounted for across one or more targets and explain the evidence behind every finding.

## ADDED Requirements

### Requirement: Reversible comparison
The server SHALL compare one or more selected snapshots per side, defaulting to latest completed scans, supporting reversal and comparison of a library over time. The server MUST enforce one snapshot per selected library on each side and reject any snapshot ID present on both sides. Each run SHALL fix its input snapshots and disclose scope, exclusions, dates, errors and verification freshness.

#### Scenario: Combined targets
- **WHEN** source A contains x and y, target B contains x and target C contains y and z
- **THEN** B and C together cover A, z is extra and reversing the comparison reports z missing if the evidence is complete

#### Scenario: Self-comparison through a latest selection
- **WHEN** a latest selection resolves to a snapshot also selected on the opposite side among other libraries
- **THEN** reject the entire run before computing coverage and identify the conflicting snapshot

#### Scenario: Two dates of one library on a single side
- **WHEN** a selection includes two observations of the NAS on the source or target side, even if one is selected through “latest”
- **THEN** reject the selection before comparing, identify the repeated library and require one snapshot for that side

#### Scenario: Historical comparison
- **WHEN** different snapshots of the same library are selected on opposite sides
- **THEN** compare those observations even if both were captured on the same day

### Requirement: Evidence priority
A comparison SHALL prioritize BLAKE3, then reliable whole-file MD5 with size, then relative path with size, then filename with size. Probable matches MUST remain distinct from verified matches and be excludable. Conflicting stronger evidence MUST block weaker matches.

#### Scenario: One changed path and one renamed original
- **WHEN** the same path holds different bytes but an identical BLAKE3 exists under another name
- **THEN** flag the path as modified, link the original as existing under a different path or filename, and count the original content once as covered

#### Scenario: A probable match across different folders
- **WHEN** only the filename and byte length agree with one network entry in another directory
- **THEN** show a probable match with its candidate path and the evidence used, and exclude it from verified coverage

#### Scenario: Stronger evidence conflicts
- **WHEN** size and relative path agree but BLAKE3 differs
- **THEN** mark the path modified and never classify this pair as probable or verified, even if a secondary checksum agrees

#### Scenario: Ambiguous metadata
- **WHEN** multiple network objects share the source basename and size without usable hashes
- **THEN** expose all candidates as ambiguous probable matches without verifying content or satisfying strict copy coverage

### Requirement: Coverage modes
The default content mode SHALL require one verified instance per distinct source content. Copy mode SHALL require enough distinct matching copies across the combined target. Exact mode SHALL additionally require matching relative paths and filenames. Extra target entries SHALL be reported without failing exact structure. Hard-link aliases MUST NOT count as independent copies.

#### Scenario: Three copies become one
- **WHEN** three independent source copies match a single verified target instance
- **THEN** content coverage passes, copy mode reports two short and exact mode identifies the unmatched paths

#### Scenario: Extra target file
- **WHEN** the source contains A and B and the target has verified copies at both required paths plus unrelated C
- **THEN** exact structure passes with C reported as extra, and reversal identifies C as missing with complete evidence

### Requirement: Honest missing and uncertainty reporting
Results SHALL distinguish exact, relocated or renamed, modified, missing, extra, duplicate, checksum, probable and unverified findings. They SHALL distinguish pending, verified, incomplete and inconclusive outcomes. Confirmed gaps and unresolved errors MUST be visible together. Missing paths without adequate content evidence MUST NOT imply confirmed loss of content.

#### Scenario: Unreadable target
- **WHEN** an unreadable target could account for unmatched content
- **THEN** flag the unresolved evidence and withhold a verified or definitively missing conclusion for that content

#### Scenario: No matching path on a metadata-only target
- **WHEN** the expected path is absent but a same-size object with another name has no usable digest
- **THEN** report “Missing path, content unknown” separately and exclude the entry from confirmed missing counts and bytes

#### Scenario: Distinct coverage metrics
- **WHEN** only metadata or MD5 supports a candidate
- **THEN** show that evidence separately from BLAKE3 coverage and never increase verified counts or bytes for it

#### Scenario: Empty source snapshot
- **WHEN** no eligible source entries exist
- **THEN** show that there is nothing to compare and leave the coverage percentage unavailable

#### Scenario: Mixed source evidence
- **WHEN** all hashed source contents match but an additional source entry has no comparable digest
- **THEN** disclose the hashed subset, the unhashed entry and its size, and withhold verified status for the whole selection

#### Scenario: Reporting overlapping findings
- **WHEN** a single source file has multiple findings
- **THEN** count it once in the relevant coverage denominator and display each applicable finding independently
