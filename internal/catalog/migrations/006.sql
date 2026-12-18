CREATE TEMP TABLE saved_libraries AS SELECT * FROM libraries;
DROP TABLE libraries;
CREATE TABLE libraries (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('local', 'external', 'network', 's3')),
    root TEXT NOT NULL,
    filesystem TEXT NOT NULL,
    relative TEXT NOT NULL,
    inode TEXT NOT NULL,
    exclusions TEXT NOT NULL
) STRICT, WITHOUT ROWID;
INSERT INTO libraries SELECT * FROM saved_libraries;
DROP TABLE saved_libraries;
CREATE TABLE s3_roots (
    library TEXT PRIMARY KEY REFERENCES libraries(id) ON DELETE CASCADE,
    connection TEXT NOT NULL,
    endpoint TEXT NOT NULL,
    bucket TEXT NOT NULL,
    prefix TEXT NOT NULL
) STRICT, WITHOUT ROWID;
CREATE UNIQUE INDEX s3_identity ON s3_roots(endpoint,bucket,prefix);
PRAGMA user_version = 6;
