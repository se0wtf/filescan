# Install FileScan on Linux

Choose the archive matching `uname -m`. Use amd64 for x86_64 and arm64 for aarch64. Extract the archive in an empty directory outside all libraries. The binary includes SQLite and the web app. The Dockerfile copies that same binary, so build it on a machine matching the archive. Keep the installation directory private.

## Native binary

Run as a dedicated unprivileged user with read access to the source files. Choose a persistent, writable directory on local storage for state. Mount the NAS source read-only. Check the mounts before running a scan.

```sh
./filescan version
export FILESCAN_DATABASE="$HOME/.local/share/filescan/filescan.db"
export FILESCAN_ROOTS=/mnt/photos
./filescan serve
```

Open http://127.0.0.1:8080. Under **Add library** choose the configured server folder and run a scan. Keep the same environment for administration commands. Put several absolute roots in `FILESCAN_ROOTS` separated by colons. The embedded web app has no login. Limit access to a trusted device or VPN. The ingest token protects uploads, remote library discovery, scope review and root links.

## Docker Compose

For the prebuilt GHCR image, use the [pull-based Compose guide](https://github.com/se0wtf/filescan/blob/main/docs/docker.md). The following steps build from the downloaded archive.

Install Docker Engine and Compose v2 or later. In the extracted directory, create a private `.env` file with an absolute path on the Docker host. This directory must exist and be readable by UID 65532. Check that the intended drive is actually mounted there.

```dotenv
FILESCAN_SOURCE=/mnt/photos
FILESCAN_BIND=127.0.0.1
FILESCAN_PORT=8080
```

```sh
docker compose -p filescan up --build --wait
docker compose -p filescan ps
docker compose -p filescan exec -T filescan filescan version
```

The service mounts the source at `/source` read-only. Select **/source** in the web app. The named volume `filescan_state` holds the database, ingest token, inventories and scratch files. Keep this volume on local storage. Do not mount it over NFS or SMB. Monitor free space during large comparisons. Keep the project name stable across upgrades. Stop the service with `docker compose -p filescan stop`. Removing volumes deletes the catalog.

The default port is local to the Docker host. For VPN access, use a private HTTPS reverse proxy or bind to the specific VPN interface and restrict the port to trusted clients. Avoid a wildcard host address. Keep secrets out of the build directory. If S3 is needed, mount the server configuration read-only at `/state/.config/filescan/config.toml` and provide its configured credential variables to the running service.

## Laptop connection

At startup, the server logs the absolute path of the private ingest token file and the hidden-prompt command. Check the terminal or run `docker compose -p filescan logs filescan`. The token value stays in the owner-only file (mode 0600) alongside the database with suffix `.token`. In Compose it is `/state/filescan.db.token`. Transfer it to the laptop over a private channel. Never paste the value into a command or shell history. Use the hidden prompt or supply it to this process only with Bash tracing disabled.

```bash
FILESCAN_INGEST_TOKEN="$(< /private/path/ingest.token)" ./filescan connect https://filescan.home
./filescan scan /mnt/drive-a --type external --name Drive-A
./filescan status
```

Alternatively run `./filescan connect https://filescan.home` and enter the token at the hidden prompt. Scans deliver completed inventories automatically after connection. An offline scan stays on the laptop until a later delivery.

## Scanning large drives

Run `./filescan help scan` for options. On the first scan, omit `--library` and let FileScan generate an ID. Check `./filescan libraries` for local IDs and last scan dates. If a known ID fails, check the mount and database before trying again. The default external scan reads each new file once to calculate both digests. Use `--mode quick` for metadata only.

Interactive scans use the latest compatible totals or count eligible files before scanning. Use `--no-estimate` on scan or resume to skip that work. The ETA covers scanning only. Rates use decimal MB/s. JSON preserves numeric byte counters.

Try `./filescan benchmark /mnt/drive-a` before choosing `--workers`. It reads real file prefixes, including on network mounts, with up to 512 MB per trial across at most eight trials. It never writes to the source, registers a library or uploads data. Cache effects and the mix of files can change the result. The suggestion applies only when you pass it to the scan command.

Operational logs go to stderr, human-readable on a terminal and JSON when redirected. Usage errors remain readable text. Set `--log-level`, `FILESCAN_LOG_LEVEL` or TOML `log_level` in that priority order. Choose `debug`, `info` (default), `warn` or `error`. At warn or error the startup token path is suppressed.

## Backup, update and recover

Save a database backup using a new filename while the server is online. Store a separate protected copy off the NAS. Back up the private token and configuration separately. Preserve pending inventories and upload state if recovery of unfinished transfers matters. A database backup contains sensitive filenames and hashes.

```sh
# Native
./filescan backup "$HOME/filescan-before-update.db"

# Compose
docker compose -p filescan exec -T filescan filescan backup /state/before-update.db
docker compose -p filescan cp filescan:/state/before-update.db ./before-update.db
```

Stop the old service. Keep the old binary and backup. Extract the new matching archive into a fresh directory, preserve the environment and mounts, then repeat the startup command there. For Compose retain the same project name and copy your private `.env`. Check the reported version, library IDs, pins, search results and latest scan dates before allowing new scans.

For native recovery stop the service and run `./filescan restore "$HOME/filescan-before-update.db"`. Use `--database /fresh/local/catalog.db` for a new destination. A fresh installation creates a new token unless the original private token file is restored before startup. Reconnect any affected clients.

For Compose, with the backup already in the state volume, run

```sh
docker compose -p filescan stop filescan
docker compose -p filescan run --rm --no-deps filescan restore /state/before-update.db
docker compose -p filescan up --wait
```

For a fresh state volume, build the image from the extracted archive and stream the external backup into the volume as the service user. Use a new backup filename if the volume already contains `recovered.db`.

```sh
docker compose -p filescan build
docker compose -p filescan run --rm --no-deps -T --entrypoint sh filescan -ec \
  'umask 077; cat > /state/recovered.db' < ./before-update.db
docker compose -p filescan run --rm --no-deps filescan restore /state/recovered.db
docker compose -p filescan up --wait
```

If validation fails, preserve the original database and sidecars. Retry with a known good backup and compatible binary at a fresh path. To roll back a migration, restore the pre-update backup using the prior binary.
