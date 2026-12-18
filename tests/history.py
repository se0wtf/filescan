"""M3 acceptance checks on disposable files and the packaged executable."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import signal
import selectors
import sys
import tempfile

from scan import manifest


def exercise(home, command):
    env = {"HOME": str(home), "FILESCAN_DATABASE": str(home / "test.db")}
    root = home / "drive"
    root.mkdir()

    def run(*args, code=0):
        proc = subprocess.run([*command, *args], env=env, capture_output=True, timeout=20)
        assert proc.returncode == code, (args, proc.returncode, proc.stderr)
        return [json.loads(line) for line in proc.stdout.splitlines()]

    for invalid in [("--workers", "0"), ("--workers", "65"), ("--rate", "-1")]:
        run("scan", root, *invalid, code=1)
    target = root / "photo"
    target.write_bytes(b"abc")
    first, entry, end = run("scan", root)
    lib = first["library"]["id"]
    assert end["bytes_read"] == 3
    again, reused, end = run("scan", root)
    assert end["bytes_read"] == 0 and reused["file"]["reused"]
    assert reused["file"]["verified_at"] == entry["file"]["verified_at"]
    assert run("snapshot", first["scan_id"])[1]["file"] == entry["file"]
    assert run("snapshot", again["scan_id"])[1]["file"] == reused["file"]
    quick, meta, end = run("scan", root, "--mode", "quick")
    assert end["bytes_read"] == 0 and "blake3" not in meta["file"]
    assert "blake3" not in run("snapshot", quick["scan_id"])[1]["file"]
    assert run("scan", root)[-1]["bytes_read"] == 0
    before = target.stat()
    target.write_bytes(b"xyz")
    os.utime(target, ns=(before.st_atime_ns, before.st_mtime_ns))
    full, updated, end = run("scan", root, "--mode", "full")
    assert end["bytes_read"] == 3 and updated["file"]["blake3"] != entry["file"]["blake3"]
    change, = run("changes", full["scan_id"])
    assert change["kind"] == "unexpected" and change["previous"]["blake3"] == entry["file"]["blake3"]
    assert change["current"]["verified_at"] == updated["file"]["verified_at"]
    target.write_bytes(b"def")
    os.utime(target, ns=(before.st_atime_ns, before.st_mtime_ns))
    run("scan", root, "--mode", "quick")
    verified = run("scan", root, "--mode", "full")[0]
    change, = run("changes", verified["scan_id"])
    assert change["kind"] == "unexpected"
    assert change["previous"]["blake3"] == updated["file"]["blake3"]
    target.rename(root / "renamed")
    moved = run("scan", root)[0]
    change, = run("changes", moved["scan_id"])
    assert (change["kind"], change["path"], change["from"]) == ("moved", "renamed", "photo")
    run("pin", first["scan_id"])
    expected = {}
    for i in range(12):
        if i == 1:
            (root / "second").write_bytes(b"two")
        if i == 4:
            (root / "renamed").unlink()
        if i == 6:
            (root / "second").write_bytes(b"three")
        if i == 7:
            (root / "second").rename(root / "latest")
        header, *rows, total = run("scan", root)
        expected[header["scan_id"]] = {r["path"]: r["file"] for r in rows}
        assert {r["path"]: r["file"]["md5"] for r in rows} == {
            p.name: hashlib.md5(p.read_bytes()).hexdigest() for p in root.iterdir()}
        changes = run("changes", header["scan_id"])
        if i in (1, 4, 6, 7):
            assert [r["kind"] for r in changes] == [{1:"added", 4:"removed", 6:"changed", 7:"moved"}[i]]
        else:
            assert not changes
    history = run("history", lib)
    assert len(history) == 11 and history[-1]["pinned"]
    assert run("snapshot", first["scan_id"])[1]["file"] == entry["file"]
    run("snapshot", quick["scan_id"], code=1)
    for h in history[:-1]:
        snap, *records = run("snapshot", h["scan_id"])
        assert snap == h
        assert {r["path"]: r["file"] for r in records} == expected[h["scan_id"]]
        assert all(r["first_seen"] <= r["last_seen"] for r in records)
    run("unpin", first["scan_id"])
    assert len(run("history", lib)) == 10

    stable = run("history", lib)[0]
    for i in range(8):
        (root / str(i)).write_bytes(b"unchanged")

    def start(*options):
        return subprocess.Popen([*command, "scan", root, "--mode", "full", *options],
                                env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE, bufsize=0)

    def read(pipe):
        with selectors.DefaultSelector() as selector:
            selector.register(pipe, selectors.EVENT_READ)
            assert selector.select(10), "no scan progress"
        return json.loads(pipe.readline())

    # The first emitted record is durable. Kill the process mid-scan.
    with start("--rate", "32") as proc:
        job = read(proc.stdout)["scan_id"]
        saved = read(proc.stdout)
        proc.kill()
        proc.wait(timeout=10)
    assert run("history", lib)[0] == stable
    assert run("status")[0]["scan_id"] == job
    run("snapshot", job, code=1)
    run("scan", root, code=1)
    offline = home / "offline"
    root.rename(offline)
    root.mkdir()
    run("resume", job, code=1)
    root.rmdir()
    offline.rename(root)
    assert run("history", lib)[0] == stable
    header, *files, end = run("resume", job, "--rate", "0", "--workers", "3")
    assert header["scan_id"] == job and len(files) == 9
    assert any(r["path"] == saved["path"] and r["file"]["checkpoint"] for r in files)
    assert end["bytes_read"] == end["bytes"] - saved["file"]["size"]
    with start("--rate", "24") as proc:
        job = read(proc.stdout)["scan_id"]
        saved = read(proc.stdout)
        proc.send_signal(signal.SIGINT)
        assert proc.wait(timeout=10) == 130
    (root / saved["path"]).write_bytes(b"mutated by test")
    header, *files, end = run("resume", job, "--rate", "0")
    assert next(r for r in files if r["path"] == saved["path"])["file"]["size"] == 15
    with start("--rate", "1") as proc:
        job = read(proc.stdout)["scan_id"]
        assert read(proc.stderr)["type"] == "progress"
        run("pause", job)
        assert proc.wait(timeout=10) == 130
    run("cancel", job)
    assert not any(r["type"] == "unfinished" for r in run("status"))
    run("resume", job, code=1)
    with start("--rate", "1") as proc:
        job = read(proc.stdout)["scan_id"]
        run("resume", job, code=1)
        run("cancel", job)
        assert proc.wait(timeout=10) == 130
    assert not any(r["type"] == "unfinished" for r in run("status"))
    assert run("history", lib)[0]["scan_id"] == header["scan_id"]

    run("retain", lib, "-1")
    run("scan", root, "--retention", "2")
    assert len(run("history", lib)) == 11
    run("retain", lib, "2")
    assert len(run("history", lib)) == 2
    run("retain", lib, "default")
    (root / "out.tmp").write_bytes(b"out")
    run("scan", root)
    (root / "out.tmp").unlink()
    filtered = run("scan", root, "--exclude", "*.tmp")[0]
    assert not any(c["kind"] == "removed" for c in run("changes", filtered["scan_id"]))
    sub = root / "nested"
    sub.mkdir()
    (sub / "sensitive").write_bytes(b"fixture")
    run("scan", root)
    excluded = run("scan", root, "--exclude", "nested")[0]
    assert [r["kind"] for r in run("changes", excluded["scan_id"])] == ["excluded"]
    run("scan", root, "--clear-exclusions")
    sub.chmod(0)
    try:
        failed = run("scan", root, code=4)[0]
        assert [r["kind"] for r in run("changes", failed["scan_id"])] == ["error"]
        assert any(r.get("scope") == "subtree" for r in run("snapshot", failed["scan_id"]))
    finally:
        sub.chmod(0o700)
    populated = run("scan", root)[0]
    for path in root.iterdir():
        if path.is_file():
            path.unlink()
    sub.chmod(0)
    try:
        rejected = run("scan", root, "--yes", code=1)[0]
        run("cancel", rejected["scan_id"])
    finally:
        sub.chmod(0o700)
    (sub / "sensitive").unlink()
    empty = run("scan", root, code=1)[0]
    assert run("history", lib)[0]["scan_id"] == populated["scan_id"]
    run("cancel", empty["scan_id"])
    empty = run("scan", root, code=1)[0]
    assert run("resume", empty["scan_id"], "--yes")[-1]["files"] == 0
    assert run("history", lib)[0]["scan_id"] == empty["scan_id"]
    target.write_bytes(b"source remains")
    source = manifest(root)
    final = run("scan", root)[0]
    run("disable", lib)
    run("scan", root, code=1)
    run("snapshot", final["scan_id"])
    run("enable", lib)
    assert run("scan", root)[-1]["bytes_read"] == 0
    run("remove", lib, code=1)
    run("snapshot", final["scan_id"])
    run("pin", final["scan_id"])
    run("backup", home / "backup.db")
    run("remove", lib, "--yes")
    run("snapshot", final["scan_id"], code=1)
    assert not run("history", lib)
    run("restore", home / "backup.db")
    assert run("snapshot", final["scan_id"])[0]["pinned"]
    assert manifest(root) == source
    print("M3 history, recovery, retention and lifecycle passed")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as home:
        exercise(Path(home), sys.argv[1:] or ["./bin/filescan"])
