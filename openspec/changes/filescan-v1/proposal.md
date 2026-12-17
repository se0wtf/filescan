# FileScan V1

**Draft for owner review.** Implementation requires explicit approval of this proposal, the [design](design.md), capability scenarios, [acceptance plan](acceptance.md) and [tasks](tasks.md).

Review the [discovery record](discovery.md) for the 88 answers behind this draft. The [glossary](../../../GLOSSARY.md) defines the terms used here. OpenSpec is the canonical source of requirements.

## Why

With roughly 40 TB spread across drives, the owner needs to know which files are missing from the new NAS and where a file was last seen. A renamed photo can be safely present, while a file at its original path may have changed. Remote backups sometimes supply only names, sizes or checksums. FileScan must show what the available evidence proves.

## What Changes

- Build a searchable, read-only inventory for locally attached and remote storage. Keep history when drives disconnect.
- Run locally or on a NAS. After a normal scan finishes locally, the configured CLI automatically uploads every pending inventory, including scans collected offline. Unconfirmed files remain queued.
- Show missing files first in reversible comparisons between sets of snapshots, with one snapshot per selected library on each side. Keep probable matches separate from verified content.
- Verify behavior with generated real files, isolated Docker services, browser journeys and scale tests. Measure SQLite performance on ten million synthetic entries in M1.

## Capabilities

### New Capabilities

- `library-scanning`: Identify libraries, inventory regular files and S3 objects safely, and retain differential snapshots.
- `inventory-transfer`: Scan offline, resume and authenticate uploads. Retries produce one snapshot per scan.
- `coverage-comparison`: Account for evidence, copies, paths, differences and uncertainty across libraries.
- `inventory-exploration`: Browse one snapshot, find files across drives and investigate missing files in the browser.
- `installation`: Operate standalone or centrally, configure storage and protect application data.

| Behavior contract | Requirements | Scenarios |
|---|---:|---:|
| [coverage-comparison](specs/coverage-comparison/spec.md) | 4 | 16 |
| [installation](specs/installation/spec.md) | 3 | 6 |
| [inventory-exploration](specs/inventory-exploration/spec.md) | 5 | 8 |
| [inventory-transfer](specs/inventory-transfer/spec.md) | 4 | 11 |
| [library-scanning](specs/library-scanning/spec.md) | 6 | 16 |

### Modified Capabilities

None. This is the first change.

## Impact

One Go executable includes the CLI, HTTP service and compiled React frontend. SQLite stores inventory data on local disk. The browser assumes a private network. S3 access is limited to listing and metadata.

**Permanent read-only boundary**

FileScan never writes to, renames, copies into or deletes from monitored storage. Removing a library affects FileScan records only. A FileScan database backup contains the catalog. Recovering a file still requires access to a stored copy.

Outside V1 are multiple FileScan server profiles, schedules, remote agents, saved comparisons and reports, persistent acknowledgements, result exports, a dedicated duplicate explorer, physical redundancy reports, library groups and tags, object version browsing, external checksum manifests, CLI search and comparison, PostgreSQL, Windows and macOS binaries. No production deployment is part of this change.
