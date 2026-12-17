"""A3 storage check. Repeated scans must not copy all entry versions."""
import json
from pathlib import Path
import sqlite3
import subprocess
import tempfile


def measure(home):
    source = home / "source"
    source.mkdir()
    database = home / "catalog.db"
    env = {"HOME": str(home), "FILESCAN_DATABASE": str(database)}
    for number in range(3000):
        (source / str(number)).write_text(str(number))

    for scan in range(1, 7):
        if scan == 6:
            (source / "17").write_text("modified")
        with (home / "stream").open("w+b") as output:
            subprocess.run(["./bin/filescan", "scan", source, "--workers", "4"],
                           env=env, stdout=output, check=True, timeout=90)
            output.seek(0)
            for line in output:
                last = line
        summary = json.loads(last)
        assert summary["files"] == 3000 and summary["errors"] == 0
        assert summary["bytes_read"] == {1: 10890, 6: 8}.get(scan, 0)
        db = sqlite3.connect(database.as_uri() + "?mode=ro", uri=True)
        try:
            counts = db.execute("""
                SELECT (SELECT count(*) FROM snapshots), (SELECT count(*) FROM versions),
                       (SELECT count(*) FROM proofs), (SELECT count(*) FROM changes),
                       (SELECT count(*) FROM staged)
            """).fetchone()
        finally:
            db.close()
        rows = 3001 if scan == 6 else 3000
        assert counts == (scan, rows, rows, rows, 0), counts
    print("M3 storage passed with 6 snapshots and 3001 entry versions")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as home:
        measure(Path(home))
