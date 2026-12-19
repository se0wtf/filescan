"""Measure end-to-end CLI throughput independently of database generation."""
import json
from pathlib import Path
import random
import resource
import subprocess
import tempfile
from time import monotonic


def workload(home, files, size):
    root = home / f"source-{files}"
    root.mkdir()
    random_bytes = random.Random(83)
    for i in range(files):
        with (root / str(i)).open("wb") as stream:
            block = random_bytes.randbytes(min(size, 1 << 20))
            for _ in range(size // len(block)):
                stream.write(block)
    for mode in ("full", "incremental"):
        start = monotonic()
        result = subprocess.check_output(
            ["bin/filescan", "scan", root, "--mode", mode, "--offline", "--quiet"],
            env={"HOME": str(home)})
        duration = monotonic() - start
        summary = json.loads(result)
        assert summary["files"] == files and not summary["errors"]
        assert summary["bytes_read"] == (files*size if mode == "full" else 0)
        print(json.dumps(dict(mode=mode, files=files, size=size, seconds=duration,
                              files_s=files/duration, mib_s=summary["bytes_read"]/(1 << 20)/duration,
                              child_high_water_kib=resource.getrusage(resource.RUSAGE_CHILDREN).ru_maxrss)),
              flush=True)


with tempfile.TemporaryDirectory(dir="bin") as temp:
    workload(Path(temp).resolve(), 10000, 4096)
    workload(Path(temp).resolve(), 1, 1 << 30)
