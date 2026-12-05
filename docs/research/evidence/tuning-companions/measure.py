"""Measure adapters using the existing normalized fixture oracles, on Darwin."""

import csv
import ctypes
import json
import os
import random
import runpy
import subprocess
import sys
import tempfile
import time
from pathlib import Path

lib = ctypes.CDLL("/usr/lib/libproc.dylib")


def family_rss(pid):
    nodes = [pid]
    visited = set()
    total = 0
    while nodes:
        current = nodes.pop()
        if current in visited:
            continue
        visited.add(current)
        info = ctypes.create_string_buffer(96)
        if lib.proc_pidinfo(current, 4, 0, info, 96) == 96:
            total += int.from_bytes(info.raw[8:16], "little")
        pids = (ctypes.c_int * 256)()
        n = lib.proc_listchildpids(current, pids, ctypes.sizeof(pids))
        if n >= len(pids):
            raise RuntimeError("sample truncated")
        if n > 0:
            nodes.extend(pids[:n])
    return total, len(visited)


def observe(argv, cwd):
    with tempfile.TemporaryFile() as out, tempfile.TemporaryFile() as err:
        start = time.perf_counter_ns()
        peak = 0
        family = 0
        points = 0
        with subprocess.Popen(argv, cwd=cwd, stdout=out, stderr=err) as p:
            while True:
                child, status, usage = os.wait4(p.pid, os.WNOHANG)
                if child:
                    p.returncode = os.waitstatus_to_exitcode(status)
                    break
                size, count = family_rss(p.pid)
                peak = max(peak, size)
                family = max(family, count)
                points += 1
                time.sleep(0.003)
        elapsed = (time.perf_counter_ns() - start) / 1e6
        out.seek(0)
        err.seek(0)
        if p.returncode != 1:
            raise ValueError((argv, p.returncode, err.read()[:500]))
        if peak == 0:
            raise RuntimeError("process sampling unavailable")
        return json.load(out), [
            peak / 1048576,
            usage.ru_maxrss / 1048576,
            1000 * (usage.ru_stime + usage.ru_utime),
            elapsed,
            family,
            points,
        ]


def main():
    out = Path(sys.argv.pop(1))
    mod = runpy.run_path("scripts/benchmark-lint-upstream.py")
    rng = random.Random(341)
    with out.open("w") as f:
        writer = csv.writer(f, lineterminator="\n")
        writer.writerow(
            [
                "case",
                "side",
                "round",
                "sampled_family_rss_mib",
                "wait4_maxrss_mib",
                "wait4_cpu_ms",
                "elapsed_ms",
                "max_processes",
                "samples",
            ]
        )

        def measure(name, commands, normalize, golden, samples, warmups, cwd=None):
            if name not in ("ESLint adapter", "golangci-lint adapter"):
                return
            expected = normalize(json.loads(golden.read_bytes()))
            for i in range(-warmups, samples):
                order = [0, 1]
                rng.shuffle(order)
                for side in order:
                    payload, metrics = observe(commands[side], cwd)
                    rows = (
                        normalize(payload)
                        if side
                        else mod["candidate_findings"](payload)
                    )
                    if rows != expected:
                        raise ValueError((name, rows, expected))
                    if i >= 0:
                        writer.writerow(
                            [name, "original" if side else "adapter", i, *metrics]
                        )
                f.flush()

        mod["main"].__globals__["measure"] = measure
        mod["main"]()


if __name__ == "__main__":
    main()
