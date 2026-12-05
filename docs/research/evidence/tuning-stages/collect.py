"""Collect stage durations from instrumented CLIs; verify all visible output."""

import csv
import json
import subprocess
import sys
from pathlib import Path

stage, scratch, manifest, output = map(Path, sys.argv[1:])
m = json.loads(manifest.read_text())
py = [Path(m["source_root"]) / p for p in m["exact_output_match_files"]]
swift = []
for i in range(54):
    p = scratch / f"property{i:02}.swift"
    p.write_text(f"let port{i:02}: Int = {443 + i}\n")
    swift.append(p)
with output.open("w") as f:
    w = csv.writer(f, lineterminator="\n")
    w.writerow(
        [
            "language",
            "round",
            "file",
            "grammar_ns",
            "setup_ns",
            "parse_ns",
            "diagnostics_or_swift_edits_ns",
            "python_print_ns",
        ]
    )
    for i in range(9):
        for lang, files in (("swift", swift), ("python", py)):
            r = subprocess.run(
                [stage, "format", *files], capture_output=True, check=True
            )
            if r.stdout:
                raise ValueError("unexpected format report")
            rows = []
            lines = r.stderr.decode().splitlines()
            for line in lines:
                tag, *vals = line.split()
                if tag == "stages" and len(vals) == 4:
                    rows.append(list(map(int, vals)))
                elif tag == "print" and len(vals) == 1:
                    rows[-1].append(int(vals[0]))
                else:
                    raise ValueError(line)
            if len(rows) != len(files):
                raise ValueError(len(rows))
            for p, row in zip(files, rows, strict=True):
                if len(row) != (5 if lang == "python" else 4):
                    raise ValueError(row)
                w.writerow([lang, i, p.name, *row, *([""] if lang == "swift" else [])])
