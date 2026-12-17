CREATE TABLE settings (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    retention INTEGER NOT NULL CHECK (retention > 0 OR retention = -1)
) STRICT;
PRAGMA application_id = 1179861838;
PRAGMA user_version = 1;
