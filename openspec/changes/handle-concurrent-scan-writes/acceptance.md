# Acceptance criteria

Use only synthetic roots, a temporary local catalog and offline delivery. Synchronize on lock ownership and the blocked operation so timing alone cannot produce a passing test.

1. Run two CLI processes with distinct libraries, full mode and one worker each. Hold A in publication while B attempts a checkpoint for at least seven seconds. Release A. Both exit successfully without resume. Compare paths, sizes and digests against fixtures. Each has one snapshot and one queued, readable inventory, no duplicate records and no contention-related file errors. Repeat without delay as a control.
2. Block a resumed job at publication for seven seconds. Verify one interactive waiting notice after five seconds, automatic completion and a single publication. Verify quiet, JSON and redirected output contracts. Confirm buffered work stays bounded while blocked.
3. Exercise an exhausted budget at both boundaries with a controlled clock or shortened test policy. Verify the production default is 120 seconds, cleanup does not reset it, exit is nonzero and the error gives the correct resume command. Verify no partial output, new snapshot or outbox entry for that job. Resume after release, reuse matching committed checkpoints and rehash changed files.
4. Interrupt a blocked job with SIGINT while the writer remains active. Require exit within two seconds of the signal, preserved committed work and successful subsequent resume. Verify the other job completes independently.
5. Verify non-busy acquisition errors, transaction-body errors and commit failures never trigger replay. A second scan of the same library remains excluded. Verify connection settings are restored and existing server and cancellation behavior still passes.
