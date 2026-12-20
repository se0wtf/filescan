# Keep concurrent CLI scans running during catalog writes

Owner approved the proposal, design, spec delta, acceptance criteria and tasks on 2026-12-20.

## Why

Two full scans of separate external libraries shared a local catalog. After about seven hours one queued its inventory and the other stopped with SQLITE_BUSY after reading 2.26 TB. Resume reused saved work but required manual intervention. The logs do not identify the lock holder.

In a synthetic two-process reproduction, holding one scan in publication for seven seconds caused the other to fail with the same error. Both completed without the delay. The interrupted process subsequently resumed using 13 saved checkpoints. One worker per process still allows simultaneous catalog writes.

## What Changes

- Let active CLI scans and resumes wait up to two minutes per blocked checkpoint or publication write. Continue automatically when the writer releases the catalog within that budget.
- Keep waits interruptible, report sustained contention in the terminal and give a resume command if the wait expires.
- Preserve per-library exclusion, bounded memory, checkpoint validation and atomic publication.

## Capabilities

### Modified Capabilities

- `library-scanning` gains requirements for concurrent writes during active CLI scans and resumes.

## Impact

CLI scan execution, local catalog transaction acquisition, tests and user documentation. No schema, inventory format, command syntax, worker defaults, server policy or upload changes. Startup, registration and acquiring a job before scanning remain outside this fix.
