"""Measure individual formatter processes on Darwin or Linux using wait4.

usage: python3 measure.py matrix.json results.json
Each matrix row supplies input/expected file paths and commands. Each command
has name, argv and expected exit status. The caller selects tool versions.
"""

import hashlib
import json
import os
import statistics
import subprocess
import sys
import tempfile
import time
from pathlib import Path


def digest(file):
    file.seek(0)
    return hashlib.file_digest(file, "sha256").digest()


def measure(command, source, expected):
    with (
        source.open("rb") as stdin,
        tempfile.TemporaryFile() as stdout,
        tempfile.TemporaryFile() as stderr,
    ):
        start = time.perf_counter_ns()
        with subprocess.Popen(
            command["argv"], stdin=stdin, stdout=stdout, stderr=stderr
        ) as child:
            _, status, usage = os.wait4(child.pid, 0)
            wall_ms = (time.perf_counter_ns() - start) / 1e6
            child.returncode = os.waitstatus_to_exitcode(status)
        if child.returncode != command["status"] or digest(stdout) != expected:
            stderr.seek(0)
            raise RuntimeError(
                f"{command['name']}: output/status mismatch ({child.returncode}): {stderr.read(1024)!r}"
            )
        scale = 1024 * 1024 if sys.platform == "darwin" else 1024
        return {
            "ms": wall_ms,
            "cpu_ms": 1000 * (usage.ru_utime + usage.ru_stime),
            "rss_mib": usage.ru_maxrss / scale,
        }


def main():
    if sys.platform not in ("darwin", "linux"):
        raise SystemExit("resource units are supported on Darwin and Linux")
    matrix = json.loads(Path(sys.argv[1]).read_text())
    results = []
    for case in matrix["cases"]:
        commands = case["commands"]
        data = {cmd["name"]: [] for cmd in commands}
        with Path(case["expected"]).open("rb") as expected_file:
            expected = digest(expected_file)
        for i in range(-1, matrix["samples"]):
            order = commands[i % len(commands) :] + commands[: i % len(commands)]
            for cmd in order:
                sample = measure(cmd, Path(case["source"]), expected)
                if i >= 0:
                    data[cmd["name"]].append(sample)
        for name, samples in data.items():
            median = {
                k: round(statistics.median(x[k] for x in samples), 2)
                for k in samples[0]
            }
            results.append(
                {
                    "case": case["name"],
                    "name": name,
                    "median": median,
                    "samples": samples,
                }
            )
            print(case["name"], name, median, flush=True)
    Path(sys.argv[2]).write_text(json.dumps(results, indent=2) + "\n")


if __name__ == "__main__":
    main()
