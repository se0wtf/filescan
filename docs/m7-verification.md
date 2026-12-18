# M7 verification

[Tasks 7.1 and 7.2](../openspec/changes/filescan-v1/tasks.md) build on merged M6 at `722ec01`. The [S3 guide](s3.md) covers configuration, API examples, evidence and request costs. All data and credentials were synthetic.

## A6 observations

| Case | Result |
|---|---|
| Multipart request audit | A separate setup identity created a two-part object in an isolated GoFakeS3 service. FileScan issued exactly one scoped ListObjectsV2 and one object HEAD. The recorder saw zero object GET requests, range requests or writes. FileScan reported zero content bytes read, recovered the rclone MD5 and left BLAKE3 empty. The audit passed both under the race detector and in Docker. |
| Scope and pagination | The server accepted `photos/` and `photos-old/` together. It rejected the bucket root and nested prefixes, including overlaps through a second connection. Two listing pages preserved a continuation token containing `+/=` and the relative filename `a +%é.jpg`. A file and directory with the same name remained separately browsable. |
| Metadata | The controlled service exercised conditional HEAD requests, concurrent workers, exclusions, directory markers, rclone timestamps with nanosecond precision and explicit whole-object MD5. Opaque and multipart ETags alone provided no digest. Enabling the provider guarantee skipped HEAD for a qualifying single-part ETag only. |
| Comparison | A real local scan compared against an S3 snapshot returned a checksum match for `renamed`, a probable match for `b.jpg` in another directory and a modified finding for `conflict`. None counted as verified. The S3 dashboard showed zero unique verified bytes. The network scan and comparison suites also exercised metadata-only scanning and digest conflicts. |
| Partial results | A HEAD returning 503 succeeded on retry. A 400 triggered a plain HEAD. A 403 retained the listing with a retryable issue. Contradictory checksums and a changed ETag left no accepted MD5. Earlier snapshot evidence remained searchable. |
| Incomplete listings | Three failed attempts on page two, a redirect toward an object and an inconsistent key count each left the prior snapshot current. Retrying after recovery published a complete listing. The request recorder rejected forbidden requests throughout. |
| Configuration | Restarting without credentials preserved browsing and prevented scanning. Changing the endpoint under a saved name blocked the scan before any provider request. Generated credentials did not appear in the checked API responses, logs or catalog. |

## Upgrade and regression checks

A separate upgrade check created two snapshots with the M6 executable, pinned the first and disconnected the source. Opening that database with M7 upgraded schema 5 to 6. Both snapshot exports were byte-identical to their M6 exports. Both pending uploads and the pin survived. SQLite reported no foreign key violations.

Run the checks from the repository root with the [build dependencies](../README.md#build-locally), Docker Compose, strace and QEMU user-mode ARM64 emulation.

```sh
make setup build
go mod verify
make check arm64
go test -json -race ./... >bin/race.log
for suite in install scan transfer comparison exploration s3
do
  python3 -B "tests/$suite.py" "$(command -v qemu-aarch64-static)" ./bin/filescan-arm64
done
openspec validate filescan-v1 --strict
git diff --cached --check
```

Lint, 26 Go race tests with zero skips, nine packaged Python suites, one React test, two Chromium journeys and Docker Compose passed. The Docker suite also checked 11 synthetic source files on read-only mounts. All six ARM64 suites passed under QEMU. Both Linux archives extracted to the same executable bytes as the tested builds.

## Limits

The disposable service and controlled HTTP responses exercise the request and evidence rules. Live Next compatibility, provider-specific ETag guarantees, billing and large-bucket throughput remain unverified. Keep the ETag option off for Next. No personal NAS, physical ARM64 device or 40 TB dataset was used. The Chromium checks cover the existing UI. S3 library registration and scan controls are available through the API in M7, with browser controls scheduled for M8.
