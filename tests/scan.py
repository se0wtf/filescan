"""M2 checks for the packaged scanner using a disposable local disk."""
import base64
import hashlib
import json
import os
from pathlib import Path
import sqlite3
import subprocess
import sys
import tempfile


def manifest(root):
    def describe(p):
        s = p.lstat()
        return (s.st_mode, s.st_uid, s.st_gid, s.st_ino, s.st_nlink, s.st_size,
                s.st_mtime_ns, s.st_ctime_ns, os.readlink(p) if p.is_symlink()
                else hashlib.sha256(p.read_bytes()).digest() if p.is_file() else None)
    return {p: describe(p) for p in [root, *root.rglob("*")]}


def exercise(base, command):
    root, db = base / "drive", base / "state.db"
    env = {"HOME": str(base), "FILESCAN_DATABASE": str(db)}
    conf = base / "config.toml"
    conf.write_text('exclude = ["*.tmp"]\n')
    # Upgrade a real M1 catalog.
    with sqlite3.connect(db) as conn:
        conn.executescript(Path("internal/catalog/migrations/001.sql").read_text())
        conn.execute("INSERT INTO settings VALUES (1, 21)")
    conn.close()

    def scan(path, *args, status=0):
        p = subprocess.run([*command, "scan", path, "--config", conf, *args],
                           env=env, capture_output=True, timeout=15)
        assert p.returncode == status, (p.returncode, p.stderr)
        if status == 1:
            return
        scope, *items, summary = [json.loads(line) for line in p.stdout.splitlines()]
        assert scope["type"] == "scope" and summary["type"] == "summary"
        return scope, {item["path"]: item for item in items}, summary

    for d in ("docs", "photos", "skip", ".hidden"):
        (root / d).mkdir(parents=True)
    names = {"docs/file": b"abc", "photos/file": b"b", "empty": b"",
             "skip/inside": b"never", ".hidden/item": b"hidden", "logs.tmp": b"logs"}
    for name, data in names.items():
        (root / name).write_bytes(data)
    (root / "alias").hardlink_to(root / "empty")
    (root / "loop").symlink_to(root)
    os.mkfifo(root / "fifo")
    (base / "alias").symlink_to(root)
    before = manifest(root)
    for path in (root, base / "alias"):
        scan(root, "--database", path / "new" / "bad.db", status=1)
    assert manifest(root) == before
    hdr, entries, end = scan(root, "--type", "external", "--name", "Photos")
    lib = hdr["library"]
    assert hdr["mode"] == "incremental" and hdr["global_exclude"] == ["*.tmp"]
    assert end["files"] == 5 and end["bytes"] == end["bytes_read"] == 9
    assert {k for k, v in entries.items() if v["type"] == "entry"} == {
        "docs/file", "photos/file", "empty", "alias", "skip/inside"}
    assert entries["empty"]["file"]["inode"] == entries["alias"]["file"]["inode"]
    old = entries["docs/file"]["file"]
    assert old["verified_at"] and old["md5"] == hashlib.md5(b"abc").hexdigest()
    scan(root / "docs", status=1)
    scan(base / "alias", "--name", "Duplicate", status=1)
    scan(root, "--exclude", "[", status=1)
    scan(root, "--mode", "invalid", status=1)
    scan(base / "missing", status=1)
    hdr, quick, end = scan(root, "--mode", "quick", "--exclude", "skip")
    assert hdr["library"]["id"] == lib["id"] and hdr["library"]["exclude"] == ["skip"]
    assert quick["skip"]["type"] == "excluded" and "skip/inside" not in quick
    assert quick[".hidden"]["reason"] == "hidden" and quick["logs.tmp"]["reason"] == "*.tmp"
    assert end["bytes_read"] == 0 and end["files"] == 4
    assert not ({"blake3", "md5", "verified_at"} & quick["docs/file"]["file"].keys())
    assert scan(root, "--include-hidden")[2]["files"] == 5
    assert scan(root, "--clear-exclusions")[2]["files"] == 5
    assert manifest(root) == before
    with sqlite3.connect(db) as conn:
        assert conn.execute("PRAGMA user_version").fetchone() == (6,)
        assert conn.execute("SELECT retention FROM settings").fetchone() == (21,)
        assert conn.execute("SELECT count(*) FROM libraries").fetchone() == (1,)
    conn.close()
    target = root / "docs/file"
    prev = target.stat()
    target.write_bytes(b"xyz")
    os.utime(target, ns=(prev.st_atime_ns, prev.st_mtime_ns))
    new = scan(root, "--mode", "full")[1]["docs/file"]["file"]
    assert old["mtime"] == new["mtime"] and old["blake3"] != new["blake3"]
    assert old["verified_at"] != new["verified_at"]
    (root / "skip").chmod(0)
    target.chmod(0)
    try:
        _, partial, end = scan(root, status=4)
        assert end["errors"] == 2 and end["files"] == 3
        for path, scope in [("skip", "subtree"), ("docs/file", "file")]:
            item = partial[path]
            assert item["scope"] == scope and item["retryable"] and "file" not in item
        scan(root / "skip", "--database", base / "alt.db", status=1)
    finally:
        (root / "skip").chmod(0o700)
        target.chmod(0o600)
    nas = base / "nas"
    nas.mkdir()
    assert scan(nas, "--type", "network")[2]["files"] == 0
    raw = b"\xff.txt"
    (nas / os.fsdecode(raw)).write_bytes(b"abc")
    hdr, records, end = scan(nas)
    assert hdr["mode"] == "quick" and end["bytes_read"] == 0
    assert base64.b64decode(next(iter(records.values()))["path_bytes"]) == raw
    assert scan(nas, "--mode", "full")[2]["bytes_read"] == 3
    # Redirections are opened by the caller. FileScan must not append to
    # a file in either the current root or another registered library.
    original = target.read_bytes()
    for path in (root, nas):
        with target.open("ab") as output:
            result = subprocess.run([*command, "scan", path], env=env,
                                    stdout=output, stderr=subprocess.PIPE, timeout=15)
        assert result.returncode == 1 and target.read_bytes() == original
    nas.rename(base / "old-nas")
    nas.mkdir()
    scan(nas, status=1)
    print("M2 CLI migration, scope, isolation, partial errors and scan modes passed")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as home:
        exercise(Path(home), sys.argv[1:] or ["./bin/filescan"])
