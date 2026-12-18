# Browse a FileScan catalog

Open the [local dashboard](http://127.0.0.1:8080) or your private FileScan address. The Go executable includes the web app. Use a trusted network and HTTPS for remote access. The web app has no login. Anyone with access can see paths, start scans, change unlocked settings or remove catalog history. Import additionally requires the ingest token.

## Find a lost file

1. Press **Ctrl+K** or **⌘K**, or open **Search**. Enter `toto.txt` and press Enter. The default search looks at the latest snapshot of each library, including disconnected drives.
2. If the file is absent, choose **Include history** and submit again. Each result identifies the library, relative path, size and last matching observation. A historical result can be an earlier version of a file that still exists. Displayed times are local to the browser.
3. Open a path to inspect the scan date, file timestamps, digests and path history. Follow a **Current BLAKE3 match** to inspect another location with the same digest. Use **Back to previous file** to retrace your steps. Escape closes the dialog.
4. Use **Copy path** to copy the path relative to the library root. When clipboard access is unavailable, FileScan selects the text for manual copying. Non-UTF-8 paths can be copied as Base64 bytes.

Filename fragments ignore case. With wildcards the whole filename must match. Use `*` for any number of characters and `?` for one. For example, `report-??.pdf` matches `report-01.pdf`. **Filters** combines an exact library, case-sensitive path fragment, extension, byte limits, file modification dates in UTC and a full BLAKE3 or MD5 digest. The start date is inclusive and the end date is exclusive. See the [search syntax](exploration-api.md#search-syntax) for details.

## Browse a disconnected drive

In **Libraries**, choose **Browse** or open the library name. Select a retained snapshot by capture time and abbreviated scan ID. Expand the scan summary to see the full ID, scan scope and any errors.

Use the chevron to expand a folder in place. Select its name to enter it. Breadcrumbs lead back to the root. Folder sizes and counts include all indexed descendants. Select a column heading to sort, then select it again to reverse the order. The server pages directories, searches, snapshots and history in groups of up to 50. Use **Next** and **Previous** to move between pages.

A search inside a folder covers that folder and its descendants in the selected snapshot. **Back to folder** clears the search. Use **Pin snapshot** to keep an observation beyond normal retention. A quick scan carries no current hashes. Check a previous full or incremental scan if you need verified matches.

## Add a library and run a scan

- **Server folder** — Configure absolute roots at server startup, for example `filescan serve --roots /fixtures/nas:/fixtures/network`. Keep the database outside these roots. In **Add library**, enter a name, choose local, external or network storage and select a configured folder. Exclusions take one pattern per line.
- **S3** — [Configure a named connection](s3.md) on the NAS. In **Add library**, select **S3 bucket**, the connection, a bucket and an optional prefix. Credentials stay on the server. Scans only read metadata.
- **Laptop drive** — Run a [local CLI scan](../README.md#send-inventories-to-the-nas). A connected client uploads automatically at completion. To import a standalone inventory, choose **Import inventory**, select the `.filescan` file and enter the server ingest token. If you renamed the file, supply the original scan ID from the CLI output. FileScan checks the file and uploads it in chunks. To resume, choose the same file and enter the token again. A repeated upload returns the original receipt.

Select **Scan** for a server library. Local and external scans default to incremental hashing. Network drives default to quick metadata scans. Hidden files and folders are excluded by default. Use **Activity** to follow progress, pause, resume or cancel. The previous snapshot stays available while a scan runs. If a populated library appears empty, verify the mount before accepting the replacement. Cancel to leave the last snapshot current.

## Understand the dashboard

**Last scan** is the capture time. **Uploaded** records later delivery. A completed scan describes the recorded inventory and says nothing about whether the drive is connected today.

**Indexed size** sums file sizes at every path. **Verified files** counts paths with current BLAKE3 evidence. Within each library, **Unique verified** counts each distinct verified content once by size and BLAKE3. **Duplicates** counts additional verified paths, including hard links. S3 checksum evidence and unhashed paths remain separate. Use the [comparison API](comparison-api.md) for cross-library coverage until the M9 comparison screens arrive.

**Settings** shows the server and default snapshot retention. Higher-priority configuration locks the default and shows its source. Use **Manage library** to override retention, confirm a remount, disable scans and uploads, or remove the library. Changing a library's retention or unpinning can prune snapshots immediately. Removing a library also removes pinned history. These actions leave source files and objects untouched.
