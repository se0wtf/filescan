"""M12 packaged terminal workflows on synthetic data."""
import ctypes
import json
import os
import pty
import secrets
import select
import signal
import struct
import subprocess
import tempfile
from pathlib import Path


def observed(root, run, *args, terminal=True):
    # O_PATH inspection produces no IN_OPEN. Include close events so Linux
    # cannot coalesce consecutive directory opens between the two passes.
    libc = ctypes.CDLL(None)
    fd = libc.inotify_init1(os.O_NONBLOCK)
    assert fd >= 0
    try:
        assert libc.inotify_add_watch(fd, os.fsencode(root), 0x20 | 0x10) >= 0
        output = run("scan", root, *args, terminal=terminal)
        events = os.read(fd, 65536)
    finally:
        os.close(fd)
    walks = reads = 0
    while events:
        _, mask, _, size = struct.unpack_from("iIII", events)
        events = events[16 + size:]
        if mask & 0x20:
            if mask & 0x40000000:
                walks += 1
            else:
                reads += 1
    return output, walks, reads


def test_levels(home, env, root):
    db = home / "server.db"
    secret = secrets.token_hex()
    for level, expected in [("debug", ["debug", "info"]), ("info", ["info"]),
                            ("warn", []), ("error", [])]:
        with subprocess.Popen(["bin/filescan", "serve", "--listen", "127.0.0.1:0",
                               "--database", db, "--log-level", level], env=env,
                              stdout=subprocess.PIPE, stderr=subprocess.PIPE) as proc:
            try:
                assert select.select([proc.stdout], [], [], 10)[0]
                line = proc.stdout.readline()
                assert line.startswith(b"FileScan listening")
                token = Path(str(db) + ".token").read_bytes().strip()
            finally:
                proc.terminate()
                out, err = proc.communicate(timeout=10)
        assert proc.returncode == 0 and token not in line + out + err
        assert [json.loads(e)["level"] for e in err.splitlines()] == expected
        bad = subprocess.run(["bin/filescan", "connect", f"https://{secret}@example.invalid",
                              "--log-level", level], env={**env, "FILESCAN_INGEST_TOKEN": secret},
                             capture_output=True, timeout=10)
        assert bad.returncode and secret.encode() not in bad.stderr + bad.stdout
    for quiet in [False, True]:
        p = subprocess.run(["bin/filescan", "scan", root, "--json", "--log-level", "debug"]
                           + (["--quiet"] if quiet else []), env=env, capture_output=True, check=True)
        assert json.loads(p.stdout.splitlines()[-1])["type"] == "summary"
        assert bool(p.stderr) != quiet
        for line in p.stderr.splitlines():
            assert json.loads(line)["level"] == "debug"


with tempfile.TemporaryDirectory() as tmp:
    home = Path(tmp)
    env = {"HOME": tmp}

    def run(*args, code=0, terminal=False):
        if terminal:
            master, slave = pty.openpty()
        try:
            p = subprocess.run(["bin/filescan", *args], env=env, stdout=slave if terminal else subprocess.PIPE,
                               stderr=slave if terminal else subprocess.PIPE, timeout=30)
            assert p.returncode == code, (args, p.stderr)
            if terminal:
                return os.read(master, 65536).decode()
            return (p.stderr if code else p.stdout).decode()
        finally:
            if terminal:
                os.close(master)
                os.close(slave)

    top = run()
    assert top.endswith("\n")
    for flag in ["help", "-h", "-help", "--help"]:
        assert run(flag) == top
    for cmd in ("serve scan libraries benchmark connect upload status pause cancel resume history "
                "snapshot changes pin unpin retain disable enable remove backup restore version").split():
        helptext = run("help", cmd)
        assert helptext.endswith("\n") and "Required" in helptext and "Example" in helptext
        for flag in ["-h", "-help", "--help"]:
            assert run(cmd, flag) == helptext
    assert "filescan help scan" in run("scan", "--name", "Missing", code=2)
    for args in [("retain", "ID"), ("benchmark",), ("version", "extra"),
                 ("serve", "--log-level", "bogus"), ("resume", "ID", "--workers", "0")]:
        assert "filescan help " + args[0] in run(*args, code=2)
    assert "LIBRARY_ID" in run("libraries")
    assert not list(home.iterdir())
    root = home / "drive"
    root.mkdir()
    for i in range(8):
        (root / str(i)).write_bytes(bytes(1024))
    (root / ".hidden").write_bytes(b"private")
    (root / "link").symlink_to(root / "1")
    os.mkfifo(root / "pipe")
    assert "8 files" in run("benchmark", root)
    assert list(home.iterdir()) == [root]
    assert "omit --library" in run("scan", root, "--library", "unknown", code=1)
    first, walks, reads = observed(root, run, "--name", "BigSpeedy", "--type", "external")
    assert "Discovering" in first and "8.19 kB" in first, first
    assert (walks, reads) == (2, 8), (walks, reads)
    listing = run("libraries")
    assert "BigSpeedy" in listing and "external" in listing
    other = home / "other"
    other.mkdir()
    uid = listing.splitlines()[1].split()[0]
    assert "mount" in run("scan", other, "--library", uid, code=1)
    assert listing == run("libraries")
    second, walks, reads = observed(root, run)
    assert "previous snapshot" in second and "0 B read" in second
    assert (walks, reads) == (1, 0)
    assert observed(root, run, "--include-hidden", "--mode", "quick")[1:] == (2, 0)
    assert observed(root, run, "--no-estimate", "--mode", "full")[1:] == (1, 8)
    for args in [("--quiet",), ("--json",), ()]:
        assert observed(root, run, "--mode", "quick", "--include-hidden", *args,
                        terminal=bool(args))[1:] == (1, 0)
    records = run("scan", root, "--json", "--mode", "full").splitlines()
    assert json.loads(records[-1])["bytes_read"] == 8192
    assert json.loads(records[0])["library"]["id"] == uid
    run("scan", root, "--exclude", "1", "--exclude", "2")
    before = run("libraries")
    result = run("benchmark", root)
    assert "--workers" in result and "6 files" in result
    assert before == run("libraries")
    for cmd in [["libraries"], ["benchmark", root], ["scan", root],
                ["serve", "--roots", root, "--database", home / "other.db", "--listen", "127.0.0.1:0"]]:
        with (root / "0").open("ab") as unsafe:
            p = subprocess.run(["bin/filescan", *cmd, "--log-level", "debug"],
                               env=env, stdout=subprocess.PIPE, stderr=unsafe, timeout=10)
            assert p.returncode == 1 and unsafe.tell() == 1024
    with subprocess.Popen(["bin/filescan", "scan", root, "--mode", "full", "--rate", "1"],
                          env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE) as p:
        job = json.loads(p.stdout.readline())["scan_id"]
        p.send_signal(signal.SIGINT)
        assert p.wait(timeout=10) == 130
    resumed = run("resume", job, "--rate", "4096", terminal=True)
    assert "previous snapshot" in resumed and "avg" in resumed and "Finalizing" in resumed, resumed
    if os.getuid() != 0:
        unreadable = root / "unreadable"
        unreadable.mkdir(mode=0)
        try:
            partial = run("scan", root, "--include-hidden", "--mode", "quick", code=4, terminal=True)
            assert "Discovery incomplete" in partial and "1 errors" in partial
            assert "inconclusive" in run("benchmark", root, code=1)
        finally:
            unreadable.chmod(0o700)
    test_levels(home, env, root)
print("M12 CLI help, benchmark, selection, logging, traversal, progress, resume and JSON passed")
