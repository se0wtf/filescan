"""M12 native Apple Silicon verification on synthetic APFS disk images.

Builds APFS and case-sensitive APFS disk images with hdiutil, mounts them
read-only, and verifies: manifest stability across scans (no source
mutation), quick mode with zero content reads, full-mode digests matching an
independently computed manifest, resource forks and xattrs excluded from
digests, symlinks never followed, stable volume identity across remount,
clean root identity on firmlinked paths, and the unpacked release archive.

Produces bin/exchange/ holding one full-scan inventory plus the independent
manifest for the Linux cross-platform exchange test (tests/exchange.py).

Runs only on macOS arm64 CI runners; exits 77 (skip) elsewhere.
"""
import hashlib
import json
import os
import plistlib
import shutil
import stat
import subprocess
import sys
import tempfile
from pathlib import Path

SKIP = 77


def run(*args, code=0, env=None, timeout=300):
    p = subprocess.run(list(args), env=env, capture_output=True, timeout=timeout)
    assert p.returncode == code, (args, p.returncode, p.stdout.decode(), p.stderr.decode())
    return p.stdout.decode()


def attach(image, readonly=False):
    """Attach an image and return its mount point, parsed from the plist."""
    args = ["attach", str(image), "-nobrowse", "-plist"]
    if readonly:
        args.append("-readonly")
    data = plistlib.loads(subprocess.run(["hdiutil", *args], capture_output=True, check=True).stdout)
    for entity in data["system-entities"]:
        if "mount-point" in entity:
            return Path(entity["mount-point"])
    raise AssertionError(f"no mount point for {image}: {data}")


def volume_key(mount):
    info = subprocess.check_output(["diskutil", "info", "-plist", str(mount)])
    return "apfs:" + plistlib.loads(info)["VolumeUUID"].lower()


def detach(mount):
    subprocess.run(["hdiutil", "detach", str(mount)], capture_output=True, timeout=120)


def populate(root, case_pair=False):
    """Deterministic fixture: hidden file, unicode name, hard link, resource
    fork, and symlinks (internal, loop and escaping the root)."""
    (root / "hello.txt").write_bytes(b"hello world\n")
    (root / "sub").mkdir()
    (root / "sub" / "nested.txt").write_bytes(b"nested content\n")
    (root / ".hidden").write_bytes(b"hidden\n")
    (root / "resource.txt").write_bytes(b"resource data fork\n")
    fork = b"RSRC-FORK-BYTES"
    try:
        with open(root / "resource.txt" / "..namedfork" / "rsrc", "wb") as f:
            f.write(fork)
    except OSError:
        try:
            subprocess.run(["xattr", "-w", "com.apple.ResourceFork", fork.decode(),
                            str(root / "resource.txt")], check=True, capture_output=True)
        except (OSError, subprocess.CalledProcessError):
            # Best effort on filesystems without resource forks: a plain
            # xattr must still stay out of the content digest.
            os.setxattr(root / "resource.txt", "user.filescan-rsrc", fork)
    os.link(root / "hello.txt", root / "hard.txt")
    os.symlink("hello.txt", root / "link-internal")
    os.symlink("link-loop", root / "link-loop")
    os.symlink("/etc/hosts", root / "link-escape")
    (root / "caf\u00e9.txt").write_bytes(b"unicode\n")
    if case_pair:
        (root / "Photo.jpg").write_bytes(b"upper\n")
        (root / "photo.jpg").write_bytes(b"lower\n")


def manifest(root):
    """Independent manifest: data-fork md5 and size per regular file, plus
    symlink targets. Resource forks and xattrs are never read here."""
    files, symlinks = [], []
    for dirpath, dirnames, filenames in os.walk(root, followlinks=False):
        for name in dirnames + filenames:
            p = os.path.join(dirpath, name)
            rel = os.path.relpath(p, root)
            st = os.lstat(p)
            if stat.S_ISLNK(st.st_mode):
                symlinks.append({"path": rel, "target": os.readlink(p)})
            elif stat.S_ISREG(st.st_mode):
                h = hashlib.md5()
                with open(p, "rb") as f:
                    for chunk in iter(lambda: f.read(65536), b""):
                        h.update(chunk)
                files.append({"path": rel, "size": st.st_size, "md5": h.hexdigest()})
    files.sort(key=lambda f: f["path"])
    symlinks.sort(key=lambda s: s["path"])
    return {"files": files, "symlinks": symlinks}


def scan(binary, root, env, *args, code=0):
    p = subprocess.run([binary, "scan", str(root), "--offline", "--json", *args],
                       env=env, capture_output=True, timeout=600)
    assert p.returncode == code, (args, p.returncode, p.stderr.decode())
    events = [json.loads(line) for line in p.stdout.splitlines() if line.strip()]
    header = events[0]
    assert header["type"] == "scope", header
    summary = events[-1]
    assert summary["type"] == "summary", summary
    entries = {e["path"]: e["file"] for e in events if e.get("type") == "entry"}
    return header, entries, summary


def check_entries(entries, man, label):
    """Every manifest regular file appears with matching size and data-fork
    md5; no symlink appears as an entry."""
    for f in man["files"]:
        got = entries.get(f["path"])
        assert got is not None, (label, "missing entry", f["path"])
        assert got["size"] == f["size"], (label, f["path"], got["size"], f["size"])
        assert got.get("md5") == f["md5"], (label, f["path"], got.get("md5"), f["md5"])
    for s in man["symlinks"]:
        assert s["path"] not in entries, (label, "symlink followed", s["path"])


def exercise(binary, work):
    binary = os.path.abspath(binary)
    # macOS TMPDIR can start with /var, a symlink to /private/var.
    # FileScan requires every ancestor of its state files to be symlink-free.
    work = work.resolve(strict=True)
    home = work / "home"
    home.mkdir()
    env = {"HOME": str(home), "XDG_DATA_HOME": str(home / "data"),
           "XDG_CONFIG_HOME": str(home / "config"), "PATH": os.environ.get("PATH", "")}
    exchange = Path("bin/exchange")
    exchange.mkdir(parents=True, exist_ok=True)
    mounts = []

    def make_image(name, fs):
        image = work / f"{name}.dmg"
        run("hdiutil", "create", "-size", "32m", "-fs", fs, "-volname", name, "-ov", str(image))
        return image

    try:
        # === APFS image: read-write attach, fixture, quick and full scans ===
        image = make_image("FSData", "APFS")
        mount = attach(image)
        mounts.append(mount)
        populate(mount)
        before = manifest(mount)

        # Quick mode reads metadata only.
        header, entries, summary = scan(binary, mount, env, "--mode", "quick")
        assert summary["bytes_read"] == 0, summary
        assert ".hidden" not in entries, "hidden file included by default"
        lib_id = header["library"]["id"]
        first_key = volume_key(mount)
        assert header["library"]["root"]["filesystem"] == first_key, header["library"]

        # Full mode with hidden files included: digests match the manifest.
        header, entries, summary = scan(binary, mount, env, "--mode", "full", "--include-hidden")
        assert header["library"]["id"] == lib_id
        assert summary["bytes_read"] > 0, summary
        check_entries(entries, before, "full scan")
        # The resource fork must not enter the digest: resource.txt matches
        # its data-fork-only md5 from the independent manifest.
        inventory = Path(summary["inventory"])
        assert inventory.exists(), inventory
        shutil.copyfile(inventory, exchange / "inventory.filescan")
        (exchange / "manifest.json").write_text(json.dumps(before, indent=1))

        # The source is untouched by every scan.
        after = manifest(mount)
        assert after == before, "source manifest changed across scans"

        # === Stable volume identity across remount, on a read-only mount ===
        detach(mount)
        mounts.remove(mount)
        mount = attach(image, readonly=True)
        mounts.append(mount)
        header, entries, summary = scan(binary, mount, env, "--mode", "full", "--include-hidden")
        assert header["library"]["id"] == lib_id, (header["library"]["id"], lib_id)
        assert header["library"]["root"]["filesystem"] == first_key, header["library"]
        check_entries(entries, before, "read-only remount")
        assert manifest(mount) == before, "read-only mount changed the source"
        # The mount is genuinely read-only.
        p = subprocess.run(["touch", str(mount / "should-fail")], capture_output=True)
        assert p.returncode != 0, "read-only mount accepted a write"

        # === Symlinked root path resolves to the same registered identity ===
        linkroot = work / "linkroot"
        os.symlink(mount, linkroot)
        header, _, _ = scan(binary, linkroot, env, "--mode", "quick")
        assert header["library"]["id"] == lib_id, header["library"]

        # === Firmlinked /tmp path scans cleanly ===
        tmpdir = Path(tempfile.mkdtemp(prefix="filescan-firmlink-", dir="/tmp"))
        (tmpdir / "a.txt").write_bytes(b"firmlink\n")
        header, entries, summary = scan(binary, tmpdir, env, "--mode", "full")
        assert entries.get("a.txt", {}).get("md5") == hashlib.md5(b"firmlink\n").hexdigest()
        shutil.rmtree(tmpdir)

        detach(mount)
        mounts.remove(mount)

        # === Case-sensitive APFS image: case variants coexist ===
        case_image = make_image("FSCase", "Case-sensitive APFS")
        case_mount = attach(case_image)
        mounts.append(case_mount)
        populate(case_mount, case_pair=True)
        case_before = manifest(case_mount)
        paths = [f["path"] for f in case_before["files"]]
        assert "Photo.jpg" in paths and "photo.jpg" in paths, paths
        header, entries, summary = scan(binary, case_mount, env, "--mode", "full", "--include-hidden")
        # A newly mounted image can reuse the previous device number and root inode.
        case_key = volume_key(case_mount)
        assert case_key != first_key
        assert header["library"]["root"]["filesystem"] == case_key, header["library"]
        assert header["library"]["id"] != lib_id, header["library"]
        check_entries(entries, case_before, "case-sensitive scan")
        assert entries["Photo.jpg"]["md5"] != entries["photo.jpg"]["md5"]
        # Raw unicode bytes survive in the inventory records.
        assert "caf\u00e9.txt" in entries, list(entries)
        assert manifest(case_mount) == case_before
        detach(case_mount)
        mounts.remove(case_mount)

        # === Read-only (UDRO) image scans without mutation ===
        ro_image = make_image("FSRO", "APFS")
        ro_mount = attach(ro_image)
        mounts.append(ro_mount)
        populate(ro_mount)
        ro_before = manifest(ro_mount)
        detach(ro_mount)
        mounts.remove(ro_mount)
        ro_udro = work / "FSRO-ro.dmg"
        run("hdiutil", "convert", str(ro_image), "-format", "UDRO", "-o", str(ro_udro))
        ro_mount = attach(ro_udro, readonly=True)
        mounts.append(ro_mount)
        header, entries, summary = scan(binary, ro_mount, env, "--mode", "full", "--include-hidden")
        check_entries(entries, ro_before, "UDRO scan")
        assert manifest(ro_mount) == ro_before
        p = subprocess.run(["touch", str(ro_mount / "should-fail")], capture_output=True)
        assert p.returncode != 0, "UDRO mount accepted a write"
        detach(ro_mount)
        mounts.remove(ro_mount)

        # === Unpacked release archive runs from a clean home ===
        archive = Path("bin/filescan-darwin-arm64.tar.gz")
        assert archive.exists(), archive
        unpacked = work / "unpacked"
        unpacked.mkdir()
        run("tar", "-xzf", str(archive), "-C", str(unpacked))
        clean_home = work / "clean-home"
        clean_home.mkdir()
        clean_env = {**env, "HOME": str(clean_home),
                     "XDG_DATA_HOME": str(clean_home / "data"),
                     "XDG_CONFIG_HOME": str(clean_home / "config")}
        out = run(str(unpacked / "filescan"), "version", env=clean_env)
        assert "FileScan M12" in out, out
        out = run("file", str(unpacked / "filescan"))
        assert "arm64" in out, out
        sample = work / "sample"
        sample.mkdir()
        (sample / "x.txt").write_bytes(b"archive\n")
        header, entries, summary = scan(str(unpacked / "filescan"), sample, clean_env, "--mode", "full")
        assert entries["x.txt"]["md5"] == hashlib.md5(b"archive\n").hexdigest()
    finally:
        for m in mounts:
            detach(m)

    print("macOS APFS images, read-only mounts, remount identity, resource forks, symlinks, firmlinks and archive passed")


def main():
    if sys.platform != "darwin" or os.uname().machine != "arm64":
        print("SKIP: macOS arm64 required")
        sys.exit(SKIP)
    binary = sys.argv[1] if len(sys.argv) > 1 else "./bin/filescan-darwin-arm64"
    with tempfile.TemporaryDirectory(prefix="filescan-apfs-") as work:
        exercise(binary, Path(work))


if __name__ == "__main__":
    main()
