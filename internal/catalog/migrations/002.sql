CREATE TABLE libraries (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('local', 'external', 'network')),
    root TEXT NOT NULL,
    filesystem TEXT NOT NULL,
    relative TEXT NOT NULL,
    inode TEXT NOT NULL,
    exclusions TEXT NOT NULL
) STRICT, WITHOUT ROWID;
PRAGMA user_version = 2;
