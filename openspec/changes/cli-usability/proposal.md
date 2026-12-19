# M11 · CLI usability, scan estimates and worker benchmarks

Approved by the owner for M11. Based on first-use feedback against merged M10.

## Why

A first-time user supplied a UUID to register an external drive. The error offered no recovery. Help did not distinguish required arguments from optional settings or explain where the server stored the ingest token. Operators need diagnostic levels without exposing credentials.

A large external scan can take hours. The terminal gives no indication of how much work remains. The owner observed different scan rates with four and eight workers on APFS-FUSE, but the samples covered different data and durations.

## What Changes

- Give every CLI command its own help and examples. Show the shortest first scan and explain metadata-only scans.
- Explain unknown library IDs, conflicting roots and remounts. Add a read-only local library listing.
- Announce the private ingest token file location at server startup. Add leveled diagnostics using zerolog.
- Display human-readable totals and average throughput in interactive scans and resumes. Keep exact byte counters in JSON.
- Estimate interactive scan and resume progress using a compatible snapshot when possible, and a metadata pass otherwise. Allow `--no-estimate`.
- Offer an explicit read-only benchmark for comparing worker counts on a mounted drive. Keep worker selection manual.

## Capabilities

### New Capabilities

- `cli-usability` covers terminal discovery, actionable errors, safe operational logging, long-scan progress and benchmark guidance.

## Impact

CLI, server startup, filesystem traversal, catalog reads, Go dependencies, packaging tests and installation guide. Existing catalog identity, upload authentication, exit codes, stdout records and read-only protections remain in force. No schema, web or HTTP changes.
