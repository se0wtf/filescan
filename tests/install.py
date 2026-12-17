"""A9 smoke checks against a compiled binary, optionally run through QEMU."""
import json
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
        assert not out and not err, "unexpected log output"


def exercise(command, directory):
    db = directory / "catalog.db"
    copy = directory / "backup.db"
    env = {"HOME": str(directory), "FILESCAN_DATABASE": str(db), "PATH": "/no-node"}
    token = directory / "catalog.db.token"

    def run(*args, success=True):
        result = subprocess.run([*command, *args], env=env, capture_output=True, timeout=30)
        assert (result.returncode == 0) == success
        assert secret not in result.stderr + result.stdout

    with serve(command, env) as url:
        secret = token.read_bytes().strip()
        assert secret and token.stat().st_mode & 0o777 == 0o600
        update = Request(url, b'{"retention":37}', {"Content-Type": "application/json"}, method="PUT")
        with urlopen(update, timeout=10) as r:
            assert json.load(r)["retention"]["value"] == 37
        run("backup", copy)
        run("restore", copy, success=False)
    assert secret not in copy.read_bytes()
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
    env["FILESCAN_DATABASE"] = str(directory / "fresh.db")
    run("restore", copy)
    with serve(command, env) as url:
        with urlopen(url, timeout=10) as r:
            assert json.load(r)["retention"]["value"] == 37
    print("Installation, restart, override lock, backup and recovery passed")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as home:
        exercise(sys.argv[1:] or ["./bin/filescan"], Path(home))
