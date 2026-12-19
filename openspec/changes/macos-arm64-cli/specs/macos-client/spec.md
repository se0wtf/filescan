## ADDED Requirements

### Requirement: Native Apple Silicon client
FileScan SHALL deliver a macOS ARM64 CLI with Linux client functionality including benchmark, progress, history, offline inventories, recovery, linking and automatic delivery. NAS service and S3 scans SHALL remain Linux-only.

#### Scenario: Native distribution
- **WHEN** the native Apple Silicon CI job passes
- **THEN** publish filescan-darwin-arm64.tar.gz with the client and first-launch instructions alongside existing Linux distributions

### Requirement: Safe Mac filesystem access
The client MUST keep mounted APFS, HFS+, exFAT and network sources read-only. It SHALL preserve scan modes, root and overlap checks, regular-file selection, guarded outputs and digest semantics. Resource forks, Finder metadata and extended attributes MUST NOT enter content hashes.

#### Scenario: Native APFS drive
- **WHEN** a scan and worker benchmark read a mounted APFS fixture
- **THEN** read eligible regular data streams without following symlinks or crossing mounts, preserve the source and reject changed files as verified evidence

#### Scenario: Metadata-only share
- **WHEN** scanning a network library without a mode override
- **THEN** read metadata only and publish no current digest

#### Scenario: Unsafe destination
- **WHEN** an alias resolves a state or output destination inside a protected root
- **THEN** refuse before writing any data or diagnostics there
