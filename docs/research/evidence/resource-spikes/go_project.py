"""Benchmark the ordinary Go report CLI and experimental workers over real Go sources."""

import csv
import os
import statistics
import subprocess
import sys
import tempfile
import time
from pathlib import Path


def check(directory, comparison_binary, worker_binary, gofmt, output):
    groups = ("go", "net", "encoding", "compress")
    files = sorted(
        p
        for group in groups
        for p in (directory / group).rglob("*.go")
        if "testdata" not in p.parts
        and not p.name.startswith(("_", "."))
        and p.is_file()
        and not p.is_symlink()
    )
    changed = []
    for p in files:
        target = subprocess.check_output([gofmt, p])
        needs_change = target != p.read_bytes()
        actual = subprocess.run(
            [comparison_binary, "format", p], capture_output=True, check=False
        )
        if (
            actual.stdout != target
            or actual.returncode != int(needs_change)
            or actual.stderr
        ):
            raise ValueError(f"file parity mismatch: {p}")
        if needs_change:
            changed.append(p)

    commands = {
        "current": [comparison_binary, "format"],
        "workers2-P2": [
            "env",
            "GOMAXPROCS=2",
            worker_binary,
            "format",
            "--spike-workers=2",
        ],
        "workers4-P4": [
            "env",
            "GOMAXPROCS=4",
            worker_binary,
            "format",
            "--spike-workers=4",
        ],
        "workers8-P8": [
            "env",
            "GOMAXPROCS=8",
            worker_binary,
            "format",
            "--spike-workers=8",
        ],
        "gofmt": [gofmt, "-l"],
        "gofmt-P2": ["env", "GOMAXPROCS=2", gofmt, "-l"],
    }
    output_files = b"".join(f"{p}\n".encode() for p in changed)
    report = b"".join(f'"{p}" needs formatting\n'.encode() for p in changed)
    observations = []
    for i in range(-1, 7):
        names = list(commands)
        for name in names[i % len(names) :] + names[: i % len(names)]:
            with tempfile.TemporaryFile() as stdout, tempfile.TemporaryFile() as stderr:
                start = time.perf_counter_ns()
                with subprocess.Popen(
                    [*commands[name], *files], stdout=stdout, stderr=stderr
                ) as proc:
                    _, status, usage = os.wait4(proc.pid, 0)
                    elapsed = (time.perf_counter_ns() - start) / 1e6
                    proc.returncode = os.waitstatus_to_exitcode(status)
                stdout.seek(0)
                stderr.seek(0)
                expected = (
                    (0, output_files, b"")
                    if name.startswith("gofmt")
                    else (int(bool(changed)), b"", report)
                )
                if (proc.returncode, stdout.read(), stderr.read()) != expected:
                    raise ValueError(f"report mismatch for {name}")
            if i >= 0:
                divisor = 1024**2 if sys.platform == "darwin" else 1024
                observations.append(
                    [
                        name,
                        i,
                        usage.ru_maxrss / divisor,
                        1000 * (usage.ru_stime + usage.ru_utime),
                        elapsed,
                    ]
                )
    print(
        len(files),
        "files,",
        sum(p.stat().st_size for p in files),
        "bytes,",
        len(changed),
        "changed",
    )
    with output.open("w") as f:
        writer = csv.writer(f, lineterminator="\n")
        writer.writerow(["variant", "round", "peak_rss_mib", "cpu_ms", "wall_ms"])
        writer.writerows(observations)
    for name in commands:
        print(
            name,
            [
                round(statistics.median(r[i] for r in observations if r[0] == name), 2)
                for i in range(2, 5)
            ],
        )


if __name__ == "__main__":
    if sys.platform not in ("darwin", "linux") or len(sys.argv) != 6:
        raise SystemExit(
            "usage on macOS or Linux: go_project.py GOROOT_SRC PRETTIEST WORKER_SPIKE GOFMT OUTPUT_CSV"
        )
    check(Path(sys.argv[1]).resolve(), *sys.argv[2:5], Path(sys.argv[5]))
