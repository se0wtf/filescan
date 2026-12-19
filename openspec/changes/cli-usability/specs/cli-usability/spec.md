## ADDED Requirements

### Requirement: Discover commands from terminal help
FileScan SHALL support top-level help and per-command help without accessing storage or network services. Help SHALL identify required operands, optional flags, defaults, valid values, consequences and examples.

#### Scenario: Discover a first scan
- **WHEN** a user runs `filescan scan --help` or `filescan help scan`
- **THEN** help shows PATH as the only required input, explains automatic ID creation and distinguishes metadata-only from hashing modes

### Requirement: Recover from library selection errors
FileScan SHALL list local libraries on request and distinguish unknown IDs from conflicting registrations and remounts without weakening identity checks.

#### Scenario: First scan supplies an unknown UUID
- **WHEN** a user selects an unknown ID for an unregistered root
- **THEN** the CLI refuses registration and explains how to start a new library or inspect local IDs

#### Scenario: Existing ID points to another filesystem
- **WHEN** a user supplies an existing ID against a different filesystem
- **THEN** the CLI refuses the scan and advises checking the mount without suggesting an automatic bypass

### Requirement: Locate credentials safely
The server SHALL identify the private token file on successful startup at info level and SHALL keep credentials out of all diagnostic output.

#### Scenario: Start or restart a configured server
- **WHEN** the server starts with a custom database
- **THEN** the info diagnostic identifies the database-specific token path and hidden-prompt connection command without revealing the token

### Requirement: Control operational diagnostics
FileScan SHALL support leveled stderr logging and preserve stdout contracts, quiet behavior and source protections.

#### Scenario: Debug a machine-readable scan
- **WHEN** a user enables debug logging with JSON scan output
- **THEN** stdout remains valid scan events and diagnostics contain neither credentials nor individual file contents

### Requirement: Readable scan progress
FileScan SHALL display scaled decimal byte totals and average bytes per second during interactive scan and resume, and scaled totals at completion. Machine-readable counters SHALL remain exact integers.

#### Scenario: Scan several gigabytes
- **WHEN** a terminal update reports 6297962076 bytes read and 157445489 bytes per second
- **THEN** it shows 6.30 GB read and 157.4 MB/s labeled as an average

### Requirement: Estimate long scans
Interactive scan and resume SHALL use compatible snapshot totals when available and otherwise discover eligible files and logical bytes through a bounded, read-only metadata traversal. Estimates SHALL remain advisory, account for reuse and be omitted when unreliable. `--no-estimate` SHALL skip planning and predictions.

#### Scenario: First scan
- **WHEN** an interactive scan has no compatible history
- **THEN** discovery reports counts without reading contents and the subsequent scan alone determines the inventory

#### Scenario: Rescan with compatible history
- **WHEN** a compatible completed snapshot exists
- **THEN** the CLI begins scanning without a second directory walk, identifies the approximate baseline and avoids treating reused bytes as remaining reads

#### Scenario: Estimates are disabled or become invalid
- **WHEN** the operator opts out or observed work exceeds the estimate
- **THEN** actual progress continues without a misleading ETA or premature completion

### Requirement: Compare worker counts safely
The CLI SHALL offer an explicit read-only benchmark on a mounted path using bounded comparable samples, both scan digests and multiple worker counts. It SHALL preserve the source, catalog and delivery state and leave worker configuration unchanged.

#### Scenario: Compare equivalent trials
- **WHEN** multiple worker counts complete comparable trials
- **THEN** display sample size, timing, throughput, cache caveats and an advisory worker count with a scan example

#### Scenario: Evidence is insufficient
- **WHEN** a sample changes, a read fails or parallelism cannot be compared
- **THEN** explain the limitation without recommending a worker count or publishing scan results
