# M10 scale measurements

These are synthetic Linux VM observations. Storage capacity alone cannot predict performance on a 40 TB collection. File count, names, repeated content, retained changes and the mix of drives all affect the result. The host did not expose a verifiable physical SSD. A10 reference-host qualification remains open.

## Reproduce

Use the [release test environment](m10-verification.md) and a dedicated local filesystem with free space for both the catalog and scratch databases. Run from the repository root as an unprivileged user. The generator creates its own fixtures under `bin/` and removes them on exit. Allow additional room for SQLite sorting, WAL growth and the filesystem itself.

```sh
make setup build
go build -o bin/sqlitebench ./cmd/sqlitebench
bin/sqlitebench -rows 10000000
python3 -B tests/throughput.py
for rows in 100000 1000000 10000000 50000000
do
  python3 -B tests/scale.py --rows "$rows" --plans
done
```

The [generator](../tests/scale.py) initializes schema 6 and library identities through real offline scans, then replaces the seed entries with synthetic rows in 10,000-row batches. Python SQLite 3.40.1 builds the fixture with journaling disabled during generation, restores all secondary indexes and switches back to WAL. Generation rates measure bulk SQL. The service uses the regular embedded SQLite 3.54.1 driver, HTTP handlers and comparison worker. For the 10M run the same seed and exercise functions ran in separate Python processes, with the temporary directory kept between stages.

Seed 83 offsets deterministic synthetic digest keys. Each of two libraries gets half the rows, 1,000 files per directory, three-digit basenames, 4,096 bytes per entry and one trigram per basename. The last tenth repeats the first tenth. The target replaces the preceding tenth at the same paths. Each library therefore has nine distinct contents per ten entries and eight of those nine survive. The short names and synthetic hashes limit extrapolation to real inventories.

The driver measures a fresh server start, the first call per route, then nearest-rank p95 over 30 further calls on loopback including JSON decoding. The first call can benefit from OS caches. There was no machine reboot or forced cache eviction. One client checks 50-item pages, distinct search identities across two pages, file size and total counts. During the background comparison a third library performs two full scans with a 4 MiB stream limited to 1 MiB/s and a small edit. The driver searches during both scans, records progress event arrival times and checks that retention leaves just the new snapshot. Timing includes other jobs sharing the VM, including browser, packaging and emulation work. Runs overlap, so changes in elapsed time cannot be attributed solely to one code change.

## M1 repeat

The [unchanged M1 workload](benchmark-m1.md) produced every expected result. The [stdout and plans](m10/baseline.txt) show a 108.81 s load at 91,906 rows/s, 124.91 s for indexing, 834,613,248 table bytes, 838,905,856 additional index and statistics bytes and 214,424 KiB peak RSS. The concurrent writer committed 268,000 rows at 5,573 rows/s. WAL length reached 899,099,392 bytes.

| Query | Expected and observed | Idle | With writer |
|---|---:|---:|---:|
| Digest hit | 2 | 0.666 ms | 11.443 ms |
| Digest miss | 0 | 0.100 ms | 5.958 ms |
| Substring count | 5,000 | 2.961 s | 3.693 s |
| Distinct contents | 4,500,000 | 2.412 s | 2.419 s |
| Missing distinct contents | 500,000 | 18.817 s | 39.810 s |

The baseline counts all substring matches by scanning one library's path index. The app uses the trigram and entry indexes for the first page. The baseline uses a covering index for both digest probes and the correlated missing-content lookup. It omits application history, file metadata, copy allocation and path findings.

## Real-file throughput

[CLI output](m10/throughput.jsonl) covers independent generated files on the local VM disk with fixture generation excluded. The [workload](../tests/throughput.py) uses seed 83, a random block per file and repeated 1 MiB blocks for the large stream. It times the complete offline command including inventory creation and checks the exact byte counts. The maximum child high-water mark was 32,928 KiB. No physical USB or network speed is inferred.

| Workload | Full | Incremental, unchanged |
|---|---:|---:|
| 10,000 × 4 KiB | 34.993 s, 285.8 files/s | 11.035 s, 906.2 files/s |
| 1 × 1 GiB | 9.318 s, 109.9 MiB/s | 0.453 s |

Both unchanged runs read zero content bytes.

## Integrated comparison

The first runs on [100K](m10/100k-before.jsonl) and [1M](m10/1m-before.jsonl) returned the expected counts, but the missing list required a joined count and full result ordering for each page. Warm filter p95 reached 509.867 ms and 4,696.380 ms respectively. The 1M result missed the one-second target. M10 adds a path-ordered table to the per-comparison scratch database. It records only missing, unresolved-path and modified entries. File pages select matching IDs before fetching full details. Folder metrics still consider the entire population. No persistent migration is required.

| Entries | Table bytes | Index bytes | Generation + index time | Bulk rows/s |
|---|---:|---:|---:|---:|
| [100K](m10/100k.jsonl) | 65,892,352 | 54,312,960 | 5.27 + 3.10 s | 18,979 |
| [1M](m10/1m.jsonl) | 660,541,440 | 544,006,144 | 37.75 + 37.48 s | 26,493 |
| [10M](m10/10m.jsonl) | 6,599,327,744 | 5,450,117,120 | 277.66 + 646.33 s | 36,015 |

The query plans [matched at all three sizes](m10/plans.txt). Filename lookup starts with the trigram primary key then the entry rowid. Digest lookup uses `blake3_lookup`. Folder enumeration bounds the path range and joins `entry_version`. Digest ordering and folder grouping still use temporary B-trees.

Route timings below are **first call / warm p95** in milliseconds. Startup is a single process launch through the listening message. Search uses `083`, folder uses `d000000`, detail uses its file `083` and filtering asks for 50 missing files ordered by path.

| Rows | Startup | Dashboard | Search | Folder | File | Filter |
|---|---:|---:|---:|---:|---:|---:|
| Target, warm | — | <2,000 | <1,000 | <500 | <500 | <1,000 |
| 100K | 33.2 | 10.1 / 20.8 | 286.2 / 30.8 | 14.3 / 40.0 | 1.8 / 3.1 | 7.2 / 38.4 |
| 1M | 27.4 | 20.1 / 5.5 | 442.5 / 41.5 | 54.3 / 31.4 | 2.1 / 3.1 | 51.6 / 81.1 |
| 10M | 23.0 | 65.5 / 22.3 | 665.5 / 33.7 | 38.4 / 30.8 | 2.1 / 5.0 | 249.6 / 234.0 |

| Entries | Verified | Missing | Modified | Comparison | Server peak KiB | Scratch bytes | WAL bytes |
|---|---:|---:|---:|---:|---:|---:|---:|
| 100K | 40,000 | 5,000 | 5,000 | 35.42 s | 52,796 | 140,791,055 | 556,232 |
| 1M | 400,000 | 50,000 | 50,000 | 354.73 s | 55,272 | 1,457,939,057 | 527,392 |
| 10M | 4,000,000 | 500,000 | 500,000 | 2,553.84 s | 55,128 | 14,723,438,842 | 609,792 |

Counts matched at all three sizes. Missing contents and modified paths overlap in this workload. Adding them would double count losses. The two searches during scans took 31.1 and 147.1 ms at 100K, 36.7 and 10.5 ms at 1M and 19.6 and 8.6 ms at 10M. Scan progress arrived at intervals of 0.990–1.005 s. Warm route timings for 1M and 10M were inside the numerical targets on this VM. These are HTTP measurements and exclude browser rendering.

The 10M job took 950 s to read the selected snapshots, 458 s to index them, 656 s to match, 372 s to assign copies and 117 s to summarize. Reading snapshots was the largest single cost. The scratch database is per comparison. Simultaneous jobs and completed reports still available for review can consume substantially more disk. Broad searches, other sorts and aggregate folder reports can be more expensive than the measured routes.

The sampler polls Linux VmHWM, comparison files, open unlinked temporary files and WAL lengths every 200 ms. Peaks describe the server process and logical file sizes. Short-lived disk spikes can fall between samples. These measurements exclude the OS page cache and fixture generator. The generator's peak RSS was 151,816 KiB for 100K and 288,860 KiB for 1M. The separate 10M generator reached at least 288,524 KiB in /proc. Server memory stayed below 56 MiB through 10M for this workload. The synthetic rows do not model very large connected groups of hard-link aliases.

## 50M stress run

The [initial preflight](m10/50m-preflight.jsonl) predicted 130,217,607,500 logical bytes from the 100K run and stopped with 114,110,267,392 physical bytes available. The Btrfs mount uses transparent Zstandard compression, so the estimate alone could not establish a disk failure. The [updated harness](../tests/scale.py) at `6dff821` monitors actual free space during loading and comparison with 1 GiB reserved for clean shutdown.

The [first generation attempt](m10/50m-sort.txt) populated 50,000,000 rows in 911.18 s. The first index build failed with `sqlite3.OperationalError: database or disk is full`. A separate strace probe with a forced external sort showed SQLite creating its sort file on the 1 GiB tmpfs at `/tmp`. The generator had imported SQLite before setting `SQLITE_TMPDIR`. Deferring the import moved the sort file to the disposable catalog directory, confirmed by repeating the probe.

The [retry](m10/50m.jsonl) used the corrected generator at `7e66836`. Loading took 770.06 s, about 64,930 rows/s. The process stopped after the first five indexes, including `blake3_lookup`. On resume the fixture matched its last recorded length, 47,499,464,704 bytes. The recovery script compared existing index definitions with a fresh schema from the release executable and built the seven remaining indexes from that schema. Their build took another 1,054.94 s. The indexed catalog occupied 60,483,604,480 bytes. The resumed generator peaked at 288,192 KiB. These timings exclude the interruption and some work on the unfinished index.

The entry count was 50,000,000. I interrupted a supplemental `PRAGMA quick_check` after more than an hour, so there is no full integrity result for the resumed fixture. A read-ahead helper used during that check stopped before API measurements. The [query plans](m10/plans.txt) matched the smaller runs. For this host, `chattr +c` on the disposable Btrfs directory enabled compression for newly created scratch files before the service started. For reproduction on a larger disk the command above runs all phases together without a manual resume.

The server started in 22.7 ms. The dashboard, search, folder and detail routes took 9.4, 37.2, 9.4 and 1.4 ms respectively on first use and 1.7, 7.1, 16.4 and 2.2 ms at warm p95. The stress run had fewer competing tasks than the smaller runs. Searches during ingestion took 8.5 and 10.1 ms. The two scans emitted progress at 1.000–1.003 s intervals. The full comparison took **3 h 06 min 19 s**. It returned the expected 20,000,000 verified contents, 2,500,000 missing contents and 2,500,000 modified paths. The missing list took 2,316 ms on first use and 1,211 ms at warm p95 over 30 requests. This exceeds the one-second target used for 1M and 10M. The 50M dataset is a stress case.

| Phase | Seconds |
|---|---:|
| Read snapshots | 3,034.5 |
| Build scratch indexes | 1,445.4 |
| Match evidence | 3,817.5 |
| Assign copies | 2,080.9 |
| Summarize | 801.0 |

Peak server RSS was 68,388 KiB, scratch reached 74,221,731,103 logical bytes and the WAL reached 630,392 bytes. The catalog and scratch together required about 134.7 GB of logical space for a single comparison. Plan for additional headroom without relying on compression.

## What the measurements establish

On this VM the measured routes met the warm latency targets through 10M indexed entries. The 50M run established correct counts for the generated overlap and a slower missing list. The largest costs were matching evidence and reading snapshots. The file list still computes filtered totals for every page. These observations cover the generated workload and do not establish an entry limit, a supported library count or a guarantee for a particular NAS.
