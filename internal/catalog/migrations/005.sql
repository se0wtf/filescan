CREATE INDEX version_batch ON versions(library,start);
CREATE INDEX move_origin ON changes(seq,origin) WHERE origin IS NOT NULL;
CREATE INDEX blake3_lookup ON proofs(json_extract(proof,'$.blake3'));
CREATE INDEX md5_lookup ON proofs(json_extract(proof,'$.md5'));
CREATE TABLE entries (
    id INTEGER PRIMARY KEY,
    library TEXT NOT NULL,
    path BLOB NOT NULL,
    start INTEGER NOT NULL,
    parent BLOB NOT NULL,
    name TEXT NOT NULL,
    extension TEXT NOT NULL,
    size INTEGER NOT NULL,
    modified INTEGER NOT NULL,
    FOREIGN KEY(library,path,start) REFERENCES versions(library,path,start) ON UPDATE CASCADE ON DELETE CASCADE
) STRICT;
CREATE UNIQUE INDEX entry_version ON entries(library,path,start);
CREATE INDEX entry_parent ON entries(library,parent,name);
CREATE INDEX entry_name ON entries(name);
CREATE INDEX entry_size ON entries(size);
CREATE INDEX entry_modified ON entries(modified);
CREATE TABLE trigrams (
    gram TEXT NOT NULL,
    entry INTEGER NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
    PRIMARY KEY (gram,entry)
) STRICT, WITHOUT ROWID;
CREATE INDEX entry_grams ON trigrams(entry);
CREATE TABLE coverage_stats (
    library TEXT PRIMARY KEY REFERENCES libraries(id) ON DELETE CASCADE,
    verified INTEGER NOT NULL,
    distinct_content INTEGER NOT NULL,
    unique_bytes INTEGER NOT NULL
) STRICT, WITHOUT ROWID;
CREATE TABLE server_jobs (
    library TEXT PRIMARY KEY REFERENCES jobs(library) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
PRAGMA user_version = 5;
