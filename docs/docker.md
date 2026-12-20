# FileScan with Docker Compose

Use Docker Engine and Compose v2 or newer on a Linux AMD64 or ARM64 host. Docker selects the architecture automatically. Use the same Compose project name across updates so the catalog stays attached.

## Start the server

Save [compose.yaml](../compose.yaml) and [.env.example](../.env.example) together in a private directory on the NAS. No checkout or local build is required. With a fresh directory, run

```sh
umask 077
cp .env.example .env
```

Edit `.env` and set `FILESCAN_SOURCE=/mnt/photos` to an **existing absolute directory** on the host. Confirm the right disk is mounted and UID 65532 can read it. Leave the other defaults for a first install.

```sh
docker compose config --quiet
docker compose pull
docker compose up -d --wait
docker compose ps
docker compose exec -T filescan filescan version
```

Visit [the dashboard](http://127.0.0.1:8080) on the host and add **/source**. The web interface has no login. For remote access, use a private HTTPS reverse proxy or bind to the NAS VPN address and restrict the port to trusted clients. Keep the port off the public internet.

The container runs as UID/GID 65532 with a read-only root filesystem and read-only source. Keep the named volume `filescan_state` on local storage. It holds the database, private token and working files. Do not place SQLite on SMB or NFS. Do not run `docker compose down -v` unless you intend to delete that state.

## Environment reference

Compose substitutes values from your shell and `.env` into the YAML. Shell values win. Only the settings mapped under `environment` or supplied by the image enter the service. FileScan uses the first nonempty value in this order — command flag, environment, TOML, built-in default. Image defaults also take precedence over TOML.

| Compose input | Default | Meaning |
|---|---|---|
| `FILESCAN_SOURCE` | Required | Host folder mounted read-only at `/source`. A missing folder causes startup to fail. |
| `FILESCAN_TAG` | `latest` | Exact published version tag or the moving main build. |
| `FILESCAN_BIND` | `127.0.0.1` | Host interface. Use a specific VPN address for private remote access. |
| `FILESCAN_PORT` | `8080` | Free TCP port on the host, 1–65535. |

| FileScan setting | Compose default | Meaning |
|---|---|---|
| `FILESCAN_DATABASE` | `/state/filescan.db` | SQLite path inside the container. Keep it on persistent storage. The token path appends `.token`. |
| `FILESCAN_ROOTS` | `/source` | Colon-separated absolute allowed directories inside the container. For example, `/source/photos:/source/docs`. Additional disks require separate read-only bind mounts. |
| `FILESCAN_LISTEN` | `0.0.0.0:8080` | Fixed internal address in Compose. Change the host port with `FILESCAN_PORT`. If changing the internal port, update the mapping and health check together. |
| `FILESCAN_RETENTION` | Empty | Defaults to 10 snapshots per library. A positive integer or `-1` for unlimited locks the dashboard setting. Leave empty and omit TOML retention to allow dashboard edits. |
| `FILESCAN_LOG_LEVEL` | Empty | Defaults to `info`. Also accepts `debug`, `warn` and `error`. The latter two suppress startup token path guidance. |
| `FILESCAN_SCAN_DIR` | Empty | CLI scan and resume inventory directory. Defaults to `/state/.local/share/filescan/scan` in the container. |
| `FILESCAN_INGEST_TOKEN` | Unset | Client-only input to `filescan connect`. The server generates its own token. Use the [hidden prompt](install.md#laptop-connection). |

The image sets `HOME=/state` and `TMPDIR=/state`. The Linux defaults for `XDG_CONFIG_HOME` and `XDG_DATA_HOME` are `/state/.config` and `/state/.local/share`. Configuration and saved CLI connections live under `$XDG_CONFIG_HOME/filescan/`. The explicit database path overrides the XDG data default. To change these four paths, edit the service environment and keep writable locations on persistent storage.

## Optional TOML and S3

Use TOML for global exclusions and named S3 connections. There is no `FILESCAN_CONFIG` or `FILESCAN_EXCLUDE` variable. For a configuration file outside the image, place a readable `config.toml` beside Compose. For example, for an S3-compatible provider, replace the endpoint and region below.

```toml
exclude = [".DS_Store"]

[s3.photos]
endpoint = "https://s3.example.com"
region = "us-east-1"
access_key_env = "PHOTOS_ACCESS_KEY"
secret_key_env = "PHOTOS_SECRET_KEY"
# session_token_env = "PHOTOS_SESSION_TOKEN"  # for temporary credentials
singlepart_etag_md5 = false
```

Only enable `singlepart_etag_md5` if the provider guarantees MD5 for eligible single-part objects. Keep credentials outside TOML. Create `compose.override.yaml` alongside the base file.

```yaml
services:
  filescan:
    command: ["serve", "--config", "/etc/filescan.toml"]
    volumes:
      - type: bind
        source: ./config.toml
        target: /etc/filescan.toml
        read_only: true
        bind:
          create_host_path: false
    environment:
      - PHOTOS_ACCESS_KEY
      - PHOTOS_SECRET_KEY
      # - PHOTOS_SESSION_TOKEN
```

Provide the named variables through a private runtime environment before starting Compose. The names are configurable. No AWS credentials are needed for filesystem scans. Avoid sharing rendered Compose output or container inspection data. The ingest token authorizes uploads, remote library discovery, scope review and root links. Never supply it to this service as an S3 credential.

## Upgrade and recover

Pin `FILESCAN_TAG` to a published Git tag for repeatable installs. Before updating, record the current image digest, save the existing configuration and token privately and take a [catalog backup](install.md#backup-update-and-recover). Preserve pending inventories separately.

```sh
docker compose images
# After backing up, edit FILESCAN_TAG if pinned.
docker compose pull
docker compose up -d --wait
docker compose exec -T filescan filescan version
```

Check the library IDs, latest scans and pins. For rollback after a schema upgrade, stop the service, select the previous image and restore its matching pre-upgrade backup before starting it. Use the recovery commands in the installation guide, replacing the local build step with `docker compose pull`.

## Publishing for maintainers

After the Linux tests pass, pushes to `main` publish `ghcr.io/se0wtf/filescan:latest`. A Git tag such as `v1.2.3` or `v1.2.3-rc.1` publishes that exact tag only. Use up to 128 ASCII letters, digits, underscores, dots or hyphens, beginning with a letter, digit or underscore. The tag `latest` is reserved. Protect release tags and restrict who can push them. PRs and manual checks never publish. Publishing does not update a running NAS.

The workflow uses the repository token with package write access only for publication. On the first successful push, the package owner must open **GitHub profile → Packages → filescan → Package settings → Change visibility** and select **Public**. GitHub [creates packages private and makes the public change irreversible](https://docs.github.com/en/packages/learn-github-packages/configuring-a-packages-access-control-and-visibility). This one-time step is required before anonymous installs.

Verify both Linux platforms and anonymous access with an empty Docker configuration. Substitute a version tag to verify a release.

```sh
docker buildx imagetools inspect ghcr.io/se0wtf/filescan:latest
empty=$(mktemp -d)
docker --config "$empty" pull ghcr.io/se0wtf/filescan:latest
rmdir "$empty"
```
