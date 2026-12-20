## ADDED Requirements

### Requirement: Concurrent CLI scan writes
Active CLI scans and resumes of different libraries sharing a local catalog SHALL tolerate temporary SQLite writer contention when acquiring a checkpoint or publication transaction. Each acquisition SHALL have one interruptible 120-second wait budget. The CLI MUST preserve bounded buffering, per-library exclusion and atomic snapshot and inventory publication.

#### Scenario: Another library publishes during a checkpoint
- **WHEN** a checkpoint encounters a busy writer for seven seconds and then obtains the lock
- **THEN** the scan continues without manual resume, duplicate output or a file error
- **AND** each successful job publishes exactly one complete snapshot and queues exactly one inventory

#### Scenario: A resumed scan waits to publish
- **WHEN** a resumed scan cannot acquire its publication transaction for more than five seconds
- **THEN** the interactive terminal indicates the wait without changing machine-readable output
- **AND** if the lock becomes available within budget the scan publishes once

#### Scenario: The wait expires
- **WHEN** the acquisition budget expires before the transaction starts
- **THEN** the CLI exits unsuccessfully with actionable resume guidance and preserves committed checkpoints
- **AND** the previous snapshot remains current and the blocked job publishes no inventory

#### Scenario: The operator interrupts a wait
- **WHEN** the operator interrupts the waiting scan with Ctrl-C
- **THEN** the CLI stops waiting promptly, leaves the job resumable and does not interfere with the other library

#### Scenario: An unrelated failure occurs
- **WHEN** acquisition fails for a non-busy reason or an error occurs after the transaction starts
- **THEN** the contention policy propagates the failure without replaying the transaction
