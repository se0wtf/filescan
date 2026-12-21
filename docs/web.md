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

## See every duplicate path

Open **Duplicates** on a library card. Each group shares one BLAKE3 hash and file size in the displayed snapshot. A group with three paths contributes two duplicates. Expand the group to see all three paths, including the example used for its heading. Select any path for file details or use **Copy path**. The first path is simply first in byte order. Hard links share storage, so the duplicate count cannot predict how much space deleting a path would free.

## Hide paths during review

Open **Hide paths** in Duplicates or a completed comparison. Add one pattern at a time under the library name. Any matching rule hides a path. Patterns are case-sensitive and use the original path from the library root, even when comparing selected folders.

| Pattern | Hidden paths |
|---|---|
| `Documents/*` | Everything below the top-level Documents folder, including nested files |
| `**/Documents/*` | Everything below any folder named Documents |
| `Photos/*/raw/*` | Everything in raw folders one level below Photos |
| `*.tmp` | Filenames ending in .tmp anywhere |

**Hide this folder** hides the folder or a file’s parent by literal name, even if it contains a star. **Undo** reverses the last addition. Open **Hide paths** to remove individual rules or **Clear all** for one library. This browser remembers rules across snapshots and both views. The server receives them with result requests. They never alter scans, inventory browsing or global search.

Duplicates counts only visible paths and drops groups with fewer than two. Dashboard counts stay unchanged. Compare keeps the original coverage, findings and tab totals. A hidden destination copy still counts. Open file evidence to see how many matching paths are hidden. Use folder selection before running a comparison to restrict which files can prove coverage.

## Compare drives with the NAS

1. Open **Compare**. Under **Source**, check the drives with files you expect to find. Under **Target**, check the NAS or any combination of backups. You can unplug the drives after their inventories reach the server.
2. Keep **Latest** or choose a capture by date and scan ID. Pick at most one snapshot of each library per side. To compare a drive over time, select two different captures of that drive.
3. Leave **Whole library** selected or use **Choose folders** separately for each library. Check one or more folders and select **Apply folders**. Use the chevron to browse deeper. A parent includes all subfolders. Changing the snapshot retains your chosen folders. If a folder is absent from the new snapshot, remove it or choose another snapshot before comparing.
4. Choose **Run comparison**. Open **Snapshot dates and scope** to confirm the roots, scan modes, hidden-file policy, exclusions, errors and capture dates. **Reverse** checks the same snapshots in the other direction. Refreshing with the toolbar or switching modes keeps the original snapshots. Use **New comparison** to include more recent scans.

With **Photos** selected on Envy and **Backup** on NAS, `Photos/2025/a.jpg` and `Backup/2025/a.jpg` have the same comparison path. Results retain the original inventory paths. **Missing files (on NAS)** means the file is absent from the selected target scope. A copy elsewhere on NAS cannot satisfy this comparison. With several targets, the heading names the combined selection. **Reverse** swaps the selected scopes and updates the heading.

**Content coverage** accepts one verified copy anywhere in the combined target selection. **Copy count** checks for enough independent copies. **Exact structure** also requires the expected relative paths and filenames. The percentages always count distinct source contents with BLAKE3 evidence, once by count and once by bytes. Unhashed files are shown separately. A zero denominator has no percentage. Check the overall status even when the hashed subset shows 100%.

### Investigate a gap

| Finding | What to check |
|---|---|
| Missing files | Red minus symbols mark confirmed losses within the scanned scope. The list counts paths. The coverage summary counts each distinct content once. |
| Missing path, content unknown | The expected path is absent, but limited metadata or a scan error leaves the content unresolved. These paths have their own totals. |
| Modified | An orange file symbol marks different bytes at the expected location. Open the path to check whether the original survives elsewhere. A file can be both modified and missing. |
| Exact match or different path or filename | BLAKE3 and length agree. Open the file to see matching locations, verification times and reused hashes. |
| Checksum or probable match | Whole-file MD5 and length give checksum evidence. A relative path or filename and size alone give probable evidence. Ambiguous results have several candidates. Neither kind increases verified coverage. Clear **Show probable matches** to hide weak candidate paths. |
| Duplicate or extra | Duplicates repeat source content. Extras are unmatched target entries under the chosen mode. Reverse to investigate them from the other side. |

Use **Finding** to inspect specific results, including scan errors, exclusions or strict mode deficits. The strict lists can overlap confirmed losses. Filter by library or enter an extension including the dot and select **Apply**. The summary describes the full comparison. Each section shows its filtered totals. Use **Sort or group** to group files by library, directory or extension. **Folders** preserves filters and shows coverage within each folder before filtering by finding. Expand a folder and then **files in** that folder to inspect direct entries.

**Acknowledge** marks a file or a whole folder in this comparison. A folder covers descendants, even those outside the current filter. **Hide acknowledged** hides reviewed rows on each page. Clear it to see them again, then use **Undo** or **Undo all**. Neither coverage nor pagination changes. Leaving Compare, reloading the browser or starting a new comparison clears these marks. Server results expire after 30 minutes or a restart. Rerun the comparison if it expires.

## Add a library and run a scan

- **Server folder** — Configure absolute roots at server startup, for example `filescan serve --roots /fixtures/nas:/fixtures/network`. Keep the database outside these roots. In **Add library**, enter a name, choose local, external or network storage and select a configured folder. Exclusions take one pattern per line.
- **S3** — [Configure a named connection](s3.md) on the NAS. In **Add library**, select **S3 bucket**, the connection, a bucket and an optional prefix. Credentials stay on the server. Scans only read metadata.
- **Laptop drive** — Run a [local CLI scan](../README.md#send-inventories-to-the-nas). A connected client uploads automatically at completion. To import a standalone inventory, choose **Import inventory**, select the `.filescan` file and enter the server ingest token. If you renamed the file, supply the original scan ID from the CLI output. FileScan checks the file and uploads it in chunks. To resume, choose the same file and enter the token again. A repeated upload returns the original receipt.

Select **Scan** for a server library. Local and external scans default to incremental hashing. Network drives default to quick metadata scans. Hidden files and folders are excluded by default. Use **Activity** to follow progress, pause, resume or cancel. The previous snapshot stays available while a scan runs. If a populated library appears empty, verify the mount before accepting the replacement. Cancel to leave the last snapshot current.

## Understand the dashboard

**Last scan** is the capture time. **Uploaded** records later delivery. A completed scan describes the recorded inventory and says nothing about whether the drive is connected today.

**Indexed size** sums file sizes at every path. **Verified files** counts paths with current BLAKE3 evidence. Within each library, **Unique verified** counts each distinct verified content once by size and BLAKE3. **Duplicates** counts additional verified paths, including hard links. S3 checksum evidence and unhashed paths remain separate. Open **Compare** for coverage across libraries.

**Settings** shows the server and default snapshot retention. Higher-priority configuration locks the default and shows its source. Use **Manage library** to override retention, confirm a remount, disable scans and uploads, or remove the library. Changing a library's retention or unpinning can prune snapshots immediately. Removing a library also removes pinned history. These actions leave source files and objects untouched.
