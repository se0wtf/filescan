# Hide paths in Duplicates and Compare

Owner approved the proposal, design, spec deltas, acceptance criteria and tasks on 2026-12-21. Discovery decisions Q110–Q115 are recorded in the design.

## Why

Repeated folders such as Documents can obscure files worth reviewing. Users need to hide them without rescanning or losing evidence of a backup.

## What Changes

Add a browser preference per library with editable patterns, a folder shortcut, Undo and Clear all. In Duplicates, count only visible paths and omit groups with fewer than two. In Compare, hide paths from reports while preserving the original findings and coverage.

## Capabilities

### Modified Capabilities

- inventory-exploration covers path preferences and visible duplicate groups.
- coverage-comparison covers filtering a completed report.

## Impact

Web controls and read-only result queries, documentation and tests. Existing requests without filters keep their behavior. No inventory migration or changes to scans, global search, library browsing or matching.
