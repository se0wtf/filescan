# Design and discovery

## Context
The owner requested latest on master, versions on Git tags and a comprehensive Compose example. The repository default is main. Current CI builds and tests both Linux architectures and packages a non-root Alpine image.

## Goals / Non-Goals
Reuse the tested binaries, preserve read-only source mounts and support a NAS without a compiler. No release creation, automatic NAS upgrades or new environment settings in the binary.

## Approved decisions
- Use ghcr.io/se0wtf/filescan. Public pulls are required. Document the one-time owner visibility change after initial publication and verify anonymous access.
- After Linux build and test success, publish a single multi-platform image using the same commit's tested binaries. Only the publishing job receives packages write access via GITHUB_TOKEN. Include source and revision metadata. Never expose registry credentials to PR jobs.
- Main pushes update latest. Reject stale builds before promotion. Tag pushes publish the exact Git tag, including any v prefix or prerelease suffix. Accept Docker-compatible tags only, reserve latest and reject invalid tags with a clear message. No floating version aliases. PRs, branch deletions, other branches and manual test runs never publish.
- Add a standalone pull-based Compose file and .env.example beside the archive tooling. Default to latest with explicit version pinning, loopback binding, required existing read-only source path, persistent local /state, non-root execution and the existing runtime protections. Keep the port mapping and health check consistent with the server listener.
- Explain required and optional values, defaults, host versus container paths, valid formats, precedence, retention locking and upgrade/rollback. Cover image selection, FILESCAN_SOURCE/BIND/PORT, FILESCAN_DATABASE/LISTEN/ROOTS/SCAN_DIR/RETENTION/LOG_LEVEL, HOME, TMPDIR, XDG_DATA_HOME and XDG_CONFIG_HOME. Explain config TOML, optional S3 credential references and client-only FILESCAN_INGEST_TOKEN separately. No secrets in examples or mandatory credentials for local drives.

## Risks / Trade-offs
Moving latest can require database migration. Document backups and version pinning. Git and Docker tag syntax differ. Reject unsafe mappings to avoid publishing the wrong version.
