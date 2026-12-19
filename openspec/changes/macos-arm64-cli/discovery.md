# M12 discovery

The owner selected Apple Silicon macOS only for the new CLI target. The immediate goal is to benchmark and scan an APFS drive through a Thunderbolt enclosure using macOS native filesystem access. The NAS stays on Linux. Intel Macs and Windows are outside M12.

M11 merged in 2943263. Cross-compiling it for darwin/arm64 failed on Linux-specific filesystem calls. A native port must preserve read-only traversal, identity checks, locks, output protection and benchmark safety.

Independent client catalogs currently assign separate library UUIDs. The receiver checks the filesystem key, relative path, inode and kind for existing imports. A shared physical drive alone does not establish a shared library identity.

## Owner responses

- Q93 and Q99 select explicit association with one chronological NAS history. The owner knows drives by name. Display names for recognition and use the selected UUID for linking. Never merge by name alone.
- Q94 includes APFS, HFS+, exFAT and mounted network shares. Prioritize native APFS. Network scans default to metadata only.
- Q95 hashes cover regular file data only. Ignore resource forks, extended attributes and Finder metadata.
- Q96 provide an unsigned filescan-darwin-arm64.tar.gz artifact and first-launch instructions. Signing and notarization are deferred.
- Q97 retain the full client workflow. Server and S3 scans remain on Linux.
- Q98 add native Apple Silicon CI alongside Linux. Cover generated read-only APFS images, Unicode and case handling, remounts and Linux inventory interoperability.
- Q100 keeps independent incremental baselines and checkpoints per computer. Each client hashes eligible files on its first incremental scan.
- Q101 allows authenticated remote library discovery with the existing ingest credential. Return only IDs, names, storage types and last scan dates. This narrow exception to the V1 ingestion-only rule needs an explicit OpenSpec delta. No browsing or file access through this credential.
- Q102 uses Unicode normalization in path comparisons. Preserve the observed names, case and distinct entries. Handle collisions explicitly.
- Q103 requires an online connection for the initial link. Subsequent scans may run offline and upload later.
- Q105 allows explicit confirmation that different paths represent the same logical root. Each computer independently validates its own registered filesystem and root on subsequent scans.
- Q106 retrieves the latest completed scan's exclusions and hidden-file policy during authenticated linking. Show them for confirmation and save them locally. This extends the token scope only for linking. The Q101 list response remains unchanged.
- Q104 selects B with prevention. If this computer already created B, link future scans to A and retain B's independent history and queued inventories. Before new registration, offer to link a similarly named NAS library when online. Preserve offline operation.

Q93–106 are settled. The owner approved the M12 proposal, specification, design, acceptance criteria and implementation tasks.
