"""Compare two built Prettiest binaries on the earlier study's Python corpora."""

import csv
import json
import random
import sys
from pathlib import Path

evidence = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(evidence / "tuning-workers"))
from sweep import invoke


def main():
    before, candidate, changed_root = map(Path, sys.argv[1:])
    manifest = json.loads((evidence / "tuning-workers/stdlib-manifest.json").read_text())
    originals = [Path(manifest["root"]) / record["path"] for record in manifest["files"]]
    changed = json.loads((evidence / "tuning-workers/changed-manifest.json").read_text())
    matched = [changed_root / r["path"] for r in changed if r["both_restore_original"]]
    httpx = json.loads((evidence / "project-workers/httpx-workspace-results.json").read_text())
    clean = [Path(httpx["source_root"]) / path for path in httpx["exact_output_match_files"]]
    runs = [
        ("format-httpx", ["format"], clean, 0),
        ("format-cpython", ["format"], matched, 1),
        ("lint-cpython", ["lint", "--provider", "python-native", "--json"], originals, 1),
    ]
    rng = random.Random(29112026)
    writer = csv.writer(sys.stdout, lineterminator="\n")
    writer.writerow(["case", "files", "variant", "round", "rss_mib", "cpu_ms", "wall_ms"])
    for case, args, files, status in runs:
        oracle = None
        for sample in range(-1, 7):
            variants = [("before", before), ("candidate", candidate)]
            rng.shuffle(variants)
            for name, binary in variants:
                result, metrics = invoke([binary, *args, *files], None)
                if result[0] != status or (oracle is not None and result != oracle):
                    raise ValueError((case, name, sample, result[0]))
                oracle = result
                if sample >= 0:
                    writer.writerow([case, len(files), name, sample, *metrics])


if __name__ == "__main__":
    main()
