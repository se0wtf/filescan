## Purpose

Help the owner locate items on disconnected drives and investigate a migration through a responsive private web interface.

## ADDED Requirements

### Requirement: Overview and operations
The dashboard SHALL show every library, its last scan date or never-scanned state, status, lightweight counts, indexed and unique verified size, duplicates, unhashed items and errors. The interface SHALL expose Libraries, Compare, Search, Activity and Settings, including manual server scan controls and live progress.

#### Scenario: Mixed availability
- **WHEN** a new, a disconnected and an actively scanning library exist
- **THEN** all appear with distinct scan information and the active server scan can be paused, resumed or cancelled

#### Scenario: An older inventory arrives today
- **WHEN** a laptop uploads an inventory collected last week and the server has no newer snapshot
- **THEN** the dashboard shows last week's scan date and distinguishes any displayed upload time from it

### Requirement: Browse one library
Browsing SHALL show one selected library snapshot at a time with breadcrumbs, a lazily expanded directory tree, aggregated sizes and counts, sortable entries, path copying, scoped search and file details including matching copies and history.

#### Scenario: Offline explorer
- **WHEN** an external drive has been disconnected since scanning
- **THEN** switching snapshots and opening folders works entirely from the inventory without initiating a comparison

### Requirement: Global search
Global search SHALL support Ctrl+K, filename fragments and wildcards, path, extension, hash, size, date, library and current or historical presence. Results SHALL identify last observation and links to matching copies.

#### Scenario: Recover a filename
- **WHEN** toto.txt was present in one retained snapshot and disappeared from the latest complete scan
- **THEN** historical search reveals the original path, library and last observation while current search excludes that occurrence

### Requirement: Investigate missing files first
Comparisons SHALL default to missing files in red, show modified files in orange, and pair colours with text and symbols. Provide filters, sorting, file and folder views with counts and bytes, grouping by library, directory or extension, side-by-side details and matching paths. Display coverage by distinct content count and bytes. Reversible acknowledgements SHALL affect only the current frontend comparison session.

#### Scenario: Investigate uncertain paths
- **WHEN** a report contains both confirmed missing content and missing paths with unresolved content
- **THEN** the default view shows a separate “Missing path, content unknown” section beside confirmed losses and preserves separate totals at folder level

#### Scenario: Change the view without changing scope
- **WHEN** switching from the missing-file list to the folder tree and expanding a folder
- **THEN** preserve the selected snapshots and filters, show missing file counts, bytes and coverage by folder, and link each result to its source path and available target evidence

#### Scenario: Acknowledge a folder
- **WHEN** a user acknowledges a missing folder or file without providing a reason
- **THEN** the user can hide, show or undo it, actual coverage is unchanged and a fresh comparison has no acknowledgements

### Requirement: Accessible operation
The English interface SHALL support light, dark and system themes, keyboard navigation, visible focus, reduced motion, readable contrast and mobile layouts. Large result sets MUST be requested in bounded pages.

#### Scenario: Keyboard and touch
- **WHEN** using a narrow viewport or keyboard alone
- **THEN** users can reach filters, understand statuses without colour, inspect long paths and navigate results without losing controls
