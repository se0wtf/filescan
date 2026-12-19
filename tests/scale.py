"""A10. Generate a disposable production-schema catalog, then use the packaged API."""
import argparse
import json
import math
import os
from pathlib import Path
import shutil
import resource
import subprocess
import tempfile
import threading
import time
from urllib.request import Request, urlopen

binary = str(Path("bin/filescan").resolve())
clock = time.monotonic


def log(**fields):
    print(json.dumps(fields), flush=True)


def low_space(root):
    # Check physical free space as we go. Logical file lengths overestimate
    # consumption on compressed volumes. Leave room to shut down cleanly.
    available = shutil.disk_usage(root).free
    if available < 1 << 30:
        log(failure="low disk space", available_bytes=available)
        return True
    return False


def seed(root, db, rows):
    # SQLite caches its temporary directory at initialization. Import only
    # after main has selected the disposable directory on the catalog disk.
    import sqlite3

    # Derive headers and identities from real scans. Only the two synthetic
    # snapshots below bypass ingestion. No input database path is accepted.
    start = clock()
    for name in ("left", "right"):
        folder = root / name
        folder.mkdir()
        (folder / "seed").write_bytes(b"x")
        subprocess.run([binary, "scan", folder, "--offline", "--quiet"],
                       env={"HOME": str(root), "FILESCAN_DATABASE": str(db)},
                       stdout=subprocess.DEVNULL, check=True)
    conn = sqlite3.connect(db)
    conn.set_progress_handler(lambda: int(low_space(root)), 1000000)
    try:
        # Bulk load in path order and rebuild the original indexes verbatim.
        # These settings are confined to the disposable generator connection.
        conn.executescript("""
        PRAGMA journal_mode=OFF;
        PRAGMA synchronous=OFF;
        PRAGMA cache_size=-131072;
        PRAGMA temp_store=FILE;
        DELETE FROM versions; DELETE FROM proofs; DELETE FROM changes;
        DELETE FROM entries; DELETE FROM trigrams; DELETE FROM outbox;
        """)
        indexes = conn.execute("""SELECT name,sql FROM sqlite_schema WHERE type='index'
          AND tbl_name IN ('versions','proofs','entries','trigrams','changes') AND sql IS NOT NULL""").fetchall()
        for name, _ in indexes:
            conn.execute("DROP INDEX " + name)
        conn.execute("""CREATE TEMP TABLE batch AS WITH RECURSIVE n(i) AS
          (VALUES(0) UNION ALL SELECT i+1 FROM n WHERE i<9999)
          SELECT i,printf('%03d',i%1000) name FROM n""")
        n = rows // 2
        unit = n // 10
        for seq, lib in conn.execute("SELECT seq,library FROM snapshots ORDER BY seq").fetchall():
            conn.execute("UPDATE snapshots SET totals=? WHERE seq=?",
                         (json.dumps(dict(files=n, bytes=n*4096, errors=0, excluded=0, bytes_read=n*4096)), seq))
            conn.execute("UPDATE coverage_stats SET verified=?,distinct_content=?,unique_bytes=? WHERE library=?",
                         (n, 9*unit, 9*unit*4096, lib))
            for offset in range(0, n, 10000):
                # Ten percent duplicate the first block. The right side
                # substitutes new content at the preceding tenth of paths.
                args = dict(offset=offset, seq=seq, lib=lib, n=n, unit=unit)
                conn.execute("""CREATE TEMP TABLE part AS WITH items AS
                  (SELECT :offset+i k,name,printf('d%06d/',(:offset+i)/1000) parent
                   FROM batch WHERE :offset+i<:n)
                  SELECT k,name,parent,parent||name path,83+CASE
                    WHEN k>=9*:unit THEN k-9*:unit
                    WHEN k>=8*:unit AND :seq=2 THEN k+:unit ELSE k END digest
                  FROM items""", args)
                conn.execute("""INSERT INTO versions SELECT :lib,CAST(path AS BLOB),:seq,NULL,
                  printf('{"type":"entry","path":"%s","file":{"name":"%s","extension":"","size":4096,
                  "inode":"%d","mtime":"2023-11-14T22:13:20Z","ctime":"2023-11-14T22:13:20Z"}}',
                  path,name,k+1),'2023-11-14T22:13:20Z' FROM part""", args)
                conn.execute("""INSERT INTO proofs SELECT :lib,CAST(path AS BLOB),:seq,NULL,
                  printf('{"blake3":"%064x","md5":"%032x","verified_at":"2023-11-14T22:13:20Z"}',
                  digest,digest) FROM part""", args)
                conn.execute("""INSERT INTO entries SELECT (:seq-1)*:n+k+1,:lib,CAST(path AS BLOB),
                  :seq,CAST(parent AS BLOB),name,'',4096,1700000000 FROM part""", args)
                conn.execute("INSERT INTO trigrams SELECT name,(:seq-1)*:n+k+1 FROM part", args)
                conn.execute("INSERT INTO changes SELECT :seq,CAST(path AS BLOB),'added',NULL,NULL FROM part", args)
                conn.execute("DROP TABLE part")
                conn.commit()
                if (offset+10000) % 1000000 == 0:
                    log(side=seq, loaded=offset+10000, elapsed=clock()-start)
        load = clock()-start
        tables = db.stat().st_size
        for name, ddl in indexes:
            conn.execute(ddl)
            if rows >= 10000000:
                log(index=name, elapsed=clock()-start, db=db.stat().st_size)
        conn.execute("PRAGMA journal_mode=WAL")
        log(rows=rows, seed=83, generate_s=load, rows_s=rows/load,
            index_s=clock()-start-load, tables=tables, indexes=db.stat().st_size-tables,
            db=db.stat().st_size, sqlite=sqlite3.sqlite_version,
            generator_peak_kib=resource.getrusage(resource.RUSAGE_SELF).ru_maxrss)
        assert conn.execute("SELECT count(*) FROM entries").fetchone()[0] == rows
    finally:
        conn.close()


def exercise(root, db, rows, repeats):
    ingest = root / "ingest"
    ingest.mkdir()
    (ingest / "stream").write_bytes(bytes(4 << 20))
    env = {"HOME": str(root), "TMPDIR": str(root), "FILESCAN_DATABASE": str(db)}
    started = clock()
    proc = subprocess.Popen([binary, "serve", "--listen", "127.0.0.1:0", "--roots", ingest],
                            stdout=subprocess.PIPE, env=env)
    done = threading.Event()
    peak = dict(server_kib=0, scratch=0, wal=0)

    def sample():
        while not done.is_set():
            if low_space(root):
                proc.terminate()
                return
            try:
                status = Path(f"/proc/{proc.pid}/status").read_text()
                for line in status.splitlines():
                    if line.startswith("VmHWM:"):
                        peak["server_kib"] = max(peak["server_kib"], int(line.split()[1]))
                disk = sum(f.stat().st_size for f in root.glob(".comparison-*"))
                for f in Path(f"/proc/{proc.pid}/fd").iterdir():
                    if os.readlink(f).endswith(" (deleted)"):
                        disk += f.stat().st_size
                peak["scratch"] = max(peak["scratch"], disk)
                peak["wal"] = max(peak["wal"], Path(str(db)+"-wal").stat().st_size)
            except FileNotFoundError:
                pass
            done.wait(.2)

    monitor = threading.Thread(target=sample)
    monitor.start()
    try:
        base = proc.stdout.readline().decode().split()[-1] + "/api/v1/"
        log(startup_ms=(clock()-started)*1000)

        def call(route, data=None):
            req = Request(base+route, None if data is None else json.dumps(data).encode(),
                          {"Content-Type": "application/json"})
            with urlopen(req, timeout=600) as response:
                return json.load(response)

        def measure(name, route, check):
            times = []
            for _ in range(repeats+1):
                begin = clock()
                result = call(route)
                times.append(round(1000*(clock()-begin), 3))
                assert check(result), (name, str(result)[:300])
            log(route=name, cold_ms=times[0], warm_p95_ms=sorted(times[1:])[math.ceil(.95*repeats)-1],
                runs=repeats)
            return result

        overview = measure("dashboard", "overview", lambda r: len(r["items"]) == 2)
        libs = {l["name"]: l for l in overview["items"]}
        unit = rows // 20
        assert all(l["duplicates"] == unit and l["files"] == unit*10 for l in libs.values())
        snap = "snapshots/" + libs["left"]["snapshot_id"]
        search = "search?q=083&limit=50"
        first = measure("search", search, lambda r: len(r["items"]) == 50 and r.get("next_cursor"))
        page = call(search+"&cursor="+first["next_cursor"])
        identities = {(i["library_id"], i["path"]) for i in first["items"] + page["items"]}
        assert len(page["items"]) == 50 and len(identities) == 100
        measure("folder", snap+"/entries?directory=d000000&limit=50", lambda r: len(r["items"]) == 50)
        measure("file", snap+"/entry?path=d000000/083", lambda r: r["file"]["size"] == 4096)
        other = call("libraries", {"root": str(ingest), "name": "ingest"})["id"]
        call("libraries/"+other+"/retention", {"retention": 1})
        begin = clock()
        job = call("comparisons", {side: [{"library_id": libs[name]["id"]}]
                                   for side, name in (("source", "left"), ("target", "right"))})
        route = "comparisons/" + job["id"]
        previous = None

        def progress():
            nonlocal previous
            status = call(route)
            if status["phase"] != previous:
                previous = status["phase"]
                log(phase=previous, elapsed=clock()-begin, processed=status["processed"], **peak)
            return status

        progress()
        for attempt in range(2):
            (ingest / "edit").write_bytes(bytes(1+attempt))
            scan = call("scans", {"library_id": other, "mode": "full", "bytes_per_second": 1048576})
            endpoint = "scans/"+scan["scan_id"]
            times = []
            with urlopen(base+endpoint+"/events", timeout=60) as stream:
                for line in stream:
                    if line.startswith(b"data: "):
                        times.append(clock())
                        if len(times) == 1:
                            t = clock()
                            assert len(call(search)["items"]) == 50
                            log(during_scan_search_ms=1000*(clock()-t), phase=progress()["phase"])
                        if json.loads(line[6:])["status"] == "complete":
                            break
            assert call(endpoint)["status"] == "complete"
            log(scan=attempt, intervals=[round(b-a, 3) for a,b in zip(times,times[1:])])
        retained = call("libraries/"+other+"/snapshots")["items"]
        assert len(retained) == 1 and retained[0]["scan_id"] == scan["scan_id"]
        while True:
            status = progress()
            if status["state"] == "complete":
                break
            time.sleep(.5)
        s = status["summary"]
        log(compare_s=clock()-begin, verified=s["verified"], missing=s["missing"], modified=s["modified"])
        assert (s["verified"]["count"], s["missing"]["count"], s["modified"]["count"]) == (8*unit, unit, unit)
        measure("filter", route+"/results?finding=missing&limit=50",
                lambda r: r["total"]["count"] == unit and len(r["items"]) == 50 and r["next"])
    finally:
        done.set()
        monitor.join()
        proc.terminate()
        proc.wait(timeout=60)
        log(**peak)
    assert proc.returncode == 0


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--rows", type=int, required=True, choices=[100000,1000000,10000000,50000000])
    parser.add_argument("--runs", type=int, default=30)
    parser.add_argument("--plans", action="store_true", help="include production SQLite query plans")
    opts = parser.parse_args()
    if opts.runs < 1:
        parser.error("--runs must be positive")
    with tempfile.TemporaryDirectory(dir="bin") as tmp:
        root = Path(tmp).resolve()
        os.environ["SQLITE_TMPDIR"] = str(root)
        db = root / "catalog.db"
        seed(root, db, opts.rows)
        if opts.plans:
            subprocess.run(["go", "test", "-tags", "scale", "-run", "^TestScalePlans$",
                            "-v", "-count=1", "./internal/catalog"], check=True,
                           env={**os.environ, "FILESCAN_SCALE_DB": str(db)})
        exercise(root, db, opts.rows, opts.runs)
