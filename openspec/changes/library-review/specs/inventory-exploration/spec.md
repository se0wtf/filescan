## ADDED Requirements

### Requirement: Inspect duplicate content within a snapshot
The dashboard duplicate count SHALL open the corresponding completed snapshot. The view SHALL group paths by BLAKE3 and byte size within that snapshot, include every occurrence, show size and path count, and support copying a path or opening its inventory details. The count SHALL equal the sum of group sizes in paths minus one per group.

#### Scenario: Three occurrences of one file
- **WHEN** three paths in one library have identical verified content and a different library also has a copy
- **THEN** a dashboard count of two opens one group with all three local paths, even when the drive is disconnected

#### Scenario: Limited evidence
- **WHEN** entries only share names, sizes or MD5 checksums
- **THEN** they do not form verified duplicate groups and the empty state explains the evidence requirement

#### Scenario: Many groups or paths
- **WHEN** a user pages through groups or expands a group larger than one page
- **THEN** all paths remain reachable exactly once in stable order for that snapshot, with no silent switch to a newer scan

### Requirement: Identify the destination of confirmed losses
The confirmed missing heading SHALL name the active target libraries, with selected folder scope visible nearby. Unresolved paths SHALL remain separate.

#### Scenario: Reverse the comparison
- **WHEN** Envy is compared against NAS and then reversed
- **THEN** “Missing files (on NAS)” becomes “Missing files (on Envy)” in both file and folder views

#### Scenario: Combined targets
- **WHEN** NAS and Next are the targets
- **THEN** the heading reads “Missing files (on NAS and Next)” and describes absence from their combined scope

### Requirement: Nord-inspired appearance
The web app SHALL use Nord-inspired colors throughout Light, Dark and System modes, preserve saved preferences and pair status colors with labels or icons.

#### Scenario: Switch appearance
- **WHEN** a user switches modes or changes the system appearance while System is active
- **THEN** backgrounds, navigation, controls, charts and findings use the appropriate palette with readable contrast and visible keyboard focus
