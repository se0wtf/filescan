"""Two independent CLI scans sharing one synthetic SQLite catalog."""
import hashlib
import json
import os
import select
from pathlib import Path
import signal
import sqlite3
import subprocess
import tempfile
import time

CLI = "./bin/filescan"


def pair(delay):
    with tempfile.TemporaryDirectory() as home:
        base = Path(home)
        db = base / "catalog.db"
        queue = base / "queue"
        env = dict(HOME=home, FILESCAN_DATABASE=str(db), FILESCAN_SCAN_DIR=str(queue))
        for name, count in (("A", 3000), ("B", 600)):
            root = base / name
            root.mkdir()
            for i in range(count):
                (root / str(i)).write_text(name)

        def start(name, output):
            return subprocess.Popen([CLI, "scan", base / name, "--name", name,
                                     "--type", "external", "--mode", "full",
                                     "--workers", "1", "--offline"], env=env,
                                    stdout=output, stderr=subprocess.PIPE, bufsize=0)

        # Backpressure on stdout holds B between its first and second checkpoints.
        with (base / "a.out").open("wb") as output, start("B", subprocess.PIPE) as b:
            prefix = b.stdout.readline() + b.stdout.readline()
            assert prefix, b.stderr.read()
            with start("A", output) as a, sqlite3.connect(db, timeout=0) as conn:
                try:
                    if delay:
                        # During export A creates a partial file. Only publication
                        # takes the catalog writer lock after that point.
                        while a.poll() is None:
                            if next(queue.glob(".partial-*"), None):
                                try:
                                    conn.execute("BEGIN IMMEDIATE")
                                    conn.rollback()
                                except sqlite3.OperationalError as err:
                                    assert err.sqlite_errorcode == sqlite3.SQLITE_BUSY
                                    a.send_signal(signal.SIGSTOP)
                                    break
                            time.sleep(.002)
                        else:
                            raise AssertionError("missed publication")
                        # Drain both pipes. Progress counts the pending record
                        # before Stage, stdout emits it only after Stage succeeds.
                        try:
                            b.communicate(timeout=2.2)
                            raise AssertionError("B exited before lock release")
                        except subprocess.TimeoutExpired as pending:
                            progress = json.loads(pending.stderr.splitlines()[-1])
                            emitted = 1 + len((pending.output or b"").splitlines())
                            assert progress["files"] == emitted + 1 <= 257
                        time.sleep(delay)
                finally:
                    if delay:
                        a.send_signal(signal.SIGCONT)
                data, errors = b.communicate(timeout=20)
                assert b.returncode == 0, errors
                for line in errors.splitlines():
                    assert json.loads(line)["type"] == "progress"
                _, errors = a.communicate(timeout=20)
                assert a.returncode == 0, errors
                for name, count, raw in (("A", 3000, (base / "a.out").read_bytes()),
                                         ("B", 600, prefix + data)):
                    header, *records, summary = map(json.loads, raw.splitlines())
                    assert len(records) == summary["files"] == count and not summary["errors"]
                    assert {r["path"] for r in records} == {str(i) for i in range(count)}
                    for table in ("snapshots", "outbox"):
                        assert conn.execute(f"SELECT count(*) FROM {table} WHERE id=?",
                                            (header["scan_id"],)).fetchone() == (1,)
                    with sqlite3.connect(summary["inventory"]) as inv:
                        rows = inv.execute("SELECT path,record,proof FROM entries").fetchall()
                        assert {p.decode() for p, _, _ in rows} == {r["path"] for r in records}
                        for _, record, proof in rows:
                            assert json.loads(record)["file"]["size"] == 1
                            assert json.loads(proof)["md5"] == hashlib.md5(name.encode()).hexdigest()
        print("concurrent scans passed, delay", delay)


def interrupt_and_resume():
    with tempfile.TemporaryDirectory() as home:
        base = Path(home)
        db, queue, root = base / "catalog.db", base / "queue", base / "drive"
        env = dict(HOME=home, FILESCAN_DATABASE=str(db), FILESCAN_SCAN_DIR=str(queue))
        root.mkdir()
        for i in range(3000):
            (root / str(i)).write_text("original")
        with subprocess.Popen([CLI, "scan", root, "--name", "test", "--offline",
                               "--mode", "full", "--workers", "1"], env=env,
                              stdout=subprocess.PIPE, stderr=subprocess.PIPE) as p:
            scan_id = json.loads(p.stdout.readline())["scan_id"]
            saved = json.loads(p.stdout.readline())["path"]
            with sqlite3.connect(db) as conn:
                conn.execute("BEGIN IMMEDIATE")
                try:
                    p.communicate(timeout=1.5)
                    raise AssertionError("scan did not block")
                except subprocess.TimeoutExpired as pending:
                    assert json.loads(pending.stderr.splitlines()[-1])["files"] <= 257
                p.send_signal(signal.SIGINT)
                assert p.wait(timeout=2) == 130
                assert conn.execute("SELECT count(*) FROM staged").fetchone() == (1,)
                assert conn.execute("SELECT count(*) FROM snapshots").fetchone() == (0,)
                conn.rollback()

        # Intercept the resume during standalone export, before publication.
        master, slave = os.openpty()
        try:
            with subprocess.Popen([CLI, "resume", scan_id], env=env, stdout=slave,
                                  stderr=slave) as p, sqlite3.connect(db) as conn:
                end = time.monotonic() + 15
                while not next(queue.glob(".partial-*"), None):
                    assert p.poll() is None and time.monotonic() < end
                    time.sleep(.001)
                conn.execute("BEGIN IMMEDIATE")
                assert not conn.execute("SELECT count(*) FROM snapshots").fetchone()[0]
                time.sleep(7)
                conn.rollback()
                assert p.wait(timeout=10) == 0
                output = b""
                while select.select([master], [], [], 0)[0]:
                    output += os.read(master, 8192)
                assert output.count(b"Waiting for another catalog writer") == 1, output
                assert output.index(b"Finalizing") < output.index(b"Waiting")
                assert conn.execute("SELECT id FROM snapshots").fetchall() == [(scan_id,)]
                assert conn.execute("SELECT id FROM outbox").fetchall() == [(scan_id,)]
                assert len(list(queue.glob("*.filescan"))) == 1
                with sqlite3.connect(next(queue.glob("*.filescan"))) as inv:
                    proof, = inv.execute("SELECT proof FROM entries WHERE path=?",
                                         (saved.encode(),)).fetchone()
                    assert json.loads(proof)["md5"] == hashlib.md5(b"original").hexdigest()
        finally:
            os.close(slave)
            os.close(master)
        print("SIGINT and resumed publication passed")


if __name__ == "__main__":
    pair(0)
    pair(7)
    interrupt_and_resume()
