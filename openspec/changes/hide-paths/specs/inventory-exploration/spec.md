## ADDED Requirements

### Requirement: Remember hidden paths per library
Duplicates and Compare SHALL share case-sensitive hide rules per library in the current browser, show active rules, allow individual removal and Clear all, and support Hide this folder with Undo. Rules SHALL leave inventories, scanning, browsing and global search unchanged.

#### Scenario: Combine patterns
- **WHEN** Documents/* and *.tmp are active
- **THEN** Documents/a/b.jpg and Photos/a.tmp are hidden while Backup/Documents/a.jpg and documents/a.jpg remain visible

#### Scenario: Match every depth
- **WHEN** **/Documents/* is active
- **THEN** Documents/a and Backup/Documents/sub/a are hidden and Documents-old/a remains visible

#### Scenario: Edit a preference
- **WHEN** a folder is hidden for A and the browser reloads Compare after leaving Duplicates
- **THEN** the rule remains active for A, leaves B alone and can be cleared without rescanning

### Requirement: Count visible duplicate paths
Duplicates SHALL calculate groups and duplicate counts from visible members before pagination and leave the dashboard total unchanged.

#### Scenario: Hide two of three copies
- **WHEN** three paths share verified content and the user hides one then a second
- **THEN** the group shows two paths and one duplicate after the first edit and disappears after the second
