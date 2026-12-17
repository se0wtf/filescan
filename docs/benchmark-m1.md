# M1 SQLite baseline

The initial 10-million-entry run returned every expected count. The expensive operations were the full comparison and substring count. The latter scanned the selected library's entire path index. This run measures the proposed data layout directly, before implementing the search and comparison APIs.

## Reproduce

Run `make benchmark` from the repository root on a local disk with several GiB free. For a smaller correctness run, use `go run ./cmd/sqlitebench -rows 100000`. The program creates a temporary database under the working directory and removes it on exit. All names, timestamps, sizes and digests are synthetic.

The reference run used a Linux AMD64 VM on an AMD Ryzen Embedded R2514, quota of three CPUs, 5 GiB memory limit and local virtual disk. Go 1.26.12, modernc.org/sqlite v1.64.0 and SQLite 3.54.1. Other builds shared the host. Timings are single observations, unsuitable for estimating release p95 latency or physical drive throughput.

## Data and expected results

Seed 83 generates BLAKE3 key material independently of paths. Each library has 5,000,000 rows, 4,500,000 distinct contents and 500,000 repeated occurrences. The first library uses keys 0 through 4,499,999. The second shifts that range by 500,000. Their intersection contains 4,000,000 keys and either direction has 500,000 uncovered keys. Each thousandth path contains “holiday”. The binary checks these counts during both phases.

The table contains library number, path, byte count, modification time and digest. Secondary indexes cover library plus digest and library plus path. The initial import batches 10,000 rows per transaction and builds indexes afterward. In the concurrent phase a third library receives 1,000-row transactions while both indexes are present. A first committed batch signals the start of the read workload.

## Results

| Query | Expected and observed | Idle | During ingestion | SQLite plan |
|---|---:|---:|---:|---|
| BLAKE3 hit | 2 | 99.7 µs | 1.20 ms | Covering by_content lookup on both keys |
| BLAKE3 miss | 0 | 63.0 µs | 163 µs | Covering by_content lookup on both keys |
| Substring count | 5,000 | 1.287 s | 1.531 s | Covering by_path scan restricted to one library |
| Distinct digests | 4,500,000 | 1.069 s | 1.336 s | Covering by_content scan for one library |
| Missing distinct digests | 500,000 | 8.351 s | 10.811 s | Covering source scan and correlated target lookup on both keys |

- Initial load took 124.77 s, about 80,148 entries/s. Index creation, analysis and checkpoint took 63.50 s.
- The table occupied 834,613,248 bytes before indexing. Indexes and statistics added 838,905,856 bytes. These figures exclude retained history, MD5, application metadata and future search indexes.
- The concurrent writer committed 198,000 entries at about 14,123 entries/s. The WAL was empty after the initial checkpoint, reached 26,726,472 bytes after substring search and 594,425,392 bytes after the comparison. Samples describe file length, not live uncheckpointed bytes.
- Peak process RSS was 211,068 KiB, excluding the OS filesystem cache.

## Consequences for later milestones

Keep indexed digest lookups. Run comparisons in the background and measure reader lifetime, disk headroom and checkpoint progress during concurrent writes. A single long reader can hold back WAL recycling. Evaluate an indexed substring strategy against the path scan in M6. Measure first-page results separately from full counts. Repeat the workload against the integrated schema and measure warm p95 in M10.
