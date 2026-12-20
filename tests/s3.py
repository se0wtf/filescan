"""A6. Packaged server against an audited, fault-injecting S3 endpoint."""
import base64
import hashlib
import json
import secrets
import subprocess
import sys
import tempfile
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.error import HTTPError
from urllib.parse import parse_qs, quote, unquote, urlencode, urlsplit
from urllib.request import Request, urlopen
from xml.sax.saxutils import escape

from install import serve


def exercise(home, command):
    access, secret = secrets.token_hex(12), secrets.token_hex(24)
    calls, corrupt, violations = [], [], []
    page_size = 1
    barrier = None
    tags, headers, failures = {}, {}, {}
    objects = {"photos/a +%é.jpg": b"one", "photos/sub/b.jpg": b"two",
               "photos-old/c.jpg": b"sibling"}

    class Endpoint(BaseHTTPRequestHandler):
        def log_message(self, *args):
            pass

        def respond(self, code, body=b"", **headers):
            self.send_response(code)
            for k, v in headers.items():
                self.send_header(k, v)
            self.end_headers()
            if body:
                self.wfile.write(body)

        def handle_one_request(self):
            self.command = None
            try:
                super().handle_one_request()
            finally:
                if self.command and self.command not in ("GET", "HEAD"):
                    violations.append("mutation")

        def do_GET(self):
            u = urlsplit(self.path)
            q = parse_qs(u.query)
            if (u.path.rstrip("/") != "/backups" or q.get("list-type") != ["2"]
                    or "Range" in self.headers or not self.signed()):
                violations.append("forbidden")
                return self.respond(403)
            prefix = q.get("prefix", [""])[0]
            token = q.get("continuation-token", [""])[0]
            calls.append(("list", prefix, token))
            if failures.get(token):
                return self.respond(failures[token].pop(0), b"<Error><Code>ServiceUnavailable</Code></Error>",
                                    Location="/backups/photos/full")
            keys = sorted(k for k in objects if k.startswith(prefix))
            i = int(token.split("+")[0]) if token else 0
            more = i + page_size < len(keys)
            xml = f"""<ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/">
                <Name>backups</Name><Prefix>{quote(prefix)}</Prefix><EncodingType>url</EncodingType>
                <IsTruncated>{str(more).lower()}</IsTruncated>"""
            if corrupt:
                corrupt.pop()
                xml += "<KeyCount>2</KeyCount>"
            if more:
                xml += f"<NextContinuationToken>{i+page_size}+/=</NextContinuationToken>"
            for k in keys[i:i+page_size]:
                xml += f"""<Contents><Key>{escape(quote(k))}</Key><Size>{len(objects[k])}</Size>
                  <LastModified>2025-01-02T03:04:05Z</LastModified>
                  <ETag>{tags.get(k,chr(34)+"opaque"+chr(34))}</ETag><StorageClass>STANDARD</StorageClass></Contents>"""
            self.respond(200, (xml + "</ListBucketResult>").encode())

        def signed(self):
            return "Credential=" + access + "/" in self.headers.get("Authorization", "")

        def do_HEAD(self):
            k = unquote(urlsplit(self.path).path).removeprefix("/backups/")
            if k not in objects or not self.signed() or "Range" in self.headers:
                violations.append("forbidden")
                return self.respond(403)
            calls.append(("head", k))
            if barrier is not None and k in ("photos-old/c.jpg", "photos-old/c.jpg/child"):
                barrier.wait(timeout=10)
            if failures.get(k):
                return self.respond(failures[k].pop(0))
            tag = tags.get(k, '"opaque"')
            if self.headers.get("If-Match") != tag:
                violations.append("forbidden")
            self.respond(200, **{"ETag": tag, "Content-Length": str(len(objects[k])), **headers.get(k, {})})

    endpoint = ThreadingHTTPServer(("127.0.0.1", 0), Endpoint)
    threading.Thread(target=endpoint.serve_forever, daemon=True).start()
    env = {"HOME": str(home), "FIXTURE_ID": access, "FIXTURE_SECRET": secret,
           "FILESCAN_DATABASE": str(home / "catalog.db")}
    conf = home / ".config/filescan/config.toml"
    conf.parent.mkdir(parents=True)
    conf.write_text(f'''[s3.photos]
endpoint = "http://127.0.0.1:{endpoint.server_port}"
region = "us-east-1"
access_key_env = "FIXTURE_ID"
secret_key_env = "FIXTURE_SECRET"

[s3.documented]
endpoint = "http://127.0.0.1:{endpoint.server_port}/"
region = "us-east-1"
access_key_env = "FIXTURE_ID"
secret_key_env = "FIXTURE_SECRET"
singlepart_etag_md5 = true
''')

    def check(raw):
        assert access.encode() not in raw and secret.encode() not in raw

    def call(route, body=None, status=200, **query):
        data = None if body is None else json.dumps(body).encode()
        req = Request(base + route + "?" + urlencode(query), data, {"Content-Type": "application/json"})
        try:
            response = urlopen(req, timeout=15)
        except HTTPError as e:
            response = e
        with response:
            raw = response.read()
            check(raw)
            assert response.status == status, (route, response.status, raw[:200])
            return json.loads(raw)

    def scan(lib, want="complete"):
        job = call("scans", {"library_id": lib}, 202)["scan_id"]
        return wait(job, want)

    def wait(job, want):
        deadline = time.monotonic() + 40
        while time.monotonic() < deadline:
            event = call("scans/" + job)
            if event["status"] != "running":
                assert event["status"] == want, event
                return job
            time.sleep(.05)
        raise AssertionError("S3 scan timeout")

    try:
        with serve(command, env) as settings:
            base = settings.removesuffix("settings")
            assert call("libraries")["s3_connections"] == ["documented", "photos"]
            call("settings")
            def register(prefix, status=201, **kwargs):
                req = dict(type="s3", connection="photos", bucket="backups", prefix=prefix)
                return call("libraries", {**req, **kwargs}, status)
            lib = register("photos")["id"]
            for prefix in ("", "photos/", "photos/2024"):
                register(prefix, 409)
            register("../invalid", 400)
            register("safe", 400, bucket="bad/path")
            register("safe", 400, endpoint="http://invalid")
            register("safe", 403, connection="other")
            sibling = register("photos-old/")["id"]
            call("scans", {"library_id": lib, "mode": "full"}, 400)
            job = scan(lib)
            assert [c for c in calls if c[0] == "list"] == [
                ("list", "photos/", ""), ("list", "photos/", "1+/=")]
            entries = call("search", snapshot_id=job)["items"]
            assert sorted(x["path"] for x in entries) == ["a +%é.jpg", "sub/b.jpg"]
            for row in entries:
                obj = row["file"]["object"]
                assert obj["key"] == "photos/" + row["path"] and obj["storage_class"] == "STANDARD"
                assert obj["etag"] == '"opaque"' and "blake3" not in row["file"]
            scan(sibling)
            assert call("search", library_id=sibling)["items"][0]["path"] == "c.jpg"
            assert call("libraries/" + lib + "/snapshots")["items"][0]["totals"]["bytes_read"] == 0
            # S3 can contain both an object and a prefix of the same name.
            objects["photos-old/c.jpg/child"] = b"child"
            page_size = 10
            barrier = threading.Barrier(2)
            parallel = call("scans", {"library_id": sibling, "workers": 2}, 202)["scan_id"]
            wait(parallel, "complete")
            barrier = None
            page_size = 1
            mixed = call("snapshots/" + parallel + "/entries")["items"]
            assert [(r["type"], r["size"]) for r in mixed] == [("entry", 7), ("directory", 5)]

            def md5(data):
                return base64.b64encode(hashlib.md5(data).digest()).decode()
            opaque = '"' + hashlib.md5(b"two").hexdigest() + '"'
            tags.update({"photos/a +%é.jpg": '"' + "a"*32 + '-3"', "photos/sub/b.jpg": opaque})
            headers.update({
                "photos/a +%é.jpg": {"X-Amz-Meta-Md5chksum": md5(b"one"),
                                    "X-Amz-Meta-Mtime": "1700000000.123456789"},
                "photos/sub/b.jpg": {"X-Amz-Meta-Md5chksum": "bad", "X-Amz-Meta-Mtime": "NaN"},
                "photos/full": {"X-Amz-Checksum-Md5": md5(b"full"), "X-Amz-Checksum-Type": "FULL_OBJECT"},
                "photos/conflict": {"X-Amz-Meta-Md5chksum": md5(b"no")},
                "photos/other": {"X-Amz-Checksum-Md5": md5(b"other"), "X-Amz-Checksum-Type": "COMPOSITE"},
            })
            objects.update({"photos/full": b"full", "photos/conflict": b"no", "photos/other": b"other",
                            "photos/sub/": b"", "photos/.hidden": b"skip"})
            calls.clear()
            latest = scan(lib)
            files = {r["path"]: r["file"] for r in call("search", snapshot_id=latest)["items"]}
            assert set(files) == {"a +%é.jpg", "sub/b.jpg", "full", "conflict", "other"}
            assert sorted(c[1] for c in calls if c[0] == "head") == sorted("photos/"+k for k in files)
            a = files["a +%é.jpg"]
            assert a["object"]["checksum_source"] == "rclone" and a["md5"] == hashlib.md5(b"one").hexdigest()
            assert a["mtime"] == "2023-11-14T22:13:20.123456789Z"
            assert a["object"]["last_modified"] == "2025-01-02T03:04:05Z"
            assert "verified_at" not in a and "blake3" not in a
            assert files["full"]["object"]["checksum_source"] == "s3_full_object"
            for name in ("sub/b.jpg", "other"):
                assert "md5" not in files[name] and files[name]["object"]["checksum_source"] == "unknown"
            overview, = [x for x in call("overview")["items"] if x["id"] == lib]
            assert overview["unique_verified_bytes"] == 0 and overview["unhashed"] == 2
            assert overview["duplicates"] == 0 and not call("snapshots/" + latest + "/duplicates")["items"]
            assert call("search", hash=a["md5"])["items"][0]["snapshot_id"] == latest
            assert not call("search", hash=a["md5"], snapshot_id=job)["items"]
            local = home / "source"
            local.mkdir()
            for name, payload in {"renamed": b"one", "b.jpg": b"two", "conflict": b"ok"}.items():
                (local / name).write_bytes(payload)
            source = json.loads(subprocess.check_output([*command, "scan", local], env=env).splitlines()[0])
            comparison = call("comparisons", {"source": [{"snapshot_id": source["scan_id"]}],
                                              "target": [{"snapshot_id": latest}]}, 202)
            route = "comparisons/" + comparison["id"]
            deadline = time.monotonic() + 30
            while call(route)["state"] == "pending":
                assert time.monotonic() < deadline
                time.sleep(.1)
            for finding, name in (("checksum", "renamed"), ("probable", "b.jpg"), ("modified", "conflict")):
                row, = call(route + "/results", finding=finding)["items"]
                assert row["path"] == name and "verified" not in row["findings"]
            # Unsupported fields fall back to ordinary HEAD. Transient errors
            # retry, but a permanent metadata failure remains visible.
            calls.clear()
            failures.update({"photos/sub/b.jpg": [503], "photos/full": [400],
                             "photos/conflict": [403]})
            partial = scan(lib, "partial")
            assert calls.count(("head", "photos/sub/b.jpg")) == 2
            assert calls.count(("head", "photos/full")) == 2
            err, = call("scans/" + partial + "/errors")["items"]
            assert err["retryable"] and err["path"] == "conflict" and "md5" not in err["file"]
            assert not call("search", hash=hashlib.md5(b"no").hexdigest(), library_id=lib)["items"]
            assert call("search", snapshot_id=latest, hash=hashlib.md5(b"no").hexdigest())["items"]
            # Force incomplete listing after a real first page. Never follow a
            # redirect from a list request to an object.
            previous = call("libraries/" + lib + "/snapshots")
            calls.clear()
            failures["1+/="] = [503, 503, 503]
            bad = scan(lib, "failed")
            assert calls.count(("list", "photos/", "1+/=")) == 3
            assert "backups/photos/" in call("scans/" + bad)["warning"]
            assert call("libraries/" + lib + "/snapshots") == previous
            failures["1+/="] = [307]
            call("scans/" + bad + "/resume", {}, 202)
            wait(bad, "failed")
            assert call("libraries/" + lib + "/snapshots") == previous
            call("scans/" + bad + "/resume", {}, 202)
            wait(bad, "complete")
            assert call("libraries/" + lib + "/snapshots")["items"][0]["scan_id"] == bad
            # A syntactically valid but incomplete page cannot replace history.
            previous = call("libraries/" + lib + "/snapshots")
            corrupt.append("count")
            bad_count = scan(lib, "failed")
            assert call("libraries/" + lib + "/snapshots") == previous
            call("scans/" + bad_count + "/cancel", {})
            # Bad metadata may never turn into evidence.
            headers["photos/full"]["X-Amz-Meta-Md5chksum"] = md5(b"wrong")
            headers["photos/conflict"]["ETag"] = '"changed"'
            scan(lib, "partial")
            stale = call("search", library_id=lib)["items"]
            assert all("md5" not in row["file"] for row in stale if row["path"] in ("full", "conflict"))
            # A second operator-defined connection has a documented ETag
            # guarantee. It shares the endpoint's overlap rules.
            register("photos/child", 409, connection="documented")
            trusted = register("trusted", connection="documented")["id"]
            objects["trusted/plain"] = b"two"
            objects["trusted/multi"] = b"one"
            tags["trusted/plain"] = opaque
            tags["trusted/multi"] = tags["photos/a +%é.jpg"]
            calls.clear()
            scan(trusted)
            assert [x for x in calls if x[0] == "head"] == [("head", "trusted/multi")]
            by_path = {x["path"]: x["file"] for x in call("search", library_id=trusted)["items"]}
            assert by_path["plain"]["object"]["checksum_source"] == "provider_etag"
            assert "md5" not in by_path["multi"]
            call("libraries/" + lib + "/remove", {"confirmed": True})
            register("photos", connection="documented")
        # Reopening without credentials preserves browsing, and renaming an
        # endpoint in place never retargets an existing library.
        calls.clear()
        env.pop("FIXTURE_SECRET")
        with serve(command, env) as settings:
            base = settings.removesuffix("settings")
            assert call("search", library_id=trusted)["items"]
            failed = scan(trusted, "failed")
            assert "credentials" in call("scans/" + failed)["warning"]
        conf.write_text(conf.read_text().replace(f":{endpoint.server_port}", ":1"))
        with serve(command, env) as settings:
            base = settings.removesuffix("settings")
            call("scans/" + failed + "/resume", {}, 409)
            call("scans/" + failed + "/cancel", {})
            assert not calls
    finally:
        endpoint.shutdown()
        endpoint.server_close()
        assert not violations, violations
    check((home / "catalog.db").read_bytes())


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp:
        exercise(Path(tmp), sys.argv[1:] or ["./bin/filescan"])
    print("A6 S3 inventory and request audit passed")
