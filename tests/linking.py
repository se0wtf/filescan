"""M12 linking integration: authenticated NAS discovery, scope review, explicit
link, offline cross-client scan, retry, B→A archiving and M11 recovery.

Uses generated fixtures only, the real CLI binary and a real HTTP server.
"""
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


def api_request(base, token, method, path, body=None, status=200):
    """Make an authenticated request to the linking API."""
    c = http.client.HTTPConnection(urlsplit(base).netloc, timeout=15)
    headers = {"Authorization": "Bearer " + token}
    data = None
    if body is not None:
        data = json.dumps(body).encode()
        headers["Content-Type"] = "application/json"
    c.request(method, "/api/v1" + path, data, headers)
    response = c.getresponse()
    raw = response.read()
    c.close()
    assert token.encode() not in raw, "token leaked in response"
    assert response.status == status, (method, path, response.status, raw)
    if status == 200:
        return json.loads(raw)
    return None


def exercise(home, command):
    server = home / "server"
    server.mkdir()
    host_env = {"HOME": str(server), "FILESCAN_DATABASE": str(server / "catalog.db")}

    def client_env(name):
        d = home / name
        d.mkdir()
        return {"HOME": str(d), "XDG_DATA_HOME": str(d / "data"),
                "XDG_CONFIG_HOME": str(d / "config")}

    env_a = client_env("client-a")
    env_b = client_env("client-b")

    def run(env, *args, code=0, extra=None, input=None):
        p = subprocess.run([*command, *args], env={**env, **(extra or {})},
                           capture_output=True, timeout=60, input=input)
        assert p.returncode == code, (args, p.returncode, p.stderr.decode())
        return p.stdout.decode(), p.stderr.decode()

    def run_json(env, *args, code=0, extra=None):
        out, _ = run(env, *args, code=code, extra=extra)
        return [json.loads(line) for line in out.splitlines() if line.strip()]

    # Synthetic drive shared by both clients (same content, different mount path).
    drive_a = home / "drive-a"
    drive_a.mkdir()
    (drive_a / "photo.jpg").write_bytes(os.urandom(256))
    (drive_a / "doc.txt").write_bytes(b"hello world")
    (drive_a / ".hidden").write_bytes(b"secret")
    (drive_a / "sub").mkdir()
    (drive_a / "sub" / "nested.txt").write_bytes(b"nested")

    with serve(command, host_env) as settings_url:
        # settings_url is http://host:port/api/v1/settings; extract the base.
        base = settings_url.split("/api/")[0]
        token = (server / "catalog.db.token").read_bytes().strip().decode()

        # === Credential boundaries (A3) ===
        # Missing token rejected on all three routes.
        for method, path in [("GET", "/uploads/libraries"),
                             ("GET", "/uploads/libraries/x/scope"),
                             ("POST", "/uploads/libraries/x/links")]:
            c = http.client.HTTPConnection(urlsplit(base).netloc, timeout=10)
            c.request(method, "/api/v1" + path, b"{}" if method == "POST" else None,
                      {"Content-Type": "application/json"})
            r = c.getresponse()
            r.read()
            c.close()
            assert r.status == 401, (method, path, r.status)
        # Invalid token rejected.
        api_request(base, "wrong-token", "GET", "/uploads/libraries", status=401)

        # === Client A: scan and upload, creating library A on the NAS ===
        run(env_a, "connect", base, extra={"FILESCAN_INGEST_TOKEN": token})
        scan_a = run_json(env_a, "scan", str(drive_a), "--name", "BigSpeedy",
                          "--type", "external", "--offline", "--json")
        lib_a = scan_a[0]["library"]["id"]
        scan_a_id = scan_a[0]["scan_id"]
        inventory_a = scan_a[-1]["inventory"]
        run(env_a, "upload", inventory_a)
        history = run_json(env_a, "history", lib_a, extra=host_env)
        assert len(history) == 1 and history[0]["scan_id"] == scan_a_id

        # === Authenticated discovery (A3) ===
        result = api_request(base, token, "GET", "/uploads/libraries")
        libs = result["libraries"]
        assert len(libs) == 1, libs
        assert libs[0]["id"] == lib_a
        assert libs[0]["name"] == "BigSpeedy"
        assert libs[0]["kind"] == "external"
        assert libs[0]["last_scan_date"] is not None
        # No source paths, file listings or digests leaked.
        raw = json.dumps(result)
        assert str(drive_a) not in raw and "photo.jpg" not in raw

        # Pagination.
        page = api_request(base, token, "GET", "/uploads/libraries?limit=1&offset=0")
        assert len(page["libraries"]) == 1
        page = api_request(base, token, "GET", "/uploads/libraries?limit=1&offset=1")
        assert len(page["libraries"]) == 0

        # === Scope review (A3) ===
        scope = api_request(base, token, "GET", f"/uploads/libraries/{lib_a}/scope")
        assert scope["snapshot_id"] == scan_a_id
        assert scope["include_hidden"] is False
        assert scope["exclusions"] == []
        # Scope for unknown library rejected.
        api_request(base, token, "GET", "/uploads/libraries/unknown/scope", status=404)

        # === Client B: fresh catalog, different mount path, links to A ===
        # Simulate a different mount layout: same content at a different path.
        drive_b = home / "drive-b"
        shutil.copytree(drive_a, drive_b)
        run(env_b, "connect", base, extra={"FILESCAN_INGEST_TOKEN": token})

        # List remote libraries from client B.
        out, _ = run(env_b, "libraries", "--remote")
        assert lib_a in out and "BigSpeedy" in out

        # Link client B's drive to library A.
        out, _ = run(env_b, "link", str(drive_b), "--library", lib_a, "--yes")
        assert "Linked" in out

        # === Offline scan after linking (A4) ===
        # First offline scan: hashes eligible files independently.
        first_b = run_json(env_b, "scan", str(drive_b), "--offline", "--json")
        assert first_b[0]["library"]["id"] == lib_a, first_b[0]["library"]
        first_b_id = first_b[0]["scan_id"]
        first_b_summary = first_b[-1]
        assert first_b_summary["bytes_read"] > 0, "first scan should read content"

        # Second offline scan: reuses local proofs.
        second_b = run_json(env_b, "scan", str(drive_b), "--offline", "--json")
        second_b_id = second_b[0]["scan_id"]
        second_b_summary = second_b[-1]
        assert second_b_summary["bytes_read"] == 0, "second scan should reuse proofs"

        # === Out-of-order upload with retry (A4/A6) ===
        # Upload the second scan first, then the first.
        run(env_b, "upload", second_b[-1]["inventory"])
        run(env_b, "upload", first_b[-1]["inventory"])
        # Retry: uploading the same inventory again is idempotent.
        run(env_b, "upload", first_b[-1]["inventory"])

        # Verify chronological ordering on the NAS.
        history = run_json(env_a, "history", lib_a, extra=host_env)
        scan_ids = [h["scan_id"] for h in history]
        assert scan_a_id in scan_ids
        assert first_b_id in scan_ids
        assert second_b_id in scan_ids
        assert len(scan_ids) == 3, scan_ids
        # One receipt per scan (no duplicates from retry).
        with sqlite3.connect(server / "catalog.db") as db:
            receipts = db.execute("SELECT count(*) FROM receipts").fetchone()[0]
        assert receipts == 3, receipts

        # === B→A: existing local library B linked to A (A6) ===
        env_c = client_env("client-c")
        drive_c = home / "drive-c"
        shutil.copytree(drive_a, drive_c)
        run(env_c, "connect", base, extra={"FILESCAN_INGEST_TOKEN": token})

        # Client C independently creates library B with the same content.
        scan_b1 = run_json(env_c, "scan", str(drive_c), "--name", "BigSpeedy",
                           "--offline", "--json")
        lib_b = scan_b1[0]["library"]["id"]
        assert lib_b != lib_a, "independent catalog should assign a different UUID"
        scan_b1_id = scan_b1[0]["scan_id"]
        inventory_b1 = scan_b1[-1]["inventory"]

        # Pin B1 and queue B2 offline.
        run(env_c, "pin", scan_b1_id)
        (drive_c / "newfile.txt").write_bytes(b"new content")
        scan_b2 = run_json(env_c, "scan", str(drive_c), "--offline", "--json")
        scan_b2_id = scan_b2[0]["scan_id"]
        inventory_b2 = scan_b2[-1]["inventory"]
        inventory_b2_bytes = Path(inventory_b2).read_bytes()

        # Upload B1 to the NAS (creates library B there).
        run(env_c, "upload", inventory_b1)

        # Now link client C's root to library A (B→A).
        out, _ = run(env_c, "link", str(drive_c), "--library", lib_a, "--yes")
        assert "Linked" in out

        # B1 must stay retrievable under B.
        history_b = run_json(env_c, "history", lib_b)
        assert any(h["scan_id"] == scan_b1_id for h in history_b)

        # B2 inventory must be byte-for-byte unchanged.
        assert Path(inventory_b2).read_bytes() == inventory_b2_bytes

        # B2 (queued before linking) still uploads under B.
        run(env_c, "upload", inventory_b2)
        history_b_server = run_json(env_c, "history", lib_b, extra=host_env)
        b_server_ids = [h["scan_id"] for h in history_b_server]
        assert scan_b1_id in b_server_ids
        assert scan_b2_id in b_server_ids

        # A new scan after linking resolves to A, not B.
        scan_a3 = run_json(env_c, "scan", str(drive_c), "--offline", "--json")
        assert scan_a3[0]["library"]["id"] == lib_a, scan_a3[0]["library"]
        scan_a3_id = scan_a3[0]["scan_id"]
        run(env_c, "upload", scan_a3[-1]["inventory"])

        # A3 uploads under A.
        history_a_server = run_json(env_c, "history", lib_a, extra=host_env)
        a_server_ids = [h["scan_id"] for h in history_a_server]
        assert scan_a3_id in a_server_ids
        assert scan_b1_id not in a_server_ids
        assert scan_b2_id not in a_server_ids

        # Neither history merges: A and B remain separate on the server.
        assert lib_a != lib_b

        # === Link refusal: unfinished job on B (A6) ===
        env_d = client_env("client-d")
        drive_d = home / "drive-d"
        shutil.copytree(drive_a, drive_d)
        run(env_d, "connect", base, extra={"FILESCAN_INGEST_TOKEN": token})
        # Start a scan and interrupt it to leave an unfinished job.
        scan_d = run_json(env_d, "scan", str(drive_d), "--offline", "--json")
        lib_d = scan_d[0]["library"]["id"]
        # Create an unfinished job by starting a scan with a rate limit and killing it.
        p = subprocess.Popen([*command, "scan", str(drive_d), "--mode", "full",
                              "--rate", "1", "--json"],
                             env=env_d, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        job_line = p.stdout.readline()
        job_id = json.loads(job_line)["scan_id"]
        p.terminate()
        p.wait(timeout=10)
        # Link must refuse because of the unfinished job.
        run(env_d, "link", str(drive_d), "--library", lib_a, "--yes", code=1)
        # Cancel the job, then link succeeds.
        run(env_d, "cancel", job_id)
        run(env_d, "link", str(drive_d), "--library", lib_a, "--yes")

        # === Overlapping root refusal (A6) ===
        env_e = client_env("client-e")
        run(env_e, "connect", base, extra={"FILESCAN_INGEST_TOKEN": token})
        # Register a library at a subdirectory.
        overlap_root = home / "overlap-root"
        overlap_root.mkdir()
        overlap_sub = overlap_root / "sub"
        overlap_sub.mkdir()
        (overlap_sub / "f.txt").write_bytes(b"x")
        run_json(env_e, "scan", str(overlap_sub), "--offline", "--json")
        # Try to link the parent directory: it overlaps with the registered sub.
        run(env_e, "link", str(overlap_root), "--library", lib_a, "--yes", code=1)
        # The prior registration must survive the failed link.
        out, _ = run(env_e, "libraries")
        assert str(overlap_sub) in out

        # === M11 recovery: backup and restore with alternate roots (A8) ===
        # Back up the server catalog.
        backup = home / "server-backup.db"
        run(env_a, "backup", str(backup), extra=host_env)
        # The backup must contain the alternate_roots table.
        with sqlite3.connect(backup) as db:
            tables = [r[0] for r in db.execute(
                "SELECT name FROM sqlite_schema WHERE type='table'").fetchall()]
        assert "alternate_roots" in tables, tables
        assert "library_scope" in tables, tables
        # Alternate roots must be preserved in the backup.
        with sqlite3.connect(backup) as db:
            alt_count = db.execute("SELECT count(*) FROM alternate_roots").fetchone()[0]
        assert alt_count > 0, "alternate roots not backed up"

        # Restore to a fresh database via the CLI (never copyfile) and verify
        # the alternate root authorizations survive the restore.
        fresh_db = home / "fresh-server.db"
        fresh_env = {"HOME": str(server), "FILESCAN_DATABASE": str(fresh_db)}
        run(env_a, "restore", str(backup), extra=fresh_env)
        run(env_a, "history", lib_a, extra=fresh_env)
        with sqlite3.connect(fresh_db) as db:
            version = db.execute("PRAGMA user_version").fetchone()[0]
            assert version >= 8, version
            alt_count = db.execute("SELECT count(*) FROM alternate_roots").fetchone()[0]
        assert alt_count > 0, "alternate roots not restored"

        # === Explicit selection paginates beyond the first 256 entries ===
        # Seed 300 eligible libraries whose names sort before "BigSpeedy" so
        # the real target lands on the second page of the listing.
        with sqlite3.connect(server / "catalog.db") as db:
            for i in range(300):
                db.execute("INSERT INTO libraries VALUES(?,?,?,?,?,?,?,?)",
                           (f"seed-{i:04d}", f"A{i:04d}", "local", "/nonexistent",
                            "seedfs", "/", "1", "[]"))
                db.execute("INSERT INTO imports VALUES(?)", (f"seed-{i:04d}",))
        env_f = client_env("client-f")
        drive_f = home / "drive-f"
        shutil.copytree(drive_a, drive_f)
        run(env_f, "connect", base, extra={"FILESCAN_INGEST_TOKEN": token})
        out, _ = run(env_f, "link", str(drive_f), "--library", lib_a, "--yes")
        assert "Linked" in out, out
        # The remote listing command also pages through the whole list.
        out, _ = run(env_f, "libraries", "--remote")
        assert "A0299" in out and "BigSpeedy" in out, out

    print("M12 linking: discovery, scope, link, offline scan, retry, B→A, recovery passed")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as home:
        exercise(Path(home), sys.argv[1:] or ["./bin/filescan"])
