# Hide paths design

## Owner decisions

- Q110 accepts multiple case-sensitive patterns. Documents/* covers the entire top-level tree, **/Documents/* covers that folder at any depth and *.tmp matches filenames anywhere.
- Q111 stores preferences per library in the browser with a visible indicator and Clear all.
- Q112 counts visible duplicate paths and drops groups with fewer than two.
- Q113 chooses display-only comparison filtering. A hidden copy still proves coverage.
- Q114 adds Hide this folder with undo.
- Q115 keeps scans, exclusions, snapshots and global search independent.

## Approved defaults

Share one rule list across both screens and all snapshots of a library. Key local storage by library ID within the current origin. In multi-library reports label each list with its library. Clear all applies to that list. When storage is unavailable keep session changes in memory and explain the limitation.

Match original slash-separated library paths even under selected comparison roots. Combine rules by OR. A pattern without a slash matches a basename. Patterns with slashes start at the library root. A single star matches within a component, a whole double-star component spans zero or more directories, and a trailing slash-star covers all descendants. Treat other characters literally. Reject empty, absolute and traversal rules with useful feedback. Store shortcut selections as literal folder prefixes with component boundaries so names containing stars cannot broaden a rule. Offer the shortcut on folder rows and file parent folders. Undo removes only the newly added rule.

## Query behavior

Send rules transiently with result requests. Keep them out of saved jobs and server preferences. Validate limits and syntax server-side. Use bounded matching and parameterized queries. Keep the existing unfiltered query path. Reset pagination and expanded results on edits and discard stale responses.

Apply duplicate rules before grouping, ordering and paging groups and members. Label visible counts separately from the dashboard's original total. Distinguish an empty filtered view from a snapshot with no duplicates.

Apply Compare rules after matching and copy assignment, before result pagination and folder aggregation. Filter each row by its owning library and original path. Filter candidate paths independently by their own library, indicating when evidence is hidden. Keep visible source findings even if every candidate is hidden. Preserve job totals, coverage, warnings, acknowledgements and selection scope. Label overall totals and filtered lists clearly so hiding every missing file cannot imply full coverage. Reversal follows library IDs. Changing rules reuses the completed job.
