"""A5 offline inventories and uploads using synthetic data, real CLI and HTTP."""
import hashlib
import http.client
import json
import os
from pathlib import Path
import shutil
import sqlite3
import subprocess
import sys
import tempfile
from urllib.parse import urlsplit
from urllib.error import HTTPError
from urllib.request import Request, urlopen
from install import serve


def malformed(url, token, source, scan_id):
    """Submit invalid files directly, bypassing client-side validation."""
    target = "/api/v1/uploads"

    def request(method, path="", body=b"", status=200, offset=0):
        c = http.client.HTTPConnection(urlsplit(url).netloc, timeout=10)
        headers = {"Authorization": "Bearer " + token.decode(), "Upload-Offset": str(offset)}
        c.request(method, target + path, body, headers)
        response = c.getresponse()
        data = response.read()
        c.close()
        assert token not in data and response.status == status, (method, path, response.status)
        if status == 200:
            return json.loads(data)

    path = "/" + scan_id
    for sql in [
        "PRAGMA user_version=9",
        "UPDATE manifest SET completed=0",
        "UPDATE manifest SET totals=json_set(totals,'$.files',7)",
        "UPDATE entries SET proof=NULL",
        "UPDATE entries SET path=CAST('../other' AS BLOB)",
        "UPDATE entries SET record=json_set(record,'$.unexpected',1)",
        "CREATE TABLE unrelated(x)",
        "CREATE TRIGGER extra AFTER DELETE ON entries BEGIN SELECT 1; END",
    ]:
        bad = source.with_suffix(".bad")
        shutil.copyfile(source, bad)
        with sqlite3.connect(bad) as db:
            db.execute(sql)
        db.close()
        body = bad.read_bytes()
        desc = {"scan_id": scan_id, "size": len(body), "sha256": hashlib.sha256(body).hexdigest()}
        request("POST", body=json.dumps(desc))
        request("PATCH", path, body, status=409, offset=1)
        request("PATCH", path, body[:512])
        request("POST", path + "/complete", status=409)
        assert request("GET", path)["offset"] == 512
        request("PATCH", path, body[512:], offset=512)
        request("POST", path + "/complete", status=400)

    body = source.read_bytes()
    desc = {"scan_id": scan_id, "size": len(body), "sha256": hashlib.sha256(body).hexdigest()}
    request("POST", body=json.dumps({**desc, "junk": 1}), status=400)
    request("POST", body=json.dumps(desc))
    request("PATCH", path, bytes(len(body)))
    request("POST", path + "/complete", status=400)
    assert request("GET", path)["offset"] == 0


def exercise(home, command):
    client = home / "client"
    client.mkdir()
    env = {"HOME": str(client), "XDG_DATA_HOME": str(client / "data"),
           "XDG_CONFIG_HOME": str(client / "config")}

    server = home / "server"
    server.mkdir()
    host = {"HOME": str(server), "FILESCAN_DATABASE": str(server / "catalog.db")}
    token = b""

    def run(*args, code=0, extra=None):
        p = subprocess.run([*command, *args], env={**env, **(extra or {})},
                           capture_output=True, timeout=30)
        assert not token or token not in p.stderr + p.stdout
        assert p.returncode == code, (args, p.returncode, p.stderr)
        return [json.loads(line) for line in p.stdout.splitlines()]

    root = home / "drive"
    root.mkdir()
    payload = os.urandom(256)
    (root / "file").write_bytes(payload)
    first, entry, end = run("scan", root, "--offline", "--json")
    file = Path(end["inventory"])
    assert file.parent == client / "data/filescan/scan"
    assert file.suffix == ".filescan" and file.stat().st_mode & 0o777 == 0o600
    assert payload not in file.read_bytes()
    copy = home / "detached.filescan"
    shutil.copyfile(file, copy)
    db = sqlite3.connect(copy.as_uri() + "?immutable=1", uri=True)
    assert db.execute("PRAGMA integrity_check").fetchone() == ("ok",)
    assert db.execute("PRAGMA user_version").fetchone() == (1,)
    assert db.execute("SELECT completed FROM manifest").fetchone() == (1,)
    assert db.execute("SELECT json_extract(proof,'$.blake3') FROM entries").fetchone() == (entry["file"]["blake3"],)
    db.close()
    second, reused, summary = run("scan", root, "--offline", "--scan-dir", home / "elsewhere")
    assert summary["bytes_read"] == 0 and reused["file"]["reused"]
    other = Path(summary["inventory"])
    assert other.parent == home / "elsewhere"
    assert file.read_bytes() == copy.read_bytes()
    assert {row["path"] for row in run("status")} == {str(file), str(other)}
    run("scan", root, "--scan-dir", root / "unsafe", code=1)
    assert not (root / "unsafe").exists()

    with serve(command, host) as settings:
        url = settings.split("/api/")[0]
        token = (server / "catalog.db.token").read_bytes().strip()
        run("connect", url, extra={"FILESCAN_INGEST_TOKEN": token.decode()})
        assert (client / "config/filescan/connection.json").stat().st_mode & 0o777 == 0o600
        malformed(url, token, file, first["scan_id"])
        assert not run("history", first["library"]["id"], extra=host)
        (root / "file").write_bytes(os.urandom(256))
        latest, changed, third = run("scan", root, "--offline")
        api = url + "/api/v1/"
        with urlopen(api + "overview", timeout=10) as response:
            assert json.load(response)["items"] == []
        assert run("upload", third["inventory"])[0]["type"] == "accepted"
        run("pin", latest["scan_id"], extra=host)
        assert run("upload", other)[0]["type"] == "accepted"
        assert run("upload", copy)[0]["type"] == "accepted"
        assert run("upload", file)[0]["type"] == "accepted"
        history = run("history", first["library"]["id"], extra=host)
        assert [h["scan_id"] for h in history] == [
            latest["scan_id"], second["scan_id"], first["scan_id"]]
        assert history[0]["pinned"] and history[0]["captured_at"] == latest["captured_at"]
        with urlopen(api + "overview", timeout=10) as response:
            summary, = json.load(response)["items"]
            assert summary["imported"] and "scan_id" not in summary
            assert summary["last_scan"] == latest["captured_at"]
            assert summary["delivered_at"] == history[0]["delivered_at"]
        with urlopen(api + "search?presence=history&hash=" + entry["file"]["blake3"], timeout=10) as response:
            old, = json.load(response)["items"]
            assert old["snapshot_id"] == second["scan_id"] and not old["current"]
        # An imported path must never become an instruction to scan on this host.
        request = Request(api + "scans", json.dumps({"library_id": summary["id"]}).encode(),
                          {"Content-Type": "application/json"})
        try:
            urlopen(request, timeout=10)
        except HTTPError as error:
            assert error.code == 403
            error.close()
        else:
            raise AssertionError("server accepted scan of an imported library")
        run("unpin", latest["scan_id"], extra=host)
        for h in history:
            assert h["delivered_at"] >= h["completed_at"]
            expected = changed if h["scan_id"] == latest["scan_id"] else entry
            assert run("snapshot", h["scan_id"], extra=host)[1]["file"]["blake3"] == expected["file"]["blake3"]
        assert not any(r["type"] == "pending" for r in run("status"))
        with sqlite3.connect(copy) as db:
            db.execute("UPDATE manifest SET confirmed=1")
        db.close()
        assert "409" in run("upload", copy, code=3)[0]["result"]
        # The raw bytes of non-UTF8 paths survive both SQLite boundaries.
        (root / os.fsdecode(b"bad-\xff")).touch()
        (root / ".hidden").touch()
        start, *records, summary, sent = run("scan", root)
        assert sent["type"] == "accepted"
        view = run("snapshot", start["scan_id"], extra=host)
        assert any(r.get("path_bytes") for r in view)
        assert summary["excluded"] == 1
        run("pin", start["scan_id"], extra=host)
        run("retain", first["library"]["id"], "1", extra=host)
        run("scan", root, "--mode", "quick")
        run("upload", file)
        retained = run("history", first["library"]["id"], extra=host)
        assert len(retained) == 2 and retained[1]["pinned"]


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as home:
        exercise(Path(home), sys.argv[1:] or ["./bin/filescan"])
    print("A5 offline inventories, validation and chronological ingestion passed")
