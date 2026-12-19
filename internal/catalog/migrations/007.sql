CREATE TABLE alternate_roots (
    library TEXT NOT NULL REFERENCES libraries(id) ON DELETE CASCADE,
    filesystem TEXT NOT NULL,
    relative TEXT NOT NULL,
    inode TEXT NOT NULL,
    kind TEXT NOT NULL,
    confirmed TEXT NOT NULL,
    PRIMARY KEY (library, filesystem, relative, inode)
) STRICT, WITHOUT ROWID;
PRAGMA user_version = 7;
