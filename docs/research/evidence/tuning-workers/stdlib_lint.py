"""Check E722 parity on 317 original CPython files, then time the matched subset."""

import csv
import hashlib
import json
import os
import random
import subprocess
import sys
from collections import defaultdict
from pathlib import Path

from sweep import invoke


def byte_position(point, lines):
    row = point["row"]
    return row, 1 + len(lines[row - 1][: point["column"] - 1].encode())


def main():
    candidate, ruff, out = map(Path, sys.argv[1:])
    manifest = json.loads((out / "stdlib-manifest.json").read_text())
    root = Path(manifest["root"])
    paths = [root / r["path"] for r in manifest["files"]]
    for r, p in zip(manifest["files"], paths, strict=True):
        if hashlib.sha256(p.read_bytes()).hexdigest() != r["sha256"]:
            raise ValueError(p)
    native = [candidate, "lint", "--provider", "python-native", "--json"]
    official = [
        ruff,
        "check",
        "--isolated",
        "--no-cache",
        "--select",
        "E722",
        "--output-format",
        "json",
    ]

    def capture(cmd):
        q = subprocess.run(cmd, capture_output=True, check=False)
        if q.returncode not in (0, 1) or q.stderr:
            raise ValueError((cmd[0], q.returncode, q.stderr[:220]))
        return json.loads(q.stdout)

    bypath = defaultdict(list)
    for f in capture([*official, *paths]):
        p = Path(f["filename"])
        lines = p.read_bytes().decode("utf-8-sig").splitlines()

        bypath[p].append(
            (
                f["code"],
                f["severity"],
                f["message"],
                *byte_position(f["location"], lines),
                *byte_position(f["end_location"], lines),
            )
        )
    matched = []
    gaps = {}
    issue_count = 0
    reports = capture([*native, *paths])
    if [Path(v["target"]) for v in reports] != paths:
        raise ValueError("target ordering")
    for v in reports:
        p = Path(v["target"])
        if (
            v["providerFailures"]
            or not v["providers"]
            or not all(q["completed"] for q in v["providers"])
        ):
            raise ValueError(p)
        if any(
            Path(f["path"]) != p or f["columnUnit"] != "byte" for f in v["findings"]
        ):
            raise ValueError(p)
        got = [
            (
                f["rule"],
                f["severity"],
                f["message"],
                f["line"],
                f["column"],
                f["endLine"],
                f["endColumn"],
            )
            for f in v["findings"]
        ]
        if sorted(got) == sorted(bypath[p]):
            matched.append(p)
            issue_count += len(got)
        else:
            gaps[str(p.relative_to(root))] = {"native": got, "ruff": bypath[p]}
    (out / "stdlib-lint-parity.json").write_text(
        json.dumps(
            {
                "total": len(paths),
                "matched": len(matched),
                "matched_findings": issue_count,
                "mismatches": gaps,
            },
            indent=2,
        )
        + "\n"
    )
    print("matched", len(matched), "/", len(paths), "; findings", issue_count)
    rng = random.Random(281)
    settings = {
        "native": (native, {}),
        "native-p2gc200": (native, {"GOMAXPROCS": "2", "GOGC": "200"}),
        "ruff": (official, {}),
        "ruff-one": (official, {"RAYON_NUM_THREADS": "1"}),
    }
    with (out / "stdlib-lint.csv").open("w") as f:
        w = csv.writer(f, lineterminator="\n")
        w.writerow(
            [
                "case",
                "variant",
                "round",
                "peak_rss_mib",
                "cpu_ms",
                "wall_ms",
                "stdout_bytes",
            ]
        )
        oracles = {}
        for i in range(-1, 9):
            keys = list(settings)
            rng.shuffle(keys)
            for name in keys:
                argv, env = settings[name]
                actual, row = invoke([*argv, *matched], os.environ | env)
                key = "native" if name.startswith("native") else "ruff"
                if (
                    actual[0] != int(bool(issue_count))
                    or actual[2]
                    or actual != oracles.setdefault(key, actual)
                ):
                    raise ValueError((name, i))
                if i >= 0:
                    w.writerow(["stdlib-lint", name, i, *row, len(actual[1])])
            f.flush()


if __name__ == "__main__":
    main()
