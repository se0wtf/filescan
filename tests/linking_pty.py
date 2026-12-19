"""M12 A5 interactive flows on a real PTY (stdlib pty only): duplicate-name
warning with cancel (no registration), separate creation and explicit link,
case-folded and NFC-equivalent name matching, link command confirmation and
cancellation, non-terminal confirmation refusal, hidden-file opt-out and
endpoint binding of the root authorization.

Uses generated fixtures only, the real CLI binary and real HTTP servers.
"""
import json
import os
from pathlib import Path
import pty
import select
import shutil
import subprocess
import sys
import tempfile
import time

from install import serve


def run_pty(command, env, args, script, timeout=60):
    """Run a command with stdin/stdout/stderr on one PTY.

    script is a list of (wait_for, send) pairs: wait until wait_for bytes
    appear in the output, then write send to the master. Returns
    (returncode, output).
    """
    master, slave = pty.openpty()
    proc = subprocess.Popen([*command, *args], env=env, stdin=slave,
                            stdout=slave, stderr=slave, close_fds=True)
    os.close(slave)
    output = b""

    def pump(deadline):
        nonlocal output
        while time.monotonic() < deadline:
            ready, _, _ = select.select([master], [], [], 0.25)
            if not ready:
                if proc.poll() is not None:
                    return False
                continue
            try:
                chunk = os.read(master, 4096)
            except OSError:
                return False
            if not chunk:
                return False
            output += chunk
        return True

    try:
        for wait_for, send in script:
            deadline = time.monotonic() + timeout
            while wait_for not in output:
                if proc.poll() is not None or time.monotonic() > deadline:
                    raise AssertionError(
                        f"prompt {wait_for!r} never appeared; output={output!r}")
                pump(min(deadline, time.monotonic() + 1))
            os.write(master, send)
        deadline = time.monotonic() + timeout
        while proc.poll() is None:
            if time.monotonic() > deadline:
                proc.kill()
                raise AssertionError(f"timed out; output={output!r}")
            pump(min(deadline, time.monotonic() + 1))
        proc.wait(timeout=10)
        pump(time.monotonic() + 2)
    finally:
        os.close(master)
        if proc.poll() is None:
            proc.kill()
    return proc.returncode, output


def exercise(home, command):
    server = home / "server"
    server.mkdir()
    host_env = {"HOME": str(server), "FILESCAN_DATABASE": str(server / "catalog.db")}

    def client_env(name):
        d = home / name
        d.mkdir()
        return {"HOME": str(d), "XDG_DATA_HOME": str(d / "data"),
                "XDG_CONFIG_HOME": str(d / "config")}

    def run(env, *args, code=0, extra=None):
        p = subprocess.run([*command, *args], env={**env, **(extra or {})},
                           capture_output=True, timeout=60)
        assert p.returncode == code, (args, p.returncode, p.stderr.decode())
        return p.stdout.decode(), p.stderr.decode()

    def run_json(env, *args, code=0, extra=None):
        out, _ = run(env, *args, code=code, extra=extra)
        return [json.loads(line) for line in out.splitlines() if line.strip()]

    # Synthetic drive shared by all clients (same content, different paths).
    drive_a = home / "drive-a"
    drive_a.mkdir()
    (drive_a / "photo.jpg").write_bytes(os.urandom(256))
    (drive_a / "doc.txt").write_bytes(b"hello world")
    (drive_a / ".hidden").write_bytes(b"secret")

    with serve(command, host_env) as settings_url:
        base = settings_url.split("/api/")[0]
        token = (server / "catalog.db.token").read_bytes().strip().decode()

        # Client A scans with hidden files included and uploads: the remote
        # scope then carries include_hidden=true for opt-out testing.
        env_a = client_env("client-a")
        run(env_a, "connect", base, extra={"FILESCAN_INGEST_TOKEN": token})
        scan_a = run_json(env_a, "scan", str(drive_a), "--name", "STRASSE",
                          "--type", "external", "--include-hidden", "--offline", "--json")
        lib_a = scan_a[0]["library"]["id"]
        run(env_a, "upload", scan_a[-1]["inventory"])

        # === A5 cancel: no registration is created ===
        env_b = client_env("client-b")
        drive_b = home / "straße"  # case-folds to "strasse" == "STRASSE"
        shutil.copytree(drive_a, drive_b)
        run(env_b, "connect", base, extra={"FILESCAN_INGEST_TOKEN": token})
        code, out = run_pty(command, env_b, ["scan", str(drive_b)], [
            (b"or 'cancel' to abort:", b"cancel\n"),
        ])
        assert code == 1, (code, out)
        assert b"cancelled" in out, out
        # Proper case folding matched "straße" against "STRASSE" (ß -> ss).
        assert b"STRASSE" in out, out
        listing, _ = run(env_b, "libraries")
        assert lib_a not in listing and "stra" not in listing, listing

        # === A5 create: separate registration proceeds ===
        code, out = run_pty(command, env_b, ["scan", str(drive_b)], [
            (b"or 'cancel' to abort:", b"create\n"),
        ])
        assert code == 0, (code, out)
        listing, _ = run(env_b, "libraries")
        assert lib_a not in listing, listing
        lib_b = [line.split()[0] for line in listing.splitlines()
                 if line.strip() and not line.startswith("LIBRARY_ID")][0]
        assert lib_b != lib_a

        # === A5 link: entering a candidate ID links, then the scan runs under it ===
        env_c = client_env("client-c")
        drive_c = home / "Strasse"  # NFC + case-fold equivalent name
        shutil.copytree(drive_a, drive_c)
        run(env_c, "connect", base, extra={"FILESCAN_INGEST_TOKEN": token})
        code, out = run_pty(command, env_c, ["scan", str(drive_c)], [
            (b"or 'cancel' to abort:", lib_a.encode() + b"\n"),
            (b"Type 'link' to confirm:", b"link\n"),
        ])
        assert code == 0, (code, out)
        assert b"Prior association" not in out, out
        assert b"Linked" in out, out
        history = run_json(env_c, "history", lib_a)
        assert len(history) == 1, history

        # === link command: cancellation leaves both catalogs unchanged ===
        env_d = client_env("client-d")
        # Global exclusions from the local config must be disclosed during
        # linking as filters applied in addition to the inherited ones.
        config_dir = Path(env_d["XDG_CONFIG_HOME"]) / "filescan"
        config_dir.mkdir(parents=True)
        (config_dir / "config.toml").write_text('exclude = ["*.tmp"]\n')
        drive_d = home / "drive-d"
        shutil.copytree(drive_a, drive_d)
        run(env_d, "connect", base, extra={"FILESCAN_INGEST_TOKEN": token})
        code, out = run_pty(command, env_d, ["link", str(drive_d), "--library", lib_a], [
            (b"Type 'link' to confirm:", b"no\n"),
        ])
        assert code == 1, (code, out)
        assert b"cancelled" in out, out
        assert b"Local filters: *.tmp" in out, out
        listing, _ = run(env_d, "libraries")
        assert lib_a not in listing, listing

        # === link command: non-terminal runs require --yes ===
        run(env_d, "link", str(drive_d), "--library", lib_a, code=1)

        # === link command: explicit PTY confirmation succeeds ===
        code, out = run_pty(command, env_d, ["link", str(drive_d), "--library", lib_a], [
            (b"Type 'link' to confirm:", b"link\n"),
        ])
        assert code == 0, (code, out)
        assert b"Hidden:      true" in out, out
        assert b"Linked" in out, out

        # === Hidden opt-out: inherited inclusion can be declined per run ===
        # Default scan after linking inherits include_hidden=true.
        inherited = run_json(env_d, "scan", str(drive_d), "--offline", "--json")
        assert inherited[-1]["files"] == 3 and inherited[-1]["excluded"] == 0, inherited[-1]
        # Explicit opt-out excludes the hidden file again.
        optout = run_json(env_d, "scan", str(drive_d), "--offline", "--json",
                          "--include-hidden=false")
        assert optout[-1]["files"] == 2 and optout[-1]["excluded"] == 1, optout[-1]

        # === Endpoint binding: the authorization exists only on the ===
        # === confirmed NAS connection ===
        server2 = home / "server2"
        server2.mkdir()
        host_env2 = {"HOME": str(server2), "FILESCAN_DATABASE": str(server2 / "catalog.db")}
        with serve(command, host_env2) as settings_url2:
            base2 = settings_url2.split("/api/")[0]
            token2 = (server2 / "catalog.db.token").read_bytes().strip().decode()
            # Import library A on the second server from client A's inventory.
            run(env_a, "connect", base2, extra={"FILESCAN_INGEST_TOKEN": token2})
            run(env_a, "upload", scan_a[-1]["inventory"])
            # Client D's linked root is authorized on the first server only.
            scan_d = run_json(env_d, "scan", str(drive_d), "--offline", "--json")
            inventory_d = scan_d[-1]["inventory"]
            run(env_d, "connect", base, extra={"FILESCAN_INGEST_TOKEN": token})
            run(env_d, "upload", inventory_d)
            history1 = run_json(env_d, "history", lib_a, extra=host_env)
            assert any(h["scan_id"] == scan_d[0]["scan_id"] for h in history1), history1
            # The same inventory is rejected on the second server, where no
            # alternate root was confirmed for this client root identity.
            run(env_d, "connect", base2, extra={"FILESCAN_INGEST_TOKEN": token2})
            run(env_d, "upload", inventory_d, code=3)
            history2 = run_json(env_d, "history", lib_a, extra=host_env2)
            assert not any(h["scan_id"] == scan_d[0]["scan_id"] for h in history2), history2

    print("M12 PTY linking: A5 cancel/create/link, case folding, confirmation, opt-out and endpoint binding passed")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as home:
        exercise(Path(home), sys.argv[1:] or ["./bin/filescan"])
