# M12 · Apple Silicon CLI and shared drive history

Approved by the owner after [discovery](discovery.md).

## Why

The same Thunderbolt drive can be scanned from Linux through APFS-FUSE and natively from a MacBook. The owner needs a comparable worker benchmark and one NAS timeline without writing identifiers to the drive. The current Linux binary depends on Linux filesystem interfaces and separate catalogs generate unrelated UUIDs.

## What Changes

- Deliver a native macOS ARM64 client with the existing Linux client commands and read-only protections. Keep the NAS, web service and S3 scans on Linux.
- Let both clients list remote libraries and explicitly associate a validated local folder with an imported NAS library. Confirm the latest scan filters once, then scan offline.
- Offer a link before creating a similarly named library. If a duplicate already exists, preserve its history and pending uploads. Only future scans use the chosen destination.
- Compare canonically equivalent Unicode names across platforms while keeping original names and case.

## Capabilities

### New Capabilities

- `macos-client` covers native scanning, benchmarking, packaging and testing.
- `library-linking` covers authenticated discovery, explicit root association and subsequent delivery.

### Modified Capabilities

- `installation` extends the ingest credential solely for library discovery and linking.
- `coverage-comparison` adds collision-safe Unicode comparison keys.

## Impact

Go filesystem and locking code, CLI, Linux receiver, local and NAS SQLite migrations, comparison queries, CI and documentation. Existing Linux inventories remain valid. Deploy the updated receiver before linking. No history merge, automatic device matching, continuous filter synchronization, Intel Mac, Windows client, Developer ID distribution or notarization.

Review [design](design.md), [acceptance](acceptance.md) and [tasks](tasks.md) together. The V1 and M11 documents remain unchanged.
