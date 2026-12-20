# M13 verification

Local Linux AMD64, Docker Compose v5.8.1. All fixtures were synthetic.

- `make release-test` passed. The tag cases covered main, stale main, tags, invalid tags, latest, deletions, unrelated pushes, PRs and dispatches. Simulated Docker and GitHub commands verified the two digest inputs and prevented promotion after a failed second build or a changed main tip.
- The pull-only Compose test used a local image with registry pulls disabled. It checked the required source, default loopback binding, tag and port overrides, non-root UID, read-only mount and unchanged source, health, adjustable default retention, locked override and persistence after recreation. The archive install, backup and recovery test also passed.
- `sh tests/arm-image.sh` passed under QEMU with a scan and HTTP search. The documented S3 override parsed with Compose and the sample TOML loaded without credentials or network requests to S3.
- Actionlint, Bash syntax checks, strict OpenSpec validation and whitespace checks passed.

## First publication

No registry writes or production deployment were performed locally. Confirm that GitHub accepts the workflow token and publishes both digests under latest after merge. Enable public visibility once, then verify the anonymous pull and manifest using the Docker guide. On the first release, verify the exact version tag and unchanged latest digest.
