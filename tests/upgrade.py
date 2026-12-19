"""M12 upgrade from a real M11 backup.

Builds the M11 binary from `git archive 2943263` into a temporary directory
(no worktree), creates a synthetic M11 world with the M11 CLI only: a
receiver holding an imported library, and a client catalog with a pinned
snapshot and a queued offline delivery. Both catalogs are backed up with the
M11 CLI (schema v6), then restored and upgraded with the M12 CLI — never by
copying files — and revalidated: histories, pins, pending deliveries,
chronological ingestion of the legacy inventory, linking on the upgraded
catalogs, rejection of an unregistered replacement root and protected
outputs.

Usage: python3 -B tests/upgrade.py [m12-binary]
"""
import contextlib
import json
import os
from pathlib import Path
import selectors
import shutil
import sqlite3
import subprocess
import sys
import tempfile

M11_COMMIT = "2943263a063955ce72e2c138b4dbb6ce2b496737"


@contextlib.contextmanager
def serve(command, env):
    """Start a receiver and yield its base URL (no /api prefix)."""
    proc = subprocess.Popen([*command, "serve", "--listen", "127.0.0.1:0"],
                            env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    try:
        with selectors.DefaultSelector() as selector:
            selector.register(proc.stdout, selectors.EVENT_READ)
            assert selector.select(30), "startup timed out"
        line = proc.stdout.readline()
        assert line.startswith(b"FileScan listening on http://127.0.0.1:"), line
        yield line.decode().strip().split()[-1]
    finally:
        proc.terminate()
        proc.wait(timeout=15)


def build_m11(work):
    """Build the M11 binary from a git archive into a temporary directory."""
    work = work.resolve()
    repo = subprocess.run(["git", "rev-parse", "--show-toplevel"],
                          capture_output=True, text=True, check=True).stdout.strip()
    archive = work / "m11.tar"
    with open(archive, "wb") as f:
        subprocess.run(["git", "archive", M11_COMMIT], cwd=repo, stdout=f, check=True)
    src = work / "m11src"
    src.mkdir()
    subprocess.run(["tar", "-x", "-C", str(src), "-f", str(archive)], check=True)
    gotmp = work / "gotmp"
    gotmp.mkdir()
    env = {**os.environ, "GOTMPDIR": str(gotmp)}
    binary = work / "filescan-m11"
    subprocess.run(["go", "build", "-o", str(binary), "./cmd/filescan"],
                   cwd=src, env=env, check=True)
    out = subprocess.run([str(binary), "version"], capture_output=True, text=True, check=True)
    assert "M11" in out.stdout, out.stdout
    return str(binary)


def exercise(m12, work):
    m11 = build_m11(work)
    home = work / "home"
    home.mkdir()

    def client_env(name):
        d = home / name
        d.mkdir()
        return {"HOME": str(d), "XDG_DATA_HOME": str(d / "data"),
                "XDG_CONFIG_HOME": str(d / "config")}

    def run(command, env, *args, code=0, extra=None):
        p = subprocess.run([*command, *args], env={**env, **(extra or {})},
                           capture_output=True, timeout=120)
        assert p.returncode == code, (args, p.returncode, p.stderr.decode())
        return p.stdout.decode()

    def run_json(command, env, *args, code=0, extra=None):
        out = run(command, env, *args, code=code, extra=extra)
        return [json.loads(line) for line in out.splitlines() if line.strip()]

    def version(db):
        with sqlite3.connect(db) as conn:
            return conn.execute("PRAGMA user_version").fetchone()[0]

    # === M11 phase: imports, pins and a queued delivery, all via the M11 CLI ===
    server = home / "server"
    server.mkdir()
    host_env = {"HOME": str(server), "FILESCAN_DATABASE": str(server / "catalog.db")}
    env_a = client_env("client-a")
    drive = home / "drive"
    drive.mkdir()
    (drive / "file.txt").write_bytes(b"version one\n")

    with serve([m11], host_env) as base:
        token = (server / "catalog.db.token").read_bytes().strip().decode()
        run([m11], env_a, "connect", base, extra={"FILESCAN_INGEST_TOKEN": token})
        scan1 = run_json([m11], env_a, "scan", str(drive), "--name", "BigSpeedy",
                         "--offline", "--json")
        lib_a = scan1[0]["library"]["id"]
        scan1_id = scan1[0]["scan_id"]
        run([m11], env_a, "pin", scan1_id)
        run([m11], env_a, "upload", scan1[-1]["inventory"])
        # A second offline scan stays queued as a pending delivery.
        (drive / "file.txt").write_bytes(b"version two\n")
        (drive / "new.txt").write_bytes(b"new file\n")
        scan2 = run_json([m11], env_a, "scan", str(drive), "--offline", "--json")
        scan2_id = scan2[0]["scan_id"]
        inventory2 = Path(scan2[-1]["inventory"])
        inventory2_bytes = inventory2.read_bytes()
        # Back up both catalogs with the M11 CLI while the receiver runs.
        client_backup = home / "client-backup.db"
        server_backup = home / "server-backup.db"
        run([m11], env_a, "backup", str(client_backup))
        run([m11], env_a, "backup", str(server_backup), extra=host_env)

    # The backups are genuine schema v6 M11 artifacts.
    assert version(client_backup) == 6, version(client_backup)
    assert version(server_backup) == 6, version(server_backup)
    with sqlite3.connect(client_backup) as conn:
        assert conn.execute("SELECT count(*) FROM outbox WHERE accepted IS NULL").fetchone()[0] == 1
        assert conn.execute("SELECT pinned FROM snapshots WHERE id=?", (scan1_id,)).fetchone()[0] == 1

    # === M12 phase: restore and upgrade via the M12 CLI, never copyfile ===
    server2 = home / "server2"
    server2.mkdir()
    restored_server = server2 / "catalog.db"
    host_env2 = {"HOME": str(server2), "FILESCAN_DATABASE": str(restored_server)}
    run([m12], host_env2, "restore", str(server_backup))
    assert version(restored_server) == 6, "restore must not migrate; opening does"

    env_a2 = client_env("client-a2")
    restored_client = Path(env_a2["XDG_DATA_HOME"]) / "filescan" / "filescan.db"
    run([m12], env_a2, "restore", str(client_backup),
        extra={"FILESCAN_DATABASE": str(restored_client)})
    assert version(restored_client) == 6

    with serve([m12], host_env2) as base2:
        # Opening the restored catalogs with M12 migrates them to schema v8.
        assert version(restored_server) == 8, version(restored_server)
        token2 = (server2 / "catalog.db.token").read_bytes().strip().decode()
        history = run_json([m12], host_env2, "history", lib_a)
        assert [h["scan_id"] for h in history] == [scan1_id], history

        # The restored client catalog migrates on first use and keeps its
        # history, pin and queued delivery.
        run([m12], env_a2, "connect", base2, extra={"FILESCAN_INGEST_TOKEN": token2})
        history = run_json([m12], env_a2, "history", lib_a)
        assert {h["scan_id"] for h in history} == {scan1_id, scan2_id}, history
        assert version(restored_client) == 8, version(restored_client)
        with sqlite3.connect(restored_client) as conn:
            assert conn.execute("SELECT pinned FROM snapshots WHERE id=?",
                                (scan1_id,)).fetchone()[0] == 1, "pin lost in upgrade"
            pending = conn.execute(
                "SELECT path FROM outbox WHERE accepted IS NULL").fetchall()
            assert len(pending) == 1, pending
        # The queued M11 inventory is byte-for-byte unchanged and still
        # delivers under the original UUID in chronological order.
        assert inventory2.read_bytes() == inventory2_bytes
        run([m12], env_a2, "upload", str(inventory2))
        history = run_json([m12], host_env2, "history", lib_a)
        assert {h["scan_id"] for h in history} == {scan1_id, scan2_id}, history
        with sqlite3.connect(restored_server) as conn:
            receipts = conn.execute("SELECT count(*) FROM receipts").fetchone()[0]
            assert receipts == 2, receipts
            assert conn.execute("SELECT count(*) FROM alternate_roots").fetchone()[0] == 0
            # Chronological insertion by capture time, oldest first.
            order = [r[0] for r in conn.execute(
                "SELECT id FROM snapshots WHERE library=? ORDER BY seq", (lib_a,))]
            assert order == [scan1_id, scan2_id], order

        # === Linking works on the upgraded catalogs ===
        env_c = client_env("client-c")
        drive_c = home / "drive-c"
        shutil.copytree(drive, drive_c)
        run([m12], env_c, "connect", base2, extra={"FILESCAN_INGEST_TOKEN": token2})
        out = run([m12], env_c, "link", str(drive_c), "--library", lib_a, "--yes")
        assert "Linked" in out, out
        scan3 = run_json([m12], env_c, "scan", str(drive_c), "--offline", "--json")
        assert scan3[0]["library"]["id"] == lib_a, scan3[0]["library"]
        run([m12], env_c, "upload", scan3[-1]["inventory"])
        with sqlite3.connect(restored_server) as conn:
            assert conn.execute("SELECT count(*) FROM alternate_roots").fetchone()[0] == 1

        # === Legacy inventory ingestion and root validation after upgrade ===
        # A fresh M12 scan with the original root is accepted on the upgraded
        # receiver, proving ordinary legacy-format ingestion still works.
        scan4 = run_json([m12], env_a2, "scan", str(drive), "--offline", "--json")
        scan4_id = scan4[0]["scan_id"]
        run([m12], env_a2, "upload", scan4[-1]["inventory"])
        history = run_json([m12], host_env2, "history", lib_a)
        assert scan4_id in {h["scan_id"] for h in history}, history
        # The same kind of inventory with an unregistered root tuple is
        # rejected with a conflict. Only the root identity values in the
        # manifest header are rewritten (surgical replacement keeps the
        # header canonical Go JSON).
        (drive / "file.txt").write_bytes(b"version three\n")
        scan5 = run_json([m12], env_a2, "scan", str(drive), "--offline", "--json")
        scan5_id = scan5[0]["scan_id"]
        crafted = home / "crafted.filescan"
        shutil.copyfile(scan5[-1]["inventory"], crafted)
        import re
        with sqlite3.connect(crafted) as conn:
            raw = conn.execute("SELECT header FROM manifest").fetchone()[0]
            for field, value in [("filesystem", "craftedfs"), ("relative", "/crafted"),
                                 ("inode", "999999999")]:
                raw, n = re.subn(f'"{field}":"[^"]*"', f'"{field}":"{value}"', raw, count=1)
                assert n == 1, field
            conn.execute("UPDATE manifest SET header=?", (raw,))
            conn.commit()
        p = subprocess.run([m12, "upload", str(crafted)], env=env_a2,
                           capture_output=True, timeout=120)
        assert p.returncode != 0, "unregistered replacement root was accepted"
        assert b"HTTP 409" in p.stdout, p.stdout
        history = run_json([m12], host_env2, "history", lib_a)
        assert scan5_id not in {h["scan_id"] for h in history}, history

        # === Protected outputs survive the upgrade ===
        run([m12], env_a2, "scan", str(drive), "--offline", "--json")
        with open(drive / "file.txt", "ab") as unsafe:
            size = unsafe.tell()
            p = subprocess.run([m12, "scan", str(drive), "--offline", "--json"],
                               env=env_a2, stdout=subprocess.PIPE, stderr=unsafe,
                               timeout=120)
            assert p.returncode == 1, p.returncode
            assert unsafe.tell() == size, "diagnostic written inside the source"

    print("M12 upgrade: real M11 backup restored via CLI, migrated, histories, pins, "
          "queued deliveries, linking, rejection and output protection passed")


def main():
    m12 = os.path.abspath(sys.argv[1] if len(sys.argv) > 1 else "./bin/filescan")
    # Some hosts mount /tmp noexec; keep built binaries on the worktree volume.
    base = Path("bin/.tmp").resolve()
    base.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=base) as work:
        exercise(m12, Path(work))


if __name__ == "__main__":
    main()
