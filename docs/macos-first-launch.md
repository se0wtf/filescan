# FileScan on Apple Silicon macOS

FileScan M12 delivers a native macOS ARM64 client for read-only file inventories. The NAS service, web interface and S3 scans remain Linux-only.

## Requirements

- Apple Silicon Mac (M1, M2, M3, M4 or later)
- macOS 13 Ventura or later
- The Thunderbolt/USB drive mounted and readable

## First Launch

1. Extract the archive:
   ```sh
   tar -xzf filescan-darwin-arm64.tar.gz
   ```

2. The binary is unsigned (Developer ID signing and notarization are deferred). On first launch, macOS Gatekeeper may block it. To proceed:
   - Right-click `filescan` and select **Open**, then click **Open** in the dialog.
   - Or run: `xattr -d com.apple.quarantine filescan` before first launch.

3. Verify the binary:
   ```sh
   ./filescan version
   # FileScan M12 (inventory format ...)
   ```

## State Paths

| Purpose | Default Path |
|---|---|
| Catalog database | `~/.local/share/filescan/filescan.db` |
| Scan inventories | `~/.local/share/filescan/scan/` |
| Configuration | `~/Library/Application Support/filescan/config.toml` |
| Saved connection | `~/Library/Application Support/filescan/connection.json` |

Set `XDG_DATA_HOME` and `XDG_CONFIG_HOME` to absolute paths to override these base directories. The `--database` and `--config` flags select individual files.

## Connecting to a NAS

The NAS must run the Linux FileScan service (M12 or later) with the updated receiver deployed before linking.

```sh
# Save the server URL and ingest token
./filescan connect https://filescan.home
# Enter the ingest token at the hidden prompt, or set FILESCAN_INGEST_TOKEN

# List eligible remote libraries
./filescan libraries --remote

# Link a local folder to a remote library
./filescan link /Volumes/BigSpeedy --library "LIBRARY_UUID"

# Review and confirm the inherited filters, then scan
./filescan scan /Volumes/BigSpeedy --offline
```

## Supported Filesystems

| Filesystem | Support | Default Mode |
|---|---|---|
| APFS | Native | incremental |
| HFS+ | Native | incremental |
| exFAT | Native | incremental |
| SMB | Mounted share | quick (metadata only) |
| NFS | Mounted share | quick (metadata only) |

## Read-Only Guarantee

FileScan never writes to scanned sources. It opens files read-only, does not follow symlinks, skips nested mounts, and verifies file identity before and after reads. No markers, caches or metadata are written to the source.

## Limitations

- The `serve` command is not available on macOS (Linux-only).
- S3 scans are not available on macOS (Linux-only).
- Cross-machine checkpoint transfer and retrospective reconciliation are not supported.
- Intel Macs and Windows are not supported.
