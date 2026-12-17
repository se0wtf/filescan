# FileScan

FileScan helps an owner find files across disconnected storage and determine how much of a collection is accounted for elsewhere.

## Language

### Storage and history

**Library**:
A named collection rooted at one filesystem location or one bucket and optional prefix. A **Library** keeps its identity when its drive is disconnected or mounted elsewhere.
_Avoid_: Disk, backup, scan

**Relative path**:
The sequence of names from the **Library** root to an item, including its filename. Two items can share a filename and have different **Relative paths**.
_Avoid_: Absolute path, mount path

**Scan scope**:
The portion of a **Library** eligible for observation under the selected root, hidden-file policy and exclusions.

**Scan**:
One attempt to observe a **Library** within a recorded **Scan scope**. A completed **Scan** can still have unreadable items.
_Avoid_: Snapshot, upload

**Inventory**:
The observations, evidence and errors collected by a **Scan**. A portable **Inventory** can be delivered later without the original drive.
_Avoid_: Backup of file contents

**Pending inventory**:
A completed **Inventory** awaiting confirmation of delivery. It remains pending even if the original drive has been disconnected.

**Snapshot**:
A retained view of a **Library** from one completed **Scan**. The observation time can precede the time the **Inventory** arrives.
_Avoid_: Live filesystem, backup copy

**Entry**:
One regular file or object observed at a **Relative path** in a **Snapshot**. Different **Entries** can contain identical **Content**.

**Content**:
The bytes of a file or object, independent of its name and location.

**Copy**:
A distinct stored instance of **Content**. Several names for the same underlying file represent one **Copy**.

### Comparison

**Source**:
The set of **Snapshots** whose contents the owner wants to account for, with one observation per selected **Library**.
_Avoid_: Permanent source of truth

**Target**:
The set of **Snapshots** searched together for matching **Entries**, with one observation per selected **Library**. Reversing the comparison exchanges **Source** and **Target**.

**Verified match**:
Evidence of identical **Content** from matching primary fingerprints, even when **Relative paths** differ.

**Checksum match**:
Agreement on size and a reliable secondary whole-file checksum. This evidence is weaker than a **Verified match**.

**Probable match**:
Agreement on size and either **Relative path** or filename without conclusive fingerprints. More than one **Entry** may qualify.
_Avoid_: Verified copy

**Modified**:
A finding that the **Target** holds different **Content** at the expected **Relative path**. The original **Content** may also have a **Verified match** elsewhere.

**Missing path, content unknown**:
A finding where the expected **Relative path** is absent and the evidence cannot establish whether the same **Content** is present elsewhere. Its count is separate from **Missing content**.

**Missing content**:
**Source** content with enough evidence to establish its absence from the selected **Target** scope.
_Avoid_: Missing path, deleted everywhere

**Unverified**:
A finding where available evidence cannot establish coverage or absence. An unreadable location may leave **Content** unverified.

**Content coverage**:
The extent to which each distinct source **Content** has a **Verified match** anywhere in the **Target**. Repeated source occurrences count once.

**Copy coverage**:
The extent to which distinct target **Copies** account for the required number of source **Copies** of each kind of **Content**.

**Exact structure**:
A comparison mode that also requires the expected **Relative paths** and filenames for the required **Copies**. Additional **Target** entries are allowed.

**Acknowledgement**:
A temporary review marker on a finding in one comparison. It has no bearing on the evidence or measured coverage.
_Avoid_: Exclusion, resolution
