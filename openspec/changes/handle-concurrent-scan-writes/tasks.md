## 1. Regression coverage
- [x] 1.1 Reproduce the interruption with synchronized synthetic CLI processes and establish the no-delay control (AC1).
- [x] 1.2 Add failing tests for resumed publication, exhaustion, interruption, output and error classification (AC2–5).

## 2. Catalog and CLI
- [x] 2.1 Implement bounded, context-aware transaction acquisition for active CLI checkpoints and publication. Verify budget accounting and connection reuse (AC1–5).
- [x] 2.2 Propagate cancellation, retain pending batches and prevent cleanup from restarting expired waits. Preserve ownership checks and single publication (AC1–5).
- [x] 2.3 Coordinate interactive wait notices and timeout guidance with progress and output modes (AC2–4).

## 3. Verification
- [x] 3.1 Document simultaneous scans, wait limits and resume behavior.
- [x] 3.2 Run build, lint, unit, race and CLI integration checks. Record results for AC1–5 and platform limitations. Revalidate OpenSpec.
