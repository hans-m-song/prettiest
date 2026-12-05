"""Sweep real project-report CLIs; arguments and environment are described in README."""

import argparse
import csv
import json
import os
import random
import subprocess
import sys
import tempfile
import time
from pathlib import Path


def invoke(argv, env):
    with tempfile.TemporaryFile() as out, tempfile.TemporaryFile() as err:
        t = time.perf_counter_ns()
        with subprocess.Popen(argv, stdout=out, stderr=err, env=env) as p:
            _, status, r = os.wait4(p.pid, 0)
            elapsed = (time.perf_counter_ns() - t) / 1e6
            p.returncode = os.waitstatus_to_exitcode(status)
        out.seek(0)
        err.seek(0)
        return (p.returncode, out.read(), err.read()), [
            r.ru_maxrss / (1048576 if sys.platform == "darwin" else 1024),
            1000 * (r.ru_utime + r.ru_stime),
            elapsed,
        ]


def main():
    ap = argparse.ArgumentParser()
    for name in ("candidate", "workers", "goroot", "manifest", "output"):
        ap.add_argument("--" + name, type=Path, required=True)
    ap.add_argument("--samples", type=int, default=5)
    opt = ap.parse_args()
    m = json.loads(opt.manifest.read_text())
    pyfiles = [Path(m["source_root"]) / p for p in m["exact_output_match_files"]]
    gofiles = sorted(
        p
        for group in ("go", "net", "encoding", "compress")
        for p in (opt.goroot / "src" / group).rglob("*.go")
        if "testdata" not in p.parts
        and not p.name.startswith(("_", "."))
        and p.is_file()
        and not p.is_symlink()
    )
    cases = {"go868": gofiles, "python54": pyfiles}
    rng = random.Random(2911)
    with opt.output.open("w") as f:
        w = csv.writer(f, lineterminator="\n")
        w.writerow(["case", "variant", "round", "peak_rss_mib", "cpu_ms", "wall_ms"])
        for case, files in cases.items():
            go = case.startswith("go")
            ref = (
                [opt.goroot / "bin" / "gofmt", "-l"]
                if go
                else [
                    m["ruff_binary"],
                    "format",
                    "--isolated",
                    "--no-cache",
                    "--check",
                    "--silent",
                ]
            )
            dirty = []
            for p in files:
                src = p.read_bytes()
                native = subprocess.run(
                    [opt.candidate, "format", p], check=False, capture_output=True
                )
                oracle = subprocess.run(
                    [ref[0], p]
                    if go
                    else [
                        ref[0],
                        "format",
                        "--isolated",
                        "--no-cache",
                        "--stdin-filename",
                        p,
                        "-",
                    ],
                    input=None if go else src,
                    check=False,
                    capture_output=True,
                )
                if (
                    native.stdout != oracle.stdout
                    or native.stderr
                    or oracle.stderr
                    or oracle.returncode
                    or native.returncode != int(native.stdout != src)
                ):
                    raise ValueError(f"oracle mismatch {p}")
                if native.stdout != src:
                    dirty.append(p)
            if dirty and not go:
                raise ValueError("expected unchanged Ruff subset")
            expected = (
                int(bool(dirty)),
                b"",
                b"".join(f'"{p}" needs formatting\n'.encode() for p in dirty),
            )
            upstream = (0, b"".join(f"{p}\n".encode() for p in dirty), b"")
            settings = {
                "serial": ([opt.candidate, "format"], {}, expected),
                "upstream": (ref, {}, upstream),
            }
            if not go:
                settings["upstream-1"] = (ref, {"RAYON_NUM_THREADS": "1"}, upstream)
            for n in (1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 12, 16):
                settings[f"w{n}"] = (
                    [opt.workers, "format", f"--spike-workers={n}"],
                    {},
                    expected,
                )
            for n in (2, 4, 8):
                argv, _, ex = settings[f"w{n}"]
                settings[f"w{n}-P{n}"] = (argv, {"GOMAXPROCS": str(n)}, ex)
            print(
                case,
                len(files),
                sum(p.stat().st_size for p in files),
                len(dirty),
                flush=True,
            )
            for i in range(-1, opt.samples):
                order = list(settings)
                rng.shuffle(order)
                for key in order:
                    argv, extra, ex = settings[key]
                    actual, stats = invoke([*argv, *files], os.environ | extra)
                    if actual != ex:
                        raise ValueError(
                            (case, key, actual[0], actual[1][:100], actual[2][:200])
                        )
                    if i >= 0:
                        w.writerow([case, key, i, *stats])
                f.flush()


if __name__ == "__main__":
    main()
