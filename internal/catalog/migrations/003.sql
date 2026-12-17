CREATE TABLE policies (
    library TEXT PRIMARY KEY REFERENCES libraries(id) ON DELETE CASCADE,
    disabled INTEGER NOT NULL DEFAULT 0,
    retention INTEGER
) STRICT, WITHOUT ROWID;
CREATE TABLE jobs (
    library TEXT PRIMARY KEY REFERENCES libraries(id) ON DELETE CASCADE,
    id TEXT NOT NULL,
    header TEXT NOT NULL,
    attempt INTEGER NOT NULL,
    control TEXT NOT NULL DEFAULT ''
) STRICT, WITHOUT ROWID;
CREATE TABLE staged (
    library TEXT NOT NULL REFERENCES jobs(library) ON DELETE CASCADE,
    path BLOB NOT NULL,
    attempt INTEGER NOT NULL,
    record TEXT NOT NULL,
    proof TEXT,
    fresh INTEGER NOT NULL,
    PRIMARY KEY (library, path)
) STRICT, WITHOUT ROWID;
CREATE TABLE snapshots (
    seq INTEGER PRIMARY KEY,
    library TEXT NOT NULL REFERENCES libraries(id) ON DELETE CASCADE,
    id TEXT NOT NULL,
    header TEXT NOT NULL,
    completed TEXT NOT NULL,
    totals TEXT NOT NULL,
    pinned INTEGER NOT NULL DEFAULT 0
) STRICT;
CREATE INDEX snapshot_order ON snapshots(library, seq);
CREATE UNIQUE INDEX snapshot_id ON snapshots(id);
CREATE TABLE versions (
    library TEXT NOT NULL REFERENCES libraries(id) ON DELETE CASCADE,
    path BLOB NOT NULL,
    start INTEGER NOT NULL,
    stop INTEGER,
    record TEXT NOT NULL,
    first_seen TEXT NOT NULL,
    PRIMARY KEY (library, path, start)
) STRICT, WITHOUT ROWID;
CREATE UNIQUE INDEX live_version ON versions(library, path) WHERE stop IS NULL;
CREATE TABLE proofs (
    library TEXT NOT NULL REFERENCES libraries(id) ON DELETE CASCADE,
    path BLOB NOT NULL,
    start INTEGER NOT NULL,
    stop INTEGER,
    proof TEXT NOT NULL,
    PRIMARY KEY (library, path, start)
) STRICT, WITHOUT ROWID;
CREATE UNIQUE INDEX live_proof ON proofs(library, path) WHERE stop IS NULL;
CREATE TABLE changes (
    seq INTEGER NOT NULL REFERENCES snapshots(seq) ON DELETE CASCADE,
    path BLOB NOT NULL,
    kind TEXT NOT NULL,
    previous TEXT,
    origin BLOB,
    PRIMARY KEY (seq, path)
) STRICT, WITHOUT ROWID;
PRAGMA user_version = 3;
