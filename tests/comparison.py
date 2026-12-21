"""A7. Exercise the packaged HTTP service using real synthetic inventories."""
import json
import os
import random
from functools import lru_cache
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
import subprocess
import sys
import tempfile
import time
from urllib.parse import urlencode
from urllib.error import HTTPError
from urllib.request import Request, urlopen

from install import serve


def exhaustive(left, right):
    """Enumerate assignments independently of the SQLite queries and hash functions."""
    def amount(payloads):
        return {"count": len(payloads), "bytes": sum(map(len, payloads))}

    def deficit(exact):
        @lru_cache(None)
        def search(i, used):
            if i == len(left):
                return (0, 0)
            _, path, data = left[i]
            n, size = search(i+1, used)
            best = (1+n, len(data)+size)
            for k, (_, other, candidate) in enumerate(right):
                if not used & (1 << k) and candidate == data and (not exact or path == other):
                    best = min(best, search(i+1, used | (1 << k)))
            return best
        count, size = search(0, 0)
        return {"count": count, "bytes": size}

    src = {data for _, _, data in left}
    dst = {data for _, _, data in right}
    return {"contents": amount(src), "verified": amount(src & dst), "missing": amount(src - dst),
            "copy_short": deficit(False), "exact_short": deficit(True)}


def exercise(home):
    env = {"HOME": str(home)}
    command = sys.argv[1:] or ["./bin/filescan"]

    def run(*args, code=0):
        proc = subprocess.run([*command, *args], env=env, capture_output=True, timeout=30)
        assert proc.returncode == code, (args, proc.stderr)
        return [json.loads(row) for row in proc.stdout.splitlines()]

    def scan(name, *args, code=0):
        header, *_ = run("scan", home / name, *args, code=code)
        return {"library_id": header["library"]["id"], "snapshot_id": header["scan_id"]}

    def call(suffix="", body=None, status=200, method=None):
        data = None if body is None else json.dumps(body).encode()
        req = Request(base + suffix, data, {"Content-Type": "application/json"}, method=method)
        try:
            response = urlopen(req, timeout=15)
        except HTTPError as e:
            response = e
        with response:
            data = response.read()
            assert response.status == status, (suffix, response.status, data[:500])
            return json.loads(data)

    def start(source, target, status=202, **options):
        return call(body=dict(source=source, target=target, **options), status=status)

    def wait(job, query=""):
        deadline = time.monotonic() + 30
        while time.monotonic() < deadline:
            status = call("/" + job["id"] + query)
            if status["state"] != "pending":
                assert status["state"] == "complete", status
                return status
            time.sleep(.01)
        raise AssertionError("comparison timed out")

    def results(job, query=""):
        return call("/" + job["id"] + "/results" + query)

    def latest(choice):
        return {"library_id": choice["library_id"]}

    for line in Path("tests/docker/tree").read_text().splitlines():
        content, path = line.split()
        file = home / path
        file.parent.mkdir(parents=True, exist_ok=True)
        file.write_bytes(content.encode() * 4096)
        os.utime(file, (1700000000, 1700000000))
    a, b, nas = [scan(root) for root in ("a", "b", "nas")]
    newer = scan("nas")
    with serve(command, env) as settings:
        base = settings.replace("/settings", "/comparisons")
        for src, dst in [([nas, latest(nas)], [a]), ([a], [latest(nas), nas])]:
            assert nas["library_id"] in start(src, dst, 400)["error"]
        assert newer["snapshot_id"] in start([a, newer], [latest(nas)], 400)["error"]
        start([], [a], 400)
        start([a], [dict(nas, library_id=b["library_id"])], 400)
        start([a], [dict(nas, snapshot_id="missing")], 400)
        start([a], [b], 400, mode="bad")
        job = start([nas], [latest(nas)])
        assert job["source"][0]["scan_id"] == nas["snapshot_id"]
        assert job["target"][0]["scan_id"] == newer["snapshot_id"]


        job = wait(start([a, b], [latest(nas)]))
        assert job["outcome"] == "incomplete"
        totals = job["summary"]
        assert totals["contents"] == {"count": 5, "bytes": 20480}
        assert totals["verified"] == {"count": 3, "bytes": 12288}
        assert totals["count_percent"] == totals["byte_percent"] == 60
        assert totals["missing"] == {"count": 2, "bytes": 8192}
        missing = results(job)
        assert sorted(r["path"] for r in missing["items"]) == ["docs/edit.txt", "docs/gone.txt"]
        query = "?finding=missing&folder=docs&direct=true&extension=.txt&limit=1"
        first_page = results(job, query)
        last_page = results(job, query + "&cursor=" + first_page["next"])
        assert first_page["total"] == last_page["total"] == totals["missing_files"]
        assert first_page["items"] + last_page["items"] == missing["items"]
        assert "next" not in last_page
        files = {r["path"]: set(r["findings"]) for r in results(job, "?finding=all")["items"]}
        assert "exact" in files["docs/toto.txt"]
        assert "relocated" in files["photos/original.jpg"]
        assert {"modified", "relocated"} <= files["docs/save.txt"]
        assert {"modified", "missing"} <= files["docs/edit.txt"]
        assert "duplicate" in files["copy/toto.txt"]
        assert results(job, "?finding=modified")["total"]["count"] == 2

        assert results(job, "?finding=all&direct=true")["total"]["count"] == 0
        assert results(job, "?finding=all&folder=docs&direct=true")["total"]["count"] == 4
        for group, first in [("extension", "photos/original.jpg"), ("directory", "copy/toto.txt")]:
            page = results(job, "?finding=all&sort=" + group + "&limit=1")
            assert page["items"][0]["path"] == first and page["next"]

        def tree(name, files, *options):
            for key, data in files.items():
                dest = home / name / key
                dest.parent.mkdir(parents=True, exist_ok=True)
                dest.write_bytes(data)
            return scan(name, *options)

        left = tree("roots", {"Photos/2025/a": b"x", "Photos-old/b": b"z", "Videos/a": b"v"})
        right = tree("backup", {"Backup/2025/a": b"x", "Other/a": b"v"})
        for folders in [None, [], [".."], ["absent"], ["/Photos"], ["Photos/../Videos"]]:
            start([dict(left, folders=folders)], [right], 400)
        start([dict(left, folders=["Photos"])], [dict(latest(left), folders=["Videos"])], 400)
        scoped = wait(start([dict(left, folders=["Photos/2025", "Photos", "Videos"])],
                            [dict(right, folders=["Backup"])], mode="exact"))
        assert scoped["source"][0]["folders"] == ["Photos", "Videos"]
        assert scoped["source"][0]["selected_totals"]["files"] == 2
        assert [x["path"] for x in results(scoped, "?finding=exact")["items"]] == ["Photos/2025/a"]
        assert [x["path"] for x in results(scoped)["items"]] == ["Videos/a"]
        assert wait(scoped, "?reverse=true")["source"][0]["folders"] == ["Backup"]
        assert scoped["summary"]["exact_short"]["count"] == 1
        assert not results(scoped, "?finding=extra")["items"]
        hidden = urlencode({"hide": json.dumps({
            left["library_id"]: [{"pattern": "Videos/*"}],
            right["library_id"]: [{"folder": "Backup"}],
        })})
        for mode in ("content", "copy", "exact"):
            query = f"?{hidden}&mode={mode}"
            assert results(scoped, query)["total"]["count"] == 0
            folders = results(scoped, query + "&view=folders&finding=all")
            assert [x["path"] for x in folders["items"]] == ["Photos"]
            assert not results(scoped, query + "&reverse=true&finding=all")["items"]
            row, = results(scoped, query + "&finding=exact")["items"]
            evidence = call(f'/{scoped["id"]}/candidates?entry={row["id"]}&{hidden}')
            assert not evidence["items"] and evidence["hidden"] == 1
        assert wait(scoped)["summary"] == scoped["summary"]
        missing_id = results(scoped)["items"][0]["id"]
        assert not call(f'/{scoped["id"]}/candidates?entry={missing_id}')["items"]
        call("/" + scoped["id"], method="DELETE")
        collision = tree("suffix", {"X/a": b"x", "Y/a": b"x"})
        same = wait(start([dict(collision, folders=["X", "Y"])],
                          [dict(right, folders=["Backup/2025"])], mode="exact"))
        assert same["summary"]["exact_short"]["count"] == 1
        assert same["summary"]["copy_short"]["count"] == 1
        assert {x["path"] for x in results(same, "?finding=all")["items"]} == {"X/a", "Y/a"}
        call("/" + same["id"], method="DELETE")
        src = tree("photos", {"pics/old.jpg": b"A"*4096, "docs/x": b"B"*8192})
        net = tree("net", {"other.jpg": b"A"*4096}, "--type", "network")
        unknown = wait(start([src], [net]))
        assert unknown["outcome"] == "incomplete"
        assert unknown["summary"]["missing"] == {"count": 1, "bytes": 8192}
        assert unknown["summary"]["missing_path_unknown"] == {"count": 1, "bytes": 4096}
        assert results(unknown)["total"] == {"count": 2, "bytes": 12288}
        assert results(unknown, "?finding=missing")["total"]["bytes"] == 8192
        weak = tree("weak", {"a/old.jpg": b"A"*4096, "b/old.jpg": b"B"*4096}, "--mode", "quick")
        ambiguous = wait(start([src], [weak]))
        probable, = results(ambiguous, "?finding=probable")["items"]
        assert {"ambiguous", "unverified", "missing_path_unknown"} <= set(probable["findings"])
        candidates = call(f'/{ambiguous["id"]}/candidates?entry={probable["id"]}')
        assert {c["path"] for c in candidates["items"]} == {"a/old.jpg", "b/old.jpg"}
        assert all(c["evidence"] == "filename_size" for c in candidates["items"])
        assert "probable" not in results(ambiguous, "?probable=false&finding=all")["items"][-1]["findings"]
        mixed = wait(start([a, weak], [newer]))
        assert mixed["outcome"] == "inconclusive"
        assert mixed["summary"]["verified"]["count"] == 3
        assert mixed["summary"]["unhashed"] == {"count": 2, "bytes": 8192}
        quick = scan("nas", "--mode", "quick")
        q = wait(start([a], [quick]))
        assert q["summary"]["verified"]["count"] == 0
        assert q["outcome"] == "inconclusive"
        assert results(q, "?finding=probable")["total"]["count"] == 2
        inc = scan("nas")
        full = wait(start([a], [inc]))
        assert full["outcome"] == "verified"
        result = results(full, "?finding=exact")["items"][0]
        match = call(f'/{full["id"]}/candidates?entry={result["id"]}')["items"][0]
        assert match["file"]["reused"] and match["file"]["verified_at"]
        bad = home / "errors"
        bad.mkdir()
        (bad / "good").touch()
        (bad / "locked").touch(mode=0)
        unreadable = scan("errors", code=4)
        uncertain = wait(start([a], [unreadable]))
        assert uncertain["outcome"] == "inconclusive"
        assert uncertain["summary"]["missing"]["count"] == 0
        assert results(uncertain, "?finding=error")["items"][0]["path"] == "locked"

        # Only errors in the selected tree can prevent confirmed absence.
        for folder in ("inside", "outside"):
            (bad / folder).mkdir()
            (bad / folder / "valid").write_bytes(b"other")
        (bad / "outside" / "denied").touch(mode=0)
        partial = scan("errors", code=4)
        for folder, errors in [("inside", 0), ("outside", 1)]:
            check = wait(start([dict(a, folders=["photos"])], [dict(partial, folders=[folder])]))
            assert check["target"][0]["selected_totals"]["errors"] == errors
            assert check["summary"]["missing"]["count"] == 1-errors
            assert check["summary"]["unverified"]["count"] == errors
            call("/" + check["id"], method="DELETE")

        # Reverse jobs and change modes against the same fixed observations.
        reverse = wait(job, "?reverse=true")
        assert reverse["source"][0]["scan_id"] == newer["snapshot_id"]
        assert {i["path"] for i in results(job, "?reverse=true")["items"]} == {"docs/edit.txt", "docs/save.txt"}
        assert results(job, "?finding=extra")["total"]["count"] == 2
        copies = wait(job, "?mode=copy")
        assert copies["summary"]["copies"]["count"] == 6
        assert copies["summary"]["copy_short"]["count"] == 3
        assert {r["path"] for r in results(job, "?mode=copy")["items"]} == {
            "docs/edit.txt", "docs/gone.txt", "copy/toto.txt"}
        assert wait(full, "?mode=exact")["outcome"] == "incomplete"
        exact_src = tree("exact", {"one": b"x", "two": b"y"})
        extra = tree("extra", {"three": b"z", "one": b"x", "two": b"y"})
        exact = wait(start([exact_src], [extra], mode="exact"))
        assert exact["outcome"] == "verified"
        surplus, = results(exact, "?finding=extra")["items"]
        assert surplus["path"] == "three" and surplus["findings"] == ["extra"]
        assert exact["extra"] == {"count": 1, "bytes": 1}
        assert results(exact, "?finding=extra&view=folders")["items"][0]["missing"]["count"] == 0
        assert results(exact, "?reverse=true")["items"][0]["path"] == "three"
        # Two copies vs one, and bytes weighted independently of file count.
        photo = b"x" * (1 << 20)
        big = tree("big", {"a": photo, "b": photo, "video": b"v" * (9 << 20)})
        small = tree("small", {"b": photo})
        weighted = wait(start([big], [small], mode="copy"))
        assert weighted["summary"]["count_percent"] == 50
        assert weighted["summary"]["byte_percent"] == 10
        assert {item["path"] for item in results(weighted)["items"]} == {"a", "video"}
        os.link(home/"small/b", home/"small/a")
        aliases = scan("small")
        hard = wait(start([big], [aliases], mode="copy"))
        assert hard["summary"]["copy_short"]["count"] == 2
        assert wait(hard, "?reverse=true")["summary"]["copies"]["count"] == 1
        # A second target fills the gap. A shared path on two independent
        # sources cannot consume the same target instance twice.
        other = tree("second", {"b": photo})
        pair = wait(start([small, other], [aliases], mode="exact"))
        assert pair["summary"]["exact_short"]["count"] == 1
        assert pair["outcome"] == "incomplete"
        split = wait(start([small, other], [aliases, big], mode="exact"))
        assert split["outcome"] == "verified"
        empty = tree("zero", {"empty": b""})
        zero = wait(start([empty], [unreadable]))
        assert zero["summary"]["count_percent"] == 100
        assert zero["summary"]["byte_percent"] is None
        (home / "none").mkdir()
        no_files = scan("none")
        none = wait(start([no_files], [a]))
        assert none["outcome"] == "empty" and none["summary"]["count_percent"] is None

        folders = results(unknown, "?view=folders")
        assert folders["total"] == results(unknown)["total"]
        dirs = {r["path"]: r for r in folders["items"]}
        assert dirs["docs"]["missing"] == {"count": 1, "bytes": 8192}
        assert dirs["pics"]["missing_path_unknown"] == {"count": 1, "bytes": 4096}
        assert dirs["pics"]["missing"]["bytes"] == 0
        assert results(unknown, "?folder=pics")["items"][0]["path"] == "pics/old.jpg"
        assert results(unknown, "?folder=pic")["items"] == []
        assert results(unknown, "?extension=.jpg&view=folders")["total"]["count"] == 1
        assert results(job, "?finding=all&view=folders&library_id="+a["library_id"])["total"]["count"] == 3
        first = results(job, "?finding=all&limit=2")
        assert len(first["items"]) == 2 and first["next"]
        call("/"+job["id"]+"/results?cursor="+first["next"], status=400)
        call("/"+job["id"]+"/results?limit=0", status=400)
        call("/"+job["id"]+"/results?finding=bad", status=400)
        call("/"+job["id"]+"/results?reverse=invalid", status=400)
        first = results(job, "?finding=all&view=folders&limit=1")
        assert len(first["items"]) == 1 and first["next"]
        evidence = f'/{ambiguous["id"]}/candidates?entry={probable["id"]}&limit=1'
        c = call(evidence)
        assert call(evidence+"&cursor="+c["next"])["items"][0]["path"] != c["items"][0]["path"]

        # Free completed results without changing the snapshots.
        def release(job):
            call("/" + job["id"], status=200, method="DELETE")
            call("/" + job["id"], status=404)

        release(unknown)
        # One source alias can use either path. The other only matches b.
        # A first-fit strategy can use up b too early.
        linked = home / "links"
        linked.mkdir()
        (linked / "b").write_bytes(photo)
        os.link(linked / "b", linked / "a")
        constrained = tree("constrained", {"a": photo})
        alt = tree("alternative", {"a": photo})
        cross = wait(start([scan("links"), constrained], [alt, other], mode="exact"))
        assert cross["outcome"] == "verified" and cross["summary"]["copies"]["count"] == 2
        release(cross)
        # Two distinct filenames with the same lossy UTF-8 rendering.
        raw1, raw2 = os.fsdecode(b"dir-\xfe"), os.fsdecode(b"dir-\xff")
        raw = tree("raw", {raw1+"/x": b"1", raw2+"/x": b"2"})
        raw_job = wait(start([raw], [no_files]))
        dirs = results(raw_job, "?view=folders")["items"]
        assert len({d["path_bytes"] for d in dirs}) == 2
        release(raw_job)
        scoped_raw = wait(start([dict(raw, folders=[{"path_bytes": dirs[0]["path_bytes"]}])], [no_files]))
        assert results(scoped_raw)["total"]["count"] == 1
        assert scoped_raw["source"][0]["folders"][0]["path_bytes"] == dirs[0]["path_bytes"]
        release(scoped_raw)
        release(ambiguous)
        release(uncertain)
        rng = random.Random(83)
        for trial in range(20):
            choices, groups = [], []
            for library in range(4):
                files = {}
                for index in rng.sample(range(8), rng.randint(1, 4)):
                    n = rng.randrange(5)
                    files[f"dir{index%2}/{index}"] = bytes([n]) * (1+n%3)
                choice = tree(f"trial{trial}-{library}", files)
                choices.append(choice)
                groups.append([(choice["library_id"], key, value) for key, value in files.items()])
            sample = wait(start(choices[:2], choices[2:]))
            for reverse in [False, True]:
                left, right = groups[0]+groups[1], groups[2]+groups[3]
                if reverse:
                    left, right = right, left
                direction = "?reverse=" + str(reverse).lower()
                info = wait(sample, direction)["summary"]
                expected = exhaustive(left, right)
                for key, amount in expected.items():
                    assert info[key] == amount, (trial, reverse, key, info[key], amount)
                listed = results(sample, direction+"&finding=all")["items"]
                assert len(listed) == len(left)
                for item in listed:
                    key = item["path"]
                    data = next(v for lib, k, v in left if lib == item["library_id"] and k == key)
                    same = any(v == data for _, _, v in right)
                    exact_match = any(v == data and k == key for _, k, v in right)
                    modified = any(v != data and k == key for _, k, v in right)
                    for tag, applies in [("exact", exact_match), ("missing", not same),
                                         ("relocated", same and not exact_match), ("modified", modified)]:
                        assert (tag in item["findings"]) == applies, (trial, tag, item)
            release(sample)

        # Read a real remote library while a fresh inventory replaces its
        # only retained snapshot. The old comparison must remain navigable.
        laptop = {"HOME": str(home / "client")}
        token = (home / ".local/share/filescan/filescan.db.token").read_bytes().strip()

        def laptop_run(*args, connect=False):
            extra = {"FILESCAN_INGEST_TOKEN": token.decode()} if connect else {}
            proc = subprocess.run([*command, *args], env={**laptop, **extra}, capture_output=True, timeout=30)
            assert token not in proc.stdout + proc.stderr
            assert proc.returncode == 0, proc.stderr
            return [json.loads(row) for row in proc.stdout.splitlines()]

        laptop_run("connect", settings.split("/api/")[0], connect=True)
        source = home / "remote"
        for i in range(240):
            dest = source / f"group-{i%12:02}/nested/{i:04}.txt"
            dest.parent.mkdir(parents=True, exist_ok=True)
            dest.write_bytes(bytes([i])*(i+1))
        old, *_ = laptop_run("scan", source)
        lib = old["library"]["id"]
        run("retain", lib, "1")
        (source / "new").write_bytes(b"added")
        pending, = laptop_run("scan", source, "--offline", "--quiet")
        frozen = wait(start([{"library_id": lib}], [latest(no_files)]))
        assert frozen["processed"] == 240
        q = "?sort=size&limit=17"
        expected = {"count": 240, "bytes": 28920}
        first = results(frozen, q)
        collected = first["items"][:]
        with ThreadPoolExecutor(max_workers=1) as pool:
            upload = pool.submit(laptop_run, "upload", pending["inventory"])
            current = first
            while "next" in current:
                current = results(frozen, q+"&cursor="+current["next"])
                assert current["total"] == expected
                collected.extend(current["items"])
            assert upload.result()[0]["type"] == "accepted"
        assert [f["file"]["size"] for f in collected] == list(range(240, 0, -1))
        assert [h["scan_id"] for h in run("history", lib)] == [pending["scan_id"]]
        assert results(frozen, q) == first
        assert wait(frozen, "?reverse=true")["target"][0]["scan_id"] == old["scan_id"]
        rollups = []
        query = "?view=folders&limit=5"
        current = results(frozen, query)
        while True:
            rollups.extend(current["items"])
            if "next" not in current:
                break
            current = results(frozen, query+"&cursor="+current["next"])
        assert len({d["path"] for d in rollups}) == 12
        assert sum(d["missing"]["bytes"] for d in rollups) == expected["bytes"]
        nested, = results(frozen, "?view=folders&folder=group-00")["items"]
        assert nested["path"] == "group-00/nested" and nested["total"]["count"] == 20
        assert results(frozen, "?view=folders&folder=group-00/nested")["items"][0]["direct"]
        release(frozen)
    assert not list((home / ".local/share/filescan").glob(".comparison-*"))
    print("A7 fixture, modes, 40 randomized directions and pagination during ingestion passed")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as home:
        exercise(Path(home))
