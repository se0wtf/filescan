# Hide paths verification

On 2026-12-21 the Linux worktree used generated inventories and local browser profiles only.

- Strict OpenSpec validation, build and lint passed.
- `make test` passed 11 Go packages under the race detector, 14 Python suites and two web unit tests. Tests cover wildcard depth, case, malformed paths, literal stars, cursor isolation, visible duplicate counts, member pagination, original paths under selected roots, hidden evidence and reversal across content, copy and exact modes.
- The full Chromium run passed 34 desktop and mobile cases. A subsequent focused run included the extra browser-isolation and snapshot scenario, covering four cases across both layouts. Playwright checked console and request failures, keyboard access, horizontal overflow and serious or critical axe violations. Desktop and mobile screenshots were inspected.
- Rule storage is local to the browser. The shortcut is omitted for byte-encoded paths that cannot be represented faithfully in UTF-8. Filtered reviews require matching paths during reads. Large-catalog latency was not benchmarked.
