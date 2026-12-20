## ADDED Requirements

### Requirement: Publish tested Linux images
The workflow SHALL publish both Linux AMD64 and ARM64 under one GHCR image reference only after Linux checks pass on eligible pushes.

#### Scenario: Main advances
- **WHEN** a successful push is still the main branch tip
- **THEN** latest points to that revision

#### Scenario: Release tag
- **WHEN** a Docker-compatible Git tag other than latest is pushed and checks pass
- **THEN** the exact tag is published without changing latest

#### Scenario: Ineligible event
- **WHEN** an event is a pull request, deletion, manual run, other branch, stale main build or invalid tag
- **THEN** no image tag is published

### Requirement: Document pull-based installation
Operators SHALL have a Compose example with documented configuration, persistent local state, loopback access by default and read-only sources.

#### Scenario: Install from an image
- **WHEN** an operator supplies an existing source and a published image tag
- **THEN** Compose starts a healthy non-root server without a local build and preserves the catalog across recreation

### Requirement: Public pulls
The published package SHALL support anonymous pulls after the owner enables public visibility.

#### Scenario: Anonymous install
- **WHEN** a NAS without registry credentials pulls the public image
- **THEN** Docker retrieves the matching architecture without prompting for authentication
