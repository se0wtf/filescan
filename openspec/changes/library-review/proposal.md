# Inspect duplicate paths and compare selected folders

Owner approved the proposal, design, spec deltas, acceptance criteria and tasks on 2026-12-20.

## Why

The dashboard counts extra paths with identical verified content but gives no way to inspect those groups. Filtering results by folder after matching still allows unrelated folders to satisfy coverage. The missing-files heading loses the destination when the user reverses a comparison. The owner also requested a Nord-inspired appearance.

## What Changes

- Open a snapshot's duplicate groups from the library count and show every path, including the first occurrence.
- Select one or several folder trees independently on both sides. Default to the whole library. Match paths relative to selected folders and continue requiring different scans across sides.
- Name the current destination in the missing-files heading, including after reversal.
- Refresh Light, Dark and System using the [Nord palette](https://www.nordtheme.com/docs/colors-and-palettes/).

## Capabilities

### Modified Capabilities

- `inventory-exploration` covers duplicate groups, review headings and appearance.
- `coverage-comparison` covers folder selection and the resulting evidence and totals.

## Impact

Read-only catalog queries, exploration and comparison APIs, web navigation, styles, documentation and tests. No source file operations, new scans, inventory format change or deletion workflow.
