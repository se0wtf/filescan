# Acceptance criteria

Use synthetic inventories only.

1. A disconnected library with three matching paths and another pair shows three duplicates across two groups. All five paths are accessible, copyable and linked to details. Other libraries, different sizes, quick scans and MD5-only evidence do not inflate counts. Verify hard links, paging, snapshot replacement and pruning.
2. Select multiple folders independently per source and target, including nested and similarly named siblings. Check totals, candidate lists, uncertainty, extra and missing findings, reverse and all comparison modes. Out-of-scope evidence cannot satisfy coverage. Omitted folders preserve whole-library behavior.
3. Reject a shared scan even for disjoint folders or implicit latest. Allow different scans of the same library. Reject invalid or vanished roots. Compare different root names with equal suffixes, including collisions, without losing original paths or counting one target copy twice in copy mode.
4. Verify “Missing files (on NAS)” and “Missing files (on NAS and Next)” in both file and folder views. Reverse and check the new target names and selected roots. Unknown content stays separate.
5. Verify Light, Dark and System on desktop and mobile, saved choice, keyboard access, reduced motion and long paths. Require WCAG AA text contrast, distinguishable focus and statuses, no clipped controls, console errors or new accessibility violations.
