"""M12 cross-platform inventory exchange: import a Darwin-produced inventory
on a Linux receiver and assert the imported snapshot matches the independently
computed manifest (paths, sizes and data-fork digests), with raw names
preserved and no symlink or resource-fork leakage.

Usage: python3 -B tests/exchange.py <artifact-dir> [command...]
The artifact dir holds inventory.filescan and manifest.json produced by
tests/macos_apfs.py on the Apple Silicon runner.
"""
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile

from install import serve


def exercise(command, artifact):
    artifact = Path(artifact)
    man = json.loads((artifact / "manifest.json").read_text())
    inventory = artifact / "inventory.filescan"
    assert inventory.exists(), inventory

    with tempfile.TemporaryDirectory() as home:
        server = Path(home) / "server"
        server.mkdir()
        host_env = {"HOME": str(server), "FILESCAN_DATABASE": str(server / "catalog.db")}
        client = Path(home) / "client"
        client.mkdir()
        client_env = {"HOME": str(client), "XDG_DATA_HOME": str(client / "data"),
                      "XDG_CONFIG_HOME": str(client / "config")}

        def run(env, *args, code=0, extra=None):
            p = subprocess.run([*command, *args], env={**env, **(extra or {})},
                               capture_output=True, timeout=120)
            assert p.returncode == code, (args, p.returncode, p.stderr.decode())
            return p.stdout.decode()

        with serve(command, host_env) as settings_url:
            base = settings_url.split("/api/")[0]
            token = (server / "catalog.db.token").read_bytes().strip().decode()
            run(client_env, "connect", base, extra={"FILESCAN_INGEST_TOKEN": token})
            out = run(client_env, "upload", str(inventory))
            events = [json.loads(line) for line in out.splitlines() if line.strip()]
            assert any(e.get("type") == "accepted" for e in events), events

            # The imported library and snapshot exist on the Linux receiver.
            import sqlite3
            with sqlite3.connect(server / "catalog.db") as db:
                libs = [r[0] for r in db.execute("SELECT id FROM libraries")]
                assert len(libs) == 1, libs
                lib_id = libs[0]
                scans = [r[0] for r in db.execute(
                    "SELECT id FROM snapshots WHERE library=?", (lib_id,))]
                assert len(scans) == 1, scans
                scan_id = scans[0]

            history = [json.loads(line) for line in
                       run(client_env, "history", lib_id, extra=host_env).splitlines()]
            assert [h["scan_id"] for h in history] == [scan_id], history

            # The retained snapshot matches the independent Darwin manifest.
            records = [json.loads(line) for line in
                       run(client_env, "snapshot", scan_id, extra=host_env).splitlines()]
            entries = {r["path"]: r["file"] for r in records if r.get("type") == "entry"}
            for f in man["files"]:
                got = entries.get(f["path"])
                assert got is not None, ("missing entry", f["path"])
                assert got["size"] == f["size"], (f["path"], got["size"], f["size"])
                assert got.get("md5") == f["md5"], (f["path"], got.get("md5"), f["md5"])
            for s in man["symlinks"]:
                assert s["path"] not in entries, ("symlink leaked", s["path"])
            # Raw unicode names survive the exchange byte-for-byte.
            assert any("caf\u00e9.txt" == p for p in entries), list(entries)
            # The resource fork did not enter the digest: resource.txt matches
            # its data-fork-only md5 computed independently on Darwin.
            res = next(f for f in man["files"] if f["path"] == "resource.txt")
            assert entries["resource.txt"]["md5"] == res["md5"]

    print("cross-platform exchange: Darwin inventory imported on Linux matches the independent manifest")


if __name__ == "__main__":
    artifact = sys.argv[1] if len(sys.argv) > 1 else "bin/exchange"
    exercise(sys.argv[2:] or ["./bin/filescan"], artifact)
