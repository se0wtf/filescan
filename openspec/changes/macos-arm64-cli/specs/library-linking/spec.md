## ADDED Requirements

### Requirement: Explicit drive linking
Linux and macOS clients SHALL support authenticated remote listing and one-time online linking by UUID to eligible imported libraries. The owner MUST confirm the equivalent logical folder and review the latest completed scan's exclusions and hidden-file policy. Each client SHALL retain its own validated root and local evidence.

#### Scenario: Different mount layouts
- **WHEN** the owner confirms a Mac folder corresponding to an imported Linux library and accepts its filters
- **THEN** persist the association and filters, accept the registered root on the NAS and continue rejecting unregistered identities

#### Scenario: Disconnected after linking
- **WHEN** the new client scans offline twice without changes
- **THEN** the first incremental scan hashes eligible files and the next can reuse local proofs, with both inventories ready for later chronological ingestion into the shared history

### Requirement: Warn before duplicate registration
A connected interactive client SHALL offer similarly named eligible targets before registering a new library. A name match MUST NOT establish identity. Explicit offline use SHALL make no network requests.

#### Scenario: Two similar names
- **WHEN** multiple eligible names match an interactive first scan
- **THEN** display candidate IDs and dates and allow explicit linking, separate creation or cancellation without silently selecting a target

#### Scenario: Discovery unavailable
- **WHEN** the NAS is unreachable during an ordinary first scan
- **THEN** allow local scanning and preserve pending delivery

### Requirement: Redirect future scans only
Linking an existing independent local library B to A SHALL preserve prior B snapshots, pins, receipts and pending inventories under B. Only future scans of that root SHALL use A. Normal retention remains applicable.

#### Scenario: Earlier inventory still pending
- **WHEN** B has a queued inventory and a confirmed link precedes a new scan for A
- **THEN** deliver the earlier inventory to B and the new inventory to A exactly once, with separate histories

#### Scenario: Link cannot complete
- **WHEN** an unfinished scan, conflict, changed root, stale policy or cancellation prevents linking
- **THEN** preserve the previous active registration and all pending work without starting a replacement scan
