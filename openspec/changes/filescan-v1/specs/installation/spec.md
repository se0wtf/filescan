## Purpose

Run FileScan as a self-contained Linux application or NAS service and protect its local inventory independently of scanned storage.

## ADDED Requirements

### Requirement: Deployment and settings
FileScan SHALL support Linux AMD64 and ARM64 as a single executable with embedded web assets and as a container with a persistent local volume. It SHALL use embedded SQLite at a default or configured local path. Configuration priority SHALL be flags, environment, TOML, web settings and defaults, highest first.

#### Scenario: Locked setting
- **WHEN** an environment variable overrides TOML and a stored setting
- **THEN** the effective value comes from the environment, its origin is shown and the overridden control is locked

### Requirement: Private service and restricted credentials
The service SHALL support a private VPN-only web deployment without user login. It SHALL generate an ingest token at first installation and restrict that credential to ingestion. The CLI SHALL accept the ingest token through hidden interactive input or a documented environment variable. S3 credentials MUST remain server-side. Secrets MUST NOT be included in logs, inventory files, frontend assets or settings responses.

#### Scenario: Connect without interactive input
- **WHEN** the token is supplied through the documented environment variable
- **THEN** the CLI connects without prompting or printing the token

#### Scenario: Choose a named connection
- **WHEN** an owner creates an S3 library in the browser
- **THEN** the owner can select a configured endpoint and name a bucket and prefix without exposing stored credentials to the browser or CLI

#### Scenario: Restart
- **WHEN** a configured server restarts with existing application data
- **THEN** the token remains usable for ingestion and viewing the settings reveals no secret values

### Requirement: Backup and restore
FileScan SHALL support manual consistent database backups and offline restore with schema and integrity validation. Invalid restore input MUST leave the existing database usable.

#### Scenario: Successful recovery
- **WHEN** restoring a valid backup into an isolated installation
- **THEN** library identities, snapshot contents, pins and searchable history agree with the backup point

#### Scenario: Damaged input
- **WHEN** a truncated or unsupported backup is supplied
- **THEN** reject it before replacing the current database
