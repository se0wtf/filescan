## ADDED Requirements

### Requirement: Select comparison folders
Each source and target selection SHALL default to the whole snapshot and allow one or more recursive folder roots. Only selected evidence SHALL contribute to matching, coverage, missing and extra files, candidate paths, copy counts and summaries. The interface SHALL distinguish scope from subsequent result filters.

#### Scenario: Match outside the target scope
- **WHEN** the only target copy is outside the chosen folders
- **THEN** it contributes no match or candidate and the report identifies the restricted scope

#### Scenario: Multiple roots
- **WHEN** Photos, Photos/Trips and Videos are selected
- **THEN** include descendants of Photos and Videos once each and exclude Photos-old

#### Scenario: Different root names
- **WHEN** comparing Photos/2025/a.jpg against Backup/2025/a.jpg with Photos and Backup selected
- **THEN** compare 2025/a.jpg for exact path matching while displaying both original paths and preserving evidence and copy rules

#### Scenario: Selection becomes invalid
- **WHEN** a supplied folder is invalid or absent from the resolved snapshot
- **THEN** reject the selection before computing coverage and never silently broaden it

#### Scenario: Different folders from one scan
- **WHEN** Photos and Archive are selected on opposite sides from the same resolved scan, including through latest
- **THEN** reject the comparison and explain that different scans are required even for separate folders

#### Scenario: Different scans of one library
- **WHEN** Photos and Archive come from different completed scans of Envy on opposite sides
- **THEN** allow comparison and preserve each scan and its chosen folders on reversal
