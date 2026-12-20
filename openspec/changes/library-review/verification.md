# Library review verification

Tested on Linux amd64 with generated files, temporary catalogs and the embedded web app. No personal storage or live S3 credentials were used.

## Acceptance

1. Duplicate paths. The original build returned HTTP 404 for the new route. The finished API lists groups and paths on separate cursor pages. Tests cover a disconnected drive, historical snapshots, pruning, two groups with three additional paths, shared inodes, a subsequent quick scan and S3 metadata without BLAKE3. Browser checks cover the dashboard link, expansion, path copying and file details.
2. Scope. The previous comparison API returned HTTP 400 for valid folder selections. Tests now exercise nested roots, similarly named siblings, exact and content matches, out-of-scope candidates, selected totals and reversal. A failed read in another folder leaves a confirmed absence intact. Including the affected folder makes that absence unresolved.
3. Identity. Tests reject a shared snapshot even via latest, allow historical comparisons and reject invalid, empty, null or missing selections. Different roots with identical relative paths retain both observations. A single target instance leaves one independent source copy short. Raw byte paths that render identically can be selected separately.
4. Missing files. Playwright checks a single destination, combined destinations, file and folder views and reversal. Missing paths with unknown content keep a separate heading.
5. Appearance. Inspected light and dark screenshots for desktop and mobile layouts. The browser suite checks saved appearance, keyboard navigation, reduced motion, long paths, page width, browser errors and serious or critical axe violations. Automated checks do not constitute a full manual accessibility audit.

## Commands

- `make build` and `make lint` passed.
- `go test -race ./...` passed for all ten packages with tests.
- `make -o build test` reused the built CLI and passed 13 integration scripts and two web unit tests. The expanded comparison and S3 scripts also passed independently.
- Playwright passed all 32 Chromium tests across desktop and mobile viewports. After refining the scope label, retaining folders on snapshot changes and adding clipboard verification, all 16 comparison tests passed again on the final build.
- `openspec validate library-review --strict` and `git diff --cached --check` passed.
