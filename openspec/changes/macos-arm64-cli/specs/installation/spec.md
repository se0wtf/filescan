## MODIFIED Requirements

### Requirement: Private service and restricted credentials
The service SHALL support a private VPN-only web deployment without user login. It SHALL generate an ingest token at first installation and restrict that credential to ingestion, eligible library discovery and explicit linking. Authenticated listing SHALL expose only library IDs, names, storage types and latest completed scan dates. Linking SHALL permit retrieval of the selected target’s effective exclusions, hidden-file policy and snapshot ID and registration of a confirmed root. These operations MUST NOT grant file browsing, content access or general administration. The CLI SHALL accept the ingest token through hidden interactive input or a documented environment variable. S3 credentials MUST remain server-side. Secrets MUST NOT be included in logs, inventory files, frontend assets or settings responses.

#### Scenario: Connect without interactive input
- **WHEN** the token is supplied through the documented environment variable
- **THEN** the CLI connects without prompting or printing the token

#### Scenario: Choose a named connection
- **WHEN** an owner creates an S3 library in the browser
- **THEN** the owner can select a configured endpoint and name a bucket and prefix without exposing stored credentials to the browser or CLI

#### Scenario: Restart
- **WHEN** a configured server restarts with existing application data
- **THEN** the token remains usable for ingestion and viewing the settings reveals no secret values

#### Scenario: Discovery and linking require authentication
- **WHEN** a caller supplies a missing or invalid token to any discovery, scope or linking route
- **THEN** reject it before disclosing metadata or modifying bindings
