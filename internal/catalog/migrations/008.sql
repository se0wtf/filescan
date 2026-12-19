CREATE TABLE library_scope (
    library TEXT PRIMARY KEY REFERENCES libraries(id) ON DELETE CASCADE,
    include_hidden INTEGER NOT NULL DEFAULT 0
) STRICT, WITHOUT ROWID;
PRAGMA user_version = 8;
