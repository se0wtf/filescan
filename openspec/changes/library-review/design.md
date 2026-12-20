# Design and discovery

## Current behavior

The dashboard subtracts distinct BLAKE3 and size pairs from verified path count. The comparison Duplicate finding answers a different question about matches across sides. Folder navigation in a finished comparison filters displayed results after the engine has already used the full snapshots.

## Duplicate browsing

Link Duplicates to a view pinned to the card's snapshot ID. Query the same current or historical proof and entry intervals used for that inventory. Never substitute newer proof for a quick scan. Page groups by descending path count then size and digest. Expand each group to page its members in original path order. Use the existing snapshot API namespace with a duplicates collection and member lookup by digest and size. Reuse path encoding and details navigation. Stop with a refresh prompt if retention removes the snapshot.

Show “3 paths · 2 duplicates” with each full library-relative path. Do not designate a canonical original. Hard-link paths remain visible to reconcile the dashboard, with shared identity indicated where known. Do not infer reclaimable space. No live filesystem access.

## Owner decisions on folder selection

Add optional `folders` to each comparison choice, for example `{"library_id":"A","folders":["Photos","Videos"]}`. Omission means whole library. Reject explicit empty lists, absolute paths and traversal. Use the snapshot browser to choose roots, show removable selections and provide an explicit whole-library reset. A snapshot change requires revalidation.

Resolve and canonicalize roots within the same catalog read snapshot as the job. Collapse descendants on component boundaries. Keep the V1 shared-snapshot restriction. Even non-overlapping folders require different scans across sides. Resolve latest before testing for conflicts and explain the restriction in the picker. Preserve existing behavior for requests without folders.

Restrict extraction before matching. Keep relevant ancestor errors and exclusions visible so incomplete observation never becomes confirmed loss. Report selected totals separately from original snapshot totals. Save the original path for display, filters, acknowledgements and history. Use the suffix below each chosen root for comparison, preserving Unicode handling. Combine roots as a union without pairing by position. Keep equal suffixes as distinct entries and retain ambiguity and independent-copy checks. Reverse by swapping the fixed sides.

Build the missing heading from resolved destination names in the active direction. Show selected roots immediately beneath it so absence is clearly limited to the comparison. Preserve the separate unknown section.

## Owner decision on appearance

Use Polar Night for dark surfaces, Snow Storm for light surfaces, Frost for links and selection, and Aurora red and orange for missing and modified findings. Adjust shades for contrast. Keep Light, Dark and System preferences. Use shared CSS tokens for controls, diagrams, charts and badges. Retain layout and navigation conventions.
