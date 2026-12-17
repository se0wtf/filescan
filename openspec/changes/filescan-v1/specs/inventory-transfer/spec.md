## Purpose

Let a laptop finish real drive scans independently of connectivity and deliver completed inventories without losing earlier work.

## ADDED Requirements

### Requirement: CLI control
Only the local user SHALL initiate remote computer scans. The CLI SHALL support connect, scan, resume, upload, status, version, help, interactive progress, quiet output, JSON events, noninteractive confirmation and graceful interruption. It SHALL show counts, errors, throughput and meaningful estimates when available.

#### Scenario: Laptop without a VPN
- **WHEN** a disconnected user starts a scan
- **THEN** discovery, hashing, progress and resumption work locally without requiring a server or remote agent

### Requirement: Portable inventories
The CLI SHALL finalize a self-contained versioned SQLite .filescan file with identity, scan settings, entries, hashes, errors, completion state and timestamps. It MUST exclude secrets and source contents. Retain the latest successful local baseline for incremental scans and separately protect every unsent scan.

#### Scenario: Another offline scan
- **WHEN** a second scan completes before the first can upload
- **THEN** both pending inventories remain recoverable and the newest successful one serves as the local baseline

### Requirement: Automatic delivery after completion
After local finalization, a configured CLI SHALL automatically attempt delivery of the new inventory and every completed pending inventory across libraries unless explicitly offline. It SHALL report scan and individual transfer outcomes separately, retain each unconfirmed file and print its path and retry command. No partial inventory SHALL appear as a completed snapshot.

#### Scenario: Online at completion
- **WHEN** a server is reachable at the end of a normal connected scan
- **THEN** upload starts without another command or prompt, no inventory bytes were sent before finalization, and status confirms server acceptance

#### Scenario: Catch up across drives
- **WHEN** two drives were scanned with --offline, both are disconnected and a third scan finishes online
- **THEN** automatically upload all three inventories without another command and keep each pending until its receipt arrives

#### Scenario: One inventory is rejected
- **WHEN** the server rejects one inventory in a batch but remains available
- **THEN** continue delivering the others, report the rejected inventory and retry only unconfirmed submissions on the next normal scan

#### Scenario: Unreachable server
- **WHEN** the server is offline or fails during delivery
- **THEN** the CLI reports the completed local scan and pending upload, preserves the file and supports retry without rereading the drive

#### Scenario: Connectivity changes during a scan
- **WHEN** a configured laptop starts without connectivity and regains access before a normal scan finishes
- **THEN** complete the inventory locally and automatically attempt delivery at finalization without requiring the user to reconnect or rerun the scan

#### Scenario: Explicit offline use
- **WHEN** the user supplies --offline
- **THEN** finalize locally without any network request, leave all pending uploads queued and include this inventory in the next normal connected batch

### Requirement: Authenticated and repeatable ingestion
Ingestion SHALL require a valid ingest token and accept completed inventories through CLI upload and web import. Validate identity, version, integrity, completion and allowed fields before atomic publication. Interrupted uploads SHALL resume. Duplicate submissions MUST NOT create duplicate snapshots or rewind the current view.

#### Scenario: Lost receipt
- **WHEN** the server commits an upload but the connection drops before acknowledgement and the CLI retries
- **THEN** return the existing receipt and preserve exactly one snapshot for the scan

#### Scenario: A pending scan arrives late
- **WHEN** a later observation of the same library is already current and an older scan arrives
- **THEN** preserve the newer current view and distinguish the older observation time from its delivery time

#### Scenario: Invalid submission
- **WHEN** the token is wrong, the inventory is corrupt or incomplete, or a scan ID is reused for different content
- **THEN** reject the submission without changing published data or disclosing credentials
