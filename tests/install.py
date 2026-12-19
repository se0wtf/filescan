"""A9 smoke checks against a compiled binary, optionally run through QEMU."""
import hashlib
import json
import os
import selectors
import sqlite3
import subprocess
import sys
import tempfile
from contextlib import contextmanager
from pathlib import Path
from urllib.error import HTTPError
from urllib.request import Request, urlopen


@contextmanager
def serve(command, env):
    proc = subprocess.Popen(
        [*command, "serve", "--listen", "127.0.0.1:0"],
        env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
    )
    try:
        with selectors.DefaultSelector() as selector:
            selector.register(proc.stdout, selectors.EVENT_READ)
            assert selector.select(30), "startup timed out"
        line = proc.stdout.readline()
        assert line.startswith(b"FileScan listening on http://127.0.0.1:")
        url = line.decode().strip().split()[-1]
        with urlopen(url + "/healthz", timeout=10) as r:
            assert r.read().strip() == b"ok"
        yield url + "/api/v1/settings"
    finally:
        proc.terminate()
        out, err = proc.communicate(timeout=15)
        assert proc.returncode == 0, "server did not stop cleanly"
        assert not out
        if command[0] != os.environ.get("FILESCAN_UPGRADE_FROM"):
            event = json.loads(err)
            assert event["level"] == "info" and event["operation"] == "serve"
            path = Path(event["token_file"])
            if "FILESCAN_DATABASE" in env:
                assert str(path) == env["FILESCAN_DATABASE"] + ".token"
            assert path.read_bytes().strip() not in err and "filescan connect" in event["message"]


def exercise(command, directory):
    db = directory / "catalog.db"
    copy = directory / "backup.db"
    env = {"HOME": str(directory), "FILESCAN_DATABASE": str(db), "PATH": "/no-node"}
    token = directory / "catalog.db.token"

    def run(*args, success=True):
        result = subprocess.run([*command, *args], env=env, capture_output=True, timeout=30)
        assert (result.returncode == 0) == success
        assert secret not in result.stderr + result.stdout
        return result.stdout

    # An optional prior native build exercises a real stop-and-replace update.
    replacement = command
    if previous := os.environ.get("FILESCAN_UPGRADE_FROM"):
        command = [previous]
    with serve(command, env) as url:
        secret = token.read_bytes().strip()
        assert secret and token.stat().st_mode & 0o777 == 0o600
        update = Request(url, b'{"retention":37}', {"Content-Type": "application/json"}, method="PUT")
        with urlopen(update, timeout=10) as r:
            assert json.load(r)["retention"]["value"] == 37
        # Fix the backup point between the first chunk and the commit.
        drive = directory / "fixture"
        drive.mkdir()
        (drive / "before.txt").write_text("first")
        first = json.loads(run("scan", drive, "--offline", "--quiet"))
        run("pin", first["scan_id"])
        (drive / "before.txt").rename(drive / "after.txt")
        second = json.loads(run("scan", drive, "--offline", "--quiet"))
        sender = directory / "client"
        sender.mkdir()
        other = sender / "disk"
        other.mkdir()
        (other / "pending.txt").write_text("pending")
        result = subprocess.run([*command, "scan", other, "--offline", "--quiet"],
                                env={"HOME":str(sender)}, capture_output=True, check=True, timeout=30)
        pending = json.loads(result.stdout)
        body = Path(pending["inventory"]).read_bytes()
        assert secret not in body
        desc = {"scan_id": pending["scan_id"], "size": len(body), "sha256": hashlib.sha256(body).hexdigest()}
        uploads = url.removesuffix("settings")+"uploads"
        def send(suffix, payload, method, offset=0):
            req = Request(uploads+suffix, payload, {"Authorization":"Bearer "+secret.decode(),
                          "Upload-Offset":str(offset), "Content-Type":"application/json"}, method=method)
            with urlopen(req, timeout=30) as reply:
                raw = reply.read()
                assert secret not in raw
                return json.loads(raw)
        send("", json.dumps(desc).encode(), "POST")
        suffix = "/"+pending["scan_id"]
        send(suffix, body[:512], "PATCH")
        run("backup", copy)
        send(suffix, body[512:], "PATCH", 512)
        send(suffix+"/complete", b"", "POST")
        with urlopen(url.removesuffix("settings")+"search?q=pending", timeout=10) as r:
            assert len(json.load(r)["items"]) == 1
        run("restore", copy, success=False)
    command = replacement
    assert secret not in copy.read_bytes()
    with serve(command, env) as url:
        assert token.read_bytes().strip() == secret
        with urlopen(url.removesuffix("settings")+"search?q=pending", timeout=10) as r:
            assert len(json.load(r)["items"]) == 1
        with urlopen(url, timeout=10) as r:
            assert json.load(r)["retention"]["value"] == 37
        with urlopen(url.removesuffix("settings")+"search?presence=history&q=before", timeout=10) as r:
            old, = json.load(r)["items"]
            assert old["snapshot_id"] == first["scan_id"]

    with serve(command, {**env, "FILESCAN_RETENTION": "7"}) as url:
        assert token.read_bytes().strip() == secret
        with urlopen(url, timeout=10) as r:
            raw = r.read()
            assert secret not in raw
            assert json.loads(raw)["retention"] == {"source":"environment", "locked":True, "value":7}
        try:
            urlopen(Request(url, update.data, update.headers, method="PUT"), timeout=10)
        except HTTPError as e:
            assert e.code == 409
        else:
            raise AssertionError("locked setting was overwritten")

    # A well-formed SQLite backup with an unsupported future version.
    future = directory / "future.db"
    future.write_bytes(copy.read_bytes())
    conn = sqlite3.connect(future)
    conn.execute("PRAGMA user_version=999")
    conn.close()
    original = db.read_bytes()
    run("restore", future, success=False)
    assert db.read_bytes() == original
    damaged = directory / "truncated.db"
    damaged.write_bytes(copy.read_bytes()[:2048])
    run("restore", damaged, success=False)
    assert db.read_bytes() == original
    env["FILESCAN_DATABASE"] = str(directory / "fresh.db")
    run("restore", copy)
    with serve(command, env) as url:
        with urlopen(url, timeout=10) as r:
            assert json.load(r)["retention"]["value"] == 37
        api = url.removesuffix("settings")
        with urlopen(api+"overview", timeout=10) as r:
            library, = json.load(r)["items"]
            assert library["snapshot_id"] == second["scan_id"]
        with urlopen(api+"libraries/"+library["id"]+"/snapshots", timeout=10) as r:
            current, pinned = json.load(r)["items"]
            assert pinned["scan_id"] == first["scan_id"] and pinned["pinned"]
        with urlopen(api+"search?q=before&presence=history", timeout=10) as r:
            old, = json.load(r)["items"]
            assert old["snapshot_id"] == first["scan_id"] and not old["current"]
        with urlopen(api+"search?q=pending", timeout=10) as r:
            assert not json.load(r)["items"]
    print("Installation, restart, override lock, in-flight backup and recovery passed")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as home:
        exercise(sys.argv[1:] or ["./bin/filescan"], Path(home))
