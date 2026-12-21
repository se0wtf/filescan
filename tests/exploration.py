"""Exercise the packaged exploration API with disposable Linux files."""
import base64
import os
import sqlite3
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import time
from urllib.error import HTTPError
from urllib.parse import urlencode
from urllib.request import Request, urlopen

from install import serve


def exercise(home):
    command = sys.argv[1:] or ["./bin/filescan"]
    env = {"HOME": str(home), "FILESCAN_DATABASE": str(home / "catalog.db")}

    def scan(root, *args):
        data = subprocess.check_output([*command, "scan", root, *args], env=env, timeout=60)
        return json.loads(data.splitlines()[0])

    def call(route, body=None, status=200, **query):
        data = None if body is None else json.dumps(body).encode()
        req = Request(base + route + ("?" + urlencode(query) if query else ""), data, {"Content-Type": "application/json"})
        try:
            response = urlopen(req, timeout=15)
        except HTTPError as e:
            response = e
        with response:
            data = response.read()
            assert response.status == status, (route, response.status, data[:500])
            return json.loads(data)

    drive = home / "drive"
    folder = drive / "old" / "letters"
    folder.mkdir(parents=True)
    lost = folder / "toto.txt"
    lost.write_text("hello")
    (drive / "copy").write_text("hello")
    (drive / "old" / "another").write_text("!")
    before = scan(drive, "--type", "external")
    lost.unlink()
    (drive / "old" / "another").rename(drive / "renamed")
    after = scan(drive)
    drive.rename(home / "unplugged")
    lib = before["library"]["id"]
    with serve(command, env) as settings:
        base = settings.removesuffix("settings")
        assert call("search", q="toto")["items"] == []
        hit, = call("search", q="TOT", presence="history")["items"]
        assert hit["path"] == "old/letters/toto.txt" and hit["library_id"] == lib
        assert hit["snapshot_id"] == before["scan_id"] and not hit["current"]
        assert hit["captured_at"] == before["captured_at"]
        assert hit["last_seen"] == hit["first_seen"] >= hit["captured_at"]
        copy, = call("search", hash=hit["file"]["blake3"])["items"]
        assert copy["path"] == "copy" and copy["snapshot_id"] == after["scan_id"]
        snapshot = "snapshots/" + before["scan_id"]
        group, = call(snapshot + "/duplicates")["items"]
        assert group == {"example":"copy", "hash": hit["file"]["blake3"], "size": 5, "paths": 2}
        query = dict(hash=group["hash"], size=5, limit=1)
        first = call(snapshot + "/duplicates", **query)
        second = call(snapshot + "/duplicates", cursor=first["next_cursor"], **query)
        assert [x["path"] for x in first["items"] + second["items"]] == ["copy", hit["path"]]
        assert not call("snapshots/" + after["scan_id"] + "/duplicates")["items"]
        call("snapshots/missing/duplicates", status=404)
        call(snapshot + "/duplicates", hash="bad", status=400)
        old, direct = call(snapshot + "/entries", sort="size", order="desc")["items"]
        assert (old["path"], old["files"], old["size"]) == ("old", 2, 6)
        assert direct["type"] == "entry" and direct["size"] == 5
        nested = call(snapshot + "/entries", directory="old/letters")
        assert [x["path"] for x in nested["breadcrumbs"]] == ["", "old", "old/letters"]
        assert [x["path"] for x in nested["items"]] == [hit["path"]]
        call(snapshot + "/entries", directory="../drive", status=400)
        call(snapshot + "/entries", directory="ol", status=404)
        call("snapshots/" + after["scan_id"] + "/entries", directory="old/letters", status=404)
        detail = call(snapshot + "/entry", path=hit["path"])
        assert detail["file"]["md5"] == hit["file"]["md5"]
        assert call(detail["copies"])["items"] == [copy]
        history = call(detail["history"])["items"]
        assert [x["change"] for x in history] == ["removed", "added"]
        assert history[0]["snapshot_id"] == after["scan_id"]
        moves = "libraries/" + lib + "/history"
        assert call(moves, path="old/another")["items"][0]["to"]["path"] == "renamed"
        assert call(moves, path="renamed")["items"][0]["from"]["path"] == "old/another"
        assert call("search", directory="old", snapshot_id=before["scan_id"], extension=".txt",
                    path="letters/", min_size=5, max_size=5, q="t?t*.TxT", **{"from": "2001-01-01"},
                    until="2099-01-01", library_id=lib)["items"] == [hit]
        assert not call("search", q="*letters*toto*", presence="history")["items"]
        assert not call("search", q="to?", presence="history")["items"]
        assert not call("search", directory="ol")["items"]
        assert call("search", q="to", presence="history")["items"] == [hit]
        assert call("search", hash=hit["file"]["md5"])["items"] == [copy]
        assert not call("search", min_size=6)["items"]
        assert not call("search", until="2001-01-01")["items"]
        for query in [dict(limit=201), dict(cursor="bad"), dict(q="*/x"), dict(hash="z"*32),
                      dict(presence="all"), dict(min_size=5, max_size=1), dict(unknown=1)]:
            call("search", status=400, **query)
        summary, = call("overview")["items"]
        assert summary["id"] == lib and summary["last_scan"] == after["captured_at"]
        assert summary["files"] == 2 and summary["bytes"] == summary["unique_verified_bytes"] == 6
        assert summary["duplicates"] == summary["unhashed"] == 0
        assert [x["scan_id"] for x in call("libraries/" + lib + "/snapshots")["items"]] == [
            after["scan_id"], before["scan_id"]]
        call(snapshot + "/pin", {"pinned": True})
        call("libraries/" + lib + "/retention", {"retention": 1})
        assert call("search", q="toto", presence="history")["items"] == [hit]
        call(snapshot + "/pin", {"pinned": False})
        assert not call("search", q="toto", presence="history")["items"]
        call(snapshot + "/duplicates", status=404)
        call("libraries/" + lib + "/disable", {"disabled": True})
        assert call("libraries")["items"][0]["status"] == "disabled"
        call("libraries/" + lib + "/remove", {}, status=409)
        call("libraries/" + lib + "/remove", {"confirmed": True})
        assert not call("libraries")["items"]
        assert (home / "unplugged" / "copy").read_text() == "hello"

    links = home / "links"
    links.mkdir()
    (links / "first").write_text("a")
    os.link(links / "first", links / "alias")
    (links / "independent").write_text("a")
    for name in ("b", "c"):
        (links / name).write_text("b")
    verified = scan(links)
    quick = scan(links, "--mode", "quick")
    with serve(command, env) as settings:
        base = settings.removesuffix("settings")
        route = "snapshots/" + verified["scan_id"] + "/duplicates"
        groups = call(route, limit=1)
        group, = groups["items"]
        assert group["paths"] == 3
        lib = verified["library"]["id"]
        hide = json.dumps({lib: [{"pattern": "alias"}, {"pattern": "b"}]})
        visible = call(route, hide=hide, limit=1)
        assert [g["paths"] for g in visible["items"]] == [2] and "next_cursor" not in visible
        members = dict(hash=group["hash"], size=1, hide=hide, limit=1)
        one = call(route, **members)
        two = call(route, cursor=one["next_cursor"], **members)
        assert [p["path"] for p in one["items"] + two["items"]] == ["first", "independent"]
        call(route, hide=hide, limit=1, cursor=groups["next_cursor"], status=400)
        call(route, hide=json.dumps({lib: [{"pattern": "../*"}]}), status=400)
        pair, = call(route, limit=1, cursor=groups["next_cursor"])["items"]
        assert pair["paths"] == 2
        paths = call(route, hash=group["hash"], size=1)["items"]
        assert [p["path"] for p in paths if p.get("shared_inode")] == ["alias", "first"]
        assert call("snapshots/" + quick["scan_id"] + "/duplicates")["items"] == []
        call("libraries/" + verified["library"]["id"] + "/remove", {"confirmed": True})

    nas = home / "nas"
    nas.mkdir()
    env["FILESCAN_ROOTS"] = str(nas)
    with serve(command, env) as settings:
        base = settings.removesuffix("settings")
        call("libraries", {"root": str(home)}, status=403)
        library = call("libraries", {"root": str(nas), "name": "NAS"}, status=201)
        lib = library["id"]
        summary, = call("overview")["items"]
        assert summary["status"] == "never_scanned" and summary["last_scan"] is None
        def wait(job, state):
            deadline = time.monotonic() + 30
            while time.monotonic() < deadline:
                event = call("scans/" + job)
                if event["status"] == state:
                    return event
                time.sleep(0.05)
            raise AssertionError((state, event))

        slow = {"library_id": lib, "bytes_per_second": 8192}
        (nas / "big").write_bytes(b"x" * 524288)
        job = call("scans", slow, status=202)["scan_id"]
        call("scans", slow, status=409)
        assert call("overview")["items"][0]["status"] == "running"
        with urlopen(base + "scans/" + job + "/events", timeout=5) as resp:
            assert resp.headers.get_content_type() == "text/event-stream"
            events = []
            for line in resp:
                if line.startswith(b"data: "):
                    events.append(json.loads(line[6:]))
                if len(events) == 2:
                    break
            assert len(events) == 2 and events[-1]["status"] == "running"
        call("scans/" + job + "/pause", {})
        wait(job, "paused")
        assert call("search")["items"] == []
    with serve(command, env) as settings:
        base = settings.removesuffix("settings")
        assert call("overview")["items"][0]["scan_id"] == job
        call("scans/" + job + "/resume", {}, status=202)
        call("scans/" + job + "/cancel", {})
        wait(job, "cancelled")
        assert call("overview")["items"][0]["last_scan"] is None
        job = call("scans", slow, status=202)["scan_id"]
        call("scans/" + job + "/pause", {})
        wait(job, "paused")
        (nas / "big").write_text("data")
        (nas / "same").write_text("data")
        call("scans/" + job + "/resume", {"bytes_per_second": 0}, status=202)
        assert wait(job, "complete")["files"] == 2
        summary, = call("overview")["items"]
        assert summary["duplicates"] == 1 and summary["unique_verified_bytes"] == 4
        assert summary["bytes"] == 8
        # Retry an actual permission failure with a fresh inventory, preserving
        # the previous partial snapshot and its evidence.
        if os.geteuid() != 0:
            locked = nas / "locked"
            locked.write_text("secret-free fixture")
            locked.chmod(0)
            partial = call("scans", {"library_id": lib}, status=202)["scan_id"]
            assert wait(partial, "partial")["errors"] == 1
            issues = "scans/" + partial + "/errors"
            problem, = call(issues)["items"]
            assert problem["path"] == "locked" and problem["retryable"]
            locked.chmod(0o600)
            new = call("scans/" + partial + "/retry", {}, status=202)["scan_id"]
            assert new != partial
            assert wait(new, "complete")["files"] == 3
            assert call(issues)["items"] == [problem] and not call("scans/" + new + "/errors")["items"]
            call("scans/" + partial + "/retry", {}, status=409)
            locked.unlink()
        quick = call("scans", {"library_id": lib, "mode": "quick"}, status=202)["scan_id"]
        wait(quick, "complete")
        summary, = call("overview")["items"]
        assert summary["unhashed"] == 2 and summary["unique_verified_bytes"] == 0
        assert all("copies" not in o for o in call("search")["items"])
        (nas / "same").unlink()
        (nas / "big").unlink()
        empty = call("scans", {"library_id": lib}, status=202)["scan_id"]
        wait(empty, "confirmation_required")
        assert len(call("search")["items"]) == 2
        call("scans/" + empty + "/resume", {"confirm_empty": True}, status=202)
        assert wait(empty, "complete")["warning"]
        assert not call("search")["items"]
        nas.rename(home / "absent")
        call("scans", {"library_id": lib}, status=409)
    # Build a pre-M6 catalog from the same real files. Upgrade in place
    # after detaching the root, without consulting the source.
    bulk = home / "bulk"
    bulk.mkdir()
    expected = {f"book[{i:04d}].PDF" for i in range(1031)}
    for name in expected:
        (bulk / name).touch()
    for bad in (b"\xff", b"\xfe"):
        name = bulk / os.fsdecode(bad)
        name.mkdir()
        (name / "résumé").touch()
    env.pop("FILESCAN_ROOTS")
    many = scan(bulk, "--mode", "quick")
    bulk.rename(home / "unmounted")
    db = sqlite3.connect(env["FILESCAN_DATABASE"])
    old = Path("internal/catalog/migrations/002.sql").read_text()
    db.executescript(f"""
        DROP TABLE s3_roots;
        DROP TABLE alternate_roots;
        DROP TABLE library_scope;
        CREATE TEMP TABLE old_libraries AS SELECT * FROM libraries;
        DROP TABLE libraries;
        {old}
        INSERT INTO libraries SELECT * FROM old_libraries;
        DROP TABLE old_libraries;
        DROP TABLE server_jobs;
        DROP TABLE coverage_stats;
        DROP TABLE trigrams;
        DROP TABLE entries;
        DROP INDEX version_batch;
        DROP INDEX move_origin;
        DROP INDEX blake3_lookup;
        DROP INDEX md5_lookup;
        PRAGMA user_version=4;
    """)
    db.close()
    with serve(command, env) as settings:
        base = settings.removesuffix("settings")
        params = dict(q="book[????].pdf", limit=200, library_id=many["library"]["id"])
        names = []
        while True:
            result = call("search", **params)
            assert len(result["items"]) <= 200
            names.extend(x["path"] for x in result["items"])
            if "next_cursor" not in result:
                break
            params["cursor"] = result["next_cursor"]
        assert len(names) == len(expected) and set(names) == expected
        call("search", cursor=params["cursor"], q="book", status=400)
        raw = call("search", q="RÉSUM")["items"]
        assert len(raw) == 2 and raw[0]["path_bytes"] != raw[1]["path_bytes"]
        prefix = "snapshots/" + many["scan_id"]
        for item in raw:
            assert call(prefix + "/entry", path_bytes=item["path_bytes"]) == item
            folder_bytes = base64.b64encode(base64.b64decode(item["path_bytes"])[:1]).decode()
            child, = call(prefix + "/entries", directory_bytes=folder_bytes)["items"]
            assert child["path_bytes"] == item["path_bytes"]
            assert call("search", directory_bytes=folder_bytes)["items"] == [item]
        assert sum(o["unhashed"] for o in call("overview")["items"]) == 1033


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp:
        exercise(Path(tmp))
    print("M6 exploration passed")
