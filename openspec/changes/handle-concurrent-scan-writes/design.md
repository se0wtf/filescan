# Design and discovery decisions

## Scope

The owner requested a proposal after successfully resuming an interrupted scan. The recovery path worked. The failure to address is an active job exiting during transient contention. The time limits below are proposed defaults pending review.

SQLite WAL allows a single writer. The catalog uses immediate transactions and a five-second busy timeout. Job.Stage flushes at 256 records or after one second when a record arrives. Job.publish applies the snapshot, prunes history, refreshes statistics and queues the inventory in one transaction. Independent library claims allow those operations to overlap across processes. The standalone inventory export precedes that transaction.

## Wait at the transaction boundary

1. Pass the CLI scan context through staging, flushing and publication. Use a shared catalog helper for acquiring the immediate write transaction at these boundaries. Keep the existing behavior for server jobs and other catalog clients.
2. Retry only a driver-classified SQLite BUSY result from transaction acquisition, before any transaction body runs. Include SQLite waiting and backoff in one monotonic 120-second budget per acquisition. Use short busy waits and cancellable capped backoff. Limit each attempt to the remaining budget. Scope any timeout adjustment to the acquired connection and restore it before reuse. Avoid holding a pooled connection during backoff.
3. Retain the pending batch and apply backpressure to the scanner. Do not restart hashing or emit records again. Recheck cancellation and current job ownership after acquiring the transaction. Preserve root checks, empty-result safeguards and existing rollback behavior.
4. Execute the body once. Never replay a statement, commit, file link, export or upload on an ambiguous failure. Preserve the underlying error. A deadline on acquisition must not cancel an already acquired transaction during normal publication.
5. On timeout or interruption during the wait, stop retrying. The CLI currently calls Flush again on scan errors. Ensure that cleanup cannot start another wait or publish a failed job. Preserve committed checkpoints, release resources and clean up temporary output. Uncommitted work may need rereading. Explicit cancellation retains its existing discard semantics.

## Feedback and recovery

After five seconds of contention, show one waiting notice per blocked acquisition on interactive stderr, including during finalization. Coordinate with progress rendering. Preserve quiet mode, machine-readable streams and exit conventions. On exhaustion identify the busy catalog and show the actual scan ID with the resume command. Never count contention as a file error.

## Trade-offs

Two minutes allows substantial headroom over the reproduced seven-second delay while bounding stalls. It is not a measured upper bound for large publications. A persistently busy catalog still requires resume. A global timeout increase would delay unrelated operations. Serializing whole scans would prevent concurrent reads from independent drives. Splitting publication across commits would compromise snapshot consistency.
