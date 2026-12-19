"""Inject faults between a real CLI and server, using only disposable libraries."""
import http.client
import json
import os
from pathlib import Path
import pty
import select
import sqlite3
import subprocess
import tempfile
import termios
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import urlsplit

from install import serve


class Proxy(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def forward(self):
        state = self.server
        size = int(self.headers.get("Content-Length", 0))
        data = self.rfile.read(size)
        upstream = http.client.HTTPConnection(state.host, timeout=15)
        if self.path.endswith("/uploads"):
            scan = json.loads(data)["scan_id"]
            state.requests.append(scan)
            state.finalized.append({f.name.split(".")[0][:36] for f in state.home.rglob("*.filescan")})
            if scan == state.reject:
                self.send_error(422)
                return
        if self.command == "PATCH":
            offset = int(self.headers["Upload-Offset"])
            state.offsets.append(offset)
            if state.drop_chunk and offset:
                # Close both connections halfway through the second PATCH.
                upstream.request("PATCH", self.path, data[:size // 2], dict(self.headers))
                upstream.close()
                return
        upstream.request(self.command, self.path, data, dict(self.headers))
        reply = upstream.getresponse()
        body = reply.read()
        upstream.close()
        if state.lose_receipt and self.path.endswith("/complete") and reply.status == 200:
            return
        self.send_response(reply.status)
        self.end_headers()
        self.wfile.write(body)

    do_POST = do_PATCH = forward


def interactive_connect(env, url, token, interrupt=False):
    master, slave = pty.openpty()
    try:
        proc = subprocess.Popen(["./bin/filescan", "connect", url], env=env,
                                stdin=slave, stdout=slave, stderr=slave)
        assert select.select([master], [], [], 5)[0]
        assert b"Ingest token" in os.read(master, 200)
        for _ in range(100):
            if not termios.tcgetattr(slave)[3] & termios.ECHO:
                break
            time.sleep(.01)
        else:
            raise AssertionError("prompt did not turn echo off")
        if interrupt:
            proc.terminate()
            assert proc.wait(timeout=10) == 130
            assert termios.tcgetattr(slave)[3] & termios.ECHO
            return
        os.write(master, token + b"\n")
        assert proc.wait(timeout=10) == 0
        assert token not in os.read(master, 4096)
    finally:
        os.close(slave)
        os.close(master)


def exercise(home):
    env = {"HOME": str(home / "client")}
    db = home / "server/catalog.db"
    host = {"HOME": str(db.parent), "FILESCAN_DATABASE": str(db)}
    token = b""

    def run(*args, code=0, extra=None):
        p = subprocess.run(["./bin/filescan", *args], env={**env, **(extra or {})},
                           stdin=subprocess.DEVNULL, capture_output=True, timeout=30)
        assert not token or token not in p.stderr + p.stdout
        assert p.returncode == code, (args, p.returncode, p.stderr)
        return [json.loads(line) for line in p.stdout.splitlines()]

    def pending():
        return [r for r in run("status") if r["type"] == "pending"]

    def drive(name):
        root = home / name
        root.mkdir()
        (root / "file").write_bytes(os.urandom(256))
        return root

    def accepted():
        with sqlite3.connect(db) as conn:
            return {r[0] for r in conn.execute("SELECT id FROM snapshots")}

    run("upload", code=2)
    run("connect", "https://invalid.invalid", code=1)
    with serve(["./bin/filescan"], host) as settings, ThreadingHTTPServer(("127.0.0.1", 0), Proxy, bind_and_activate=False) as proxy:
        proxy.server_bind()
        proxy.host = urlsplit(settings).netloc
        proxy.home, proxy.requests, proxy.offsets, proxy.finalized = home, [], [], []
        proxy.reject, proxy.drop_chunk, proxy.lose_receipt = None, False, False
        url = f"http://127.0.0.1:{proxy.server_port}"
        token = Path(str(db) + ".token").read_bytes().strip()
        interactive_connect(env, url, token, interrupt=True)
        interactive_connect(env, url, token)
        # Proxy remains unreachable until the third scan has started.
        ids = set()
        for name in ("one", "two"):
            root = drive(name)
            end, = run("scan", root, "--offline", "--quiet", "--scan-dir", home / (name + " scans"))
            ids.add(end["scan_id"])
            root.rename(home / (name + "-disconnected"))
        assert len(pending()) == 2 and not accepted()
        proxy.reject = end["scan_id"]
        root = drive("three")
        (root / "large").write_bytes(os.urandom(256 * 1024))
        proc = subprocess.Popen(["./bin/filescan", "scan", root, "--rate", "131072", "--json"],
                                stdout=subprocess.PIPE, stderr=subprocess.PIPE, env=env)
        scope = json.loads(proc.stdout.readline())
        ids.add(scope["scan_id"])
        proxy.server_activate()
        threading.Thread(target=proxy.serve_forever, daemon=True).start()
        output, progress = proc.communicate(timeout=20)
        assert token not in output + progress and proc.returncode == 3
        assert b"bytes_per_second" in progress
        events = [json.loads(line) for line in output.splitlines()]
        assert events[-4]["type"] == "summary"
        assert set(proxy.requests) == ids and len(proxy.requests) == 3
        assert all(ids <= files for files in proxy.finalized)
        assert accepted() == ids - {proxy.reject}
        missed, = pending()
        assert missed["scan_id"] == proxy.reject and missed["path"] in missed["retry"]
        proxy.reject = None
        fourth, *sent = run("scan", drive("four"), "--quiet")
        ids.add(fourth["scan_id"])
        assert len(sent) == 2 and len(proxy.requests) == 5
        assert all(fourth["scan_id"] in files for files in proxy.finalized[3:])
        assert set(proxy.requests[3:]) == {fourth["scan_id"], missed["scan_id"]}
        assert not pending() and accepted() == ids

        # No delivery on an explicit offline resume, even with live connectivity.
        count = len(proxy.requests)
        paused = subprocess.Popen(["./bin/filescan", "scan", root, "--offline", "--mode", "full",
                                   "--rate", "1", "--scan-dir", home / "saved"],
                                  env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        job = json.loads(paused.stdout.readline())["scan_id"]
        paused.terminate()
        paused.communicate(timeout=10)
        assert paused.returncode == 130
        resumed, = run("resume", job, "--rate", "0", "--quiet")
        assert Path(resumed["inventory"]).parent == home / "saved"
        assert len(proxy.requests) == count
        run("upload", resumed["inventory"])

        proxy.lose_receipt = True
        lost, failed = run("scan", root, "--quiet", code=3)
        assert failed["type"] == "pending" and lost["scan_id"] in accepted()
        proxy.lose_receipt = False
        offsets = proxy.offsets[:]
        run("upload", lost["inventory"])
        assert not pending() and proxy.offsets == offsets

        proxy.offsets.clear()
        proxy.drop_chunk = True
        large = drive("large")
        for i in range(1800):
            (large / (str(i) + "x" * 140)).touch()
        end, failed = run("scan", large, "--quiet", code=3)
        assert proxy.offsets == [0, 1 << 20] and end["scan_id"] not in accepted()
        large.rename(home / "disconnected")
        proxy.drop_chunk = False
        run("upload", end["inventory"])
        assert proxy.offsets[2] == 1 << 20 and end["scan_id"] in accepted()
        assert not pending()

        run("connect", url, extra={"FILESCAN_INGEST_TOKEN": os.urandom(32).hex()})
        (root / "file").chmod(0)
        try:
            bad, error = run("scan", root, "--quiet", "--mode", "full", code=3)
            assert bad["errors"] == 1
        finally:
            (root / "file").chmod(0o600)
        assert "401" in error["result"] and bad["scan_id"] not in accepted()
        interactive_connect(env, url, token)
        run("upload", bad["inventory"])
        assert not pending()
        assert all(token not in f.read_bytes() for f in home.rglob("*.filescan"))
        proxy.shutdown()

    # With the listener gone, completion must still yield a recoverable file.
    end, failure = run("scan", root, "--quiet", code=3)
    assert Path(end["inventory"]).is_file() and failure["retry"] == pending()[0]["retry"]
    with serve(["./bin/filescan"], host) as settings:
        run("connect", settings.split("/api/")[0], extra={"FILESCAN_INGEST_TOKEN": token.decode()})
        run("upload", end["inventory"])
        assert not pending() and end["scan_id"] in accepted()


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as home:
        exercise(Path(home))
    print("A5 automatic delivery, interruption, retry and receipt checks passed")
