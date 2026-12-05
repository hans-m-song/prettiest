"""Reproduce the early JSON baseline; stores artifacts in the scratch folder.

Uses an integrity-pinned npm release without npm/config/install scripts. Run from
the repository with the documented Go cache variables. No network is needed
after the verified reference archive has been retained in the scratch folder.
The Go toolchain also uses its configured build cache and temporary directory.
"""

import argparse
import base64
import hashlib
import io
import json
import re
import statistics
import subprocess
import tarfile
import time
import urllib.request
from pathlib import Path

VERSION = "3.10.1"
INTEGRITY = "70vp3ZUYoPlFbF9uiTdXHUUCGEIp7d4+6p+8DYbkm2jP7x/3i/paXVF6dopSI3zd/CEitrZN1rc4i85xWmmXlg=="
ROOT = Path(__file__).resolve().parents[3]
HERE = Path(__file__).resolve().parent


def execute(args, *, data=None, directory=None, accepted=(0,)):
    result = subprocess.run(
        args, input=data, cwd=directory, capture_output=True, check=False, timeout=60
    )
    if result.returncode not in accepted:
        result.check_returncode()
    return result


def row(index):
    return {
        "id": index,
        "active": index % 2 == 0,
        "name": f"record {index}",
        "values": [index, index + 1, index + 2],
        "nested": {"a": 1, "b": "text"},
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output-dir", type=Path, required=True)
    args = parser.parse_args()
    directory = args.output_dir.resolve()
    directory.mkdir(parents=True, exist_ok=True)
    archive_path = directory / f"prettier-{VERSION}.tgz"
    if not archive_path.exists():
        url = f"https://registry.npmjs.org/prettier/-/prettier-{VERSION}.tgz"
        archive_path.write_bytes(urllib.request.urlopen(url, timeout=30).read())
    archive = archive_path.read_bytes()
    if base64.b64encode(hashlib.sha512(archive).digest()).decode() != INTEGRITY:
        raise SystemExit("reference archive failed pinned integrity check")
    reference = directory / "reference"
    with tarfile.open(fileobj=io.BytesIO(archive), mode="r:gz") as tar:
        tar.extractall(reference, filter="data")

    cases = {
        "tiny": {"a": 1, "b": [2, 3]},
        "records": [row(i) for i in range(256)],
        "numeric": list(range(5000)),
        "unicode": [{"label": "e\u0301界👩‍💻" * 8, "id": i} for i in range(64)],
    }
    commands = {
        "prettiest": [str(ROOT / "bin/prettiest"), "format", "--language", "json"],
        "prettier": [
            "node", str(reference / "package/bin/prettier.cjs"),
            "--parser", "json", "--no-config", "--no-editorconfig",
            "--ignore-path", "/dev/null",
        ],
    }
    fixtures = []
    cli = []
    for name, value in cases.items():
        data = json.dumps(value, ensure_ascii=False, separators=(",", ":")).encode()
        (directory / f"{name}.json").write_bytes(data)
        outputs = {}
        for tool, command in commands.items():
            # Current report-only formatting exits 1 when output changes.
            # Retained pre-migration binaries exit 0 for the same operation.
            accepted = (0, 1) if tool == "prettiest" else (0,)
            result = execute(command, data=data, directory=directory, accepted=accepted)
            outputs[tool] = result.stdout
            (directory / f"{name}.{tool}.out").write_bytes(result.stdout)
            # Five launches: warmed filesystem cache, fresh process each time.
            wall = []
            for _ in range(5):
                start = time.perf_counter()
                execute(command, data=data, directory=directory, accepted=accepted)
                wall.append((time.perf_counter() - start) * 1000)
            memory = execute(["/usr/bin/time", "-l", *command], data=data, directory=directory, accepted=accepted)
            rss = re.search(rb"(\d+)\s+maximum resident set size", memory.stderr)
            if rss is None:
                raise SystemExit("expected macOS time -l maximum RSS output")
            cli.append({
                "fixture": name, "tool": tool, "wall_ms": wall,
                "median_wall_ms": statistics.median(wall),
                "peak_rss_bytes": int(rss.group(1)),
            })
        fixtures.append({
            "name": name, "bytes": len(data),
            "sha256": hashlib.sha256(data).hexdigest(),
            "same_output": outputs["prettiest"] == outputs["prettier"],
            "output_sha256": {k: hashlib.sha256(v).hexdigest() for k, v in outputs.items()},
        })
    (directory / "fixtures.json").write_text(json.dumps(fixtures, indent=2) + "\n")
    node = execute([
        "node", str(HERE / "baseline-node.mjs"),
        str(reference / "package/index.mjs"), str(directory),
    ])
    bench = execute([
        "go", "test", "./internal/format", "-run", "^$",
        "-bench", "BenchmarkJSONEngine", "-benchmem", "-benchtime=500ms", "-count=3",
    ], directory=ROOT).stdout.decode()
    report = {
        "policy_version": "json-1",
        "reference": {
            "version": VERSION, "npm_git_head": "bd676aae6a3805672a21d02198e5d17c9cb1a97b",
            "integrity": "sha512-" + INTEGRITY,
            "source_design_pin": "deda65fd47c285b974e2a4397f26a33cfc1746b8",
        },
        "node": execute(["node", "--version"]).stdout.decode().strip(),
        "go": execute(["go", "version"]).stdout.decode().strip(),
        "binary_sha256": hashlib.sha256((ROOT / "bin/prettiest").read_bytes()).hexdigest(),
        "fixtures": fixtures, "cli": cli,
        "prettier_api": json.loads(node.stdout), "go_benchmark_raw": bench,
    }
    (directory / "report.json").write_text(json.dumps(report, indent=2) + "\n")
    print(directory / "report.json")


if __name__ == "__main__":
    main()
