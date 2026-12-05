"""Check a larger second Python corpus and benchmark only matched outcomes (Darwin/Linux)."""

import csv
import hashlib
import json
import os
import random
import subprocess
import sys
import sysconfig
from pathlib import Path

from sweep import invoke


def main():
    candidate, workers, ruff, scratch, output = map(Path, sys.argv[1:])
    std = Path(sysconfig.get_path("stdlib"))
    packages = [
        "asyncio",
        "collections",
        "concurrent",
        "email",
        "encodings",
        "importlib",
        "json",
        "logging",
        "unittest",
        "urllib",
        "http",
        "xml",
        "xmlrpc",
        "tomllib",
        "multiprocessing",
        "html",
        "wsgiref",
    ]
    original = []
    normalized = []
    records = []
    for name in packages:
        for p in sorted((std / name).rglob("*.py")):
            rel = p.relative_to(std)
            if p.is_symlink():
                continue
            raw = p.read_bytes()
            oracle = subprocess.run(
                [
                    ruff,
                    "format",
                    "--isolated",
                    "--no-cache",
                    "--stdin-filename",
                    p,
                    "-",
                ],
                input=raw,
                capture_output=True,
                check=True,
            )
            target = oracle.stdout
            q = subprocess.run(
                [candidate, "format", p], capture_output=True, check=False
            )
            matched = (
                q.stdout == target
                and not q.stderr
                and q.returncode == int(target != raw)
            )
            if matched:
                original.append((p, target != raw))
            copy = scratch / "normalized" / rel
            copy.parent.mkdir(parents=True, exist_ok=True)
            copy.write_bytes(target)
            q = subprocess.run(
                [candidate, "format", copy], capture_output=True, check=False
            )
            same = q.stdout == target and q.returncode == 0 and not q.stderr
            if same:
                normalized.append((copy, False))
            records.append(
                {
                    "path": str(rel),
                    "bytes": len(raw),
                    "sha256": hashlib.sha256(raw).hexdigest(),
                    "output_sha256": hashlib.sha256(target).hexdigest(),
                    "original_matches": matched,
                    "normalized_matches": same,
                    "ruff_changed": raw != target,
                }
            )
    (output / "stdlib-manifest.json").write_text(
        json.dumps(
            {"python": sys.version, "root": str(std), "files": records}, indent=2
        )
        + "\n"
    )
    measure_sets(
        candidate,
        workers,
        ruff,
        output / "stdlib.csv",
        [("original", original), ("normalized", normalized)],
    )


def measure_sets(candidate, workers, ruff, result_path, cases):
    rng = random.Random(423)
    with result_path.open("w") as f:
        w = csv.writer(f, lineterminator="\n")
        w.writerow(["case", "variant", "round", "peak_rss_mib", "cpu_ms", "wall_ms"])
        for case, inputs in cases:
            inputs.sort()
            paths = [v[0] for v in inputs]
            dirty = [p for p, d in inputs if d]
            print(case, len(paths), "changed", len(dirty), flush=True)
            if len(paths) < 2:
                continue
            expected = (
                int(bool(dirty)),
                b"",
                b"".join(f'"{p}" needs formatting\n'.encode() for p in dirty),
            )
            settings = {
                "default": ([candidate, "format"], {}, expected),
                "p2gc200": (
                    [candidate, "format"],
                    {"GOMAXPROCS": "2", "GOGC": "200"},
                    expected,
                ),
            }
            for workers_n in (2, 3, 4, 8):
                settings[f"w{workers_n}-gc200"] = (
                    [workers, "format", f"--spike-workers={workers_n}"],
                    {"GOMAXPROCS": str(workers_n), "GOGC": "200"},
                    expected,
                )
            # Single-file byte comparisons above establish the exact outputs.
            for n in ("1", "default"):
                settings["ruff-" + n] = (
                    [ruff, "format", "--isolated", "--no-cache", "--check", "--silent"],
                    {"RAYON_NUM_THREADS": n} if n != "default" else {},
                    (int(bool(dirty)), b"", b""),
                )
            for i in range(-1, 7):
                keys = list(settings)
                rng.shuffle(keys)
                for k in keys:
                    cmd, env, ex = settings[k]
                    actual, row = invoke([*cmd, *paths], os.environ | env)
                    if actual != ex:
                        raise ValueError(
                            (case, k, actual[0], actual[1][:80], actual[2][:220])
                        )
                    if i >= 0:
                        w.writerow([case, k, i, *row])
                f.flush()


if __name__ == "__main__":
    main()
