#!/usr/bin/env python3
"""Bounded smoke-duration probe of the exact benchmark Prettiest binary."""

from __future__ import annotations

import hashlib
import json
import subprocess
import sys
import time
from pathlib import Path


root = Path(__file__).resolve().parents[4]
binary = root / "bin/resource-spikes/prettiest"
large = Path(
    "/Volumes/Data/tmp/prettiest-swift-load-20261129/gotreesitter/grammars/testdata/swift_corpus/swift-algorithms_Chunked.swift"
)
cases = [
    (
        "swift-small",
        root / "internal/format/testdata/upstream/swift.input",
        root / "internal/format/testdata/upstream/swift.expected",
    ),
    ("swift-large", large, None),
]
results = []
for name, source, expected in cases:
    argv = [str(binary), "format", "--language", "swift", str(source)]
    started = time.perf_counter_ns()
    try:
        process = subprocess.run(
            argv,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            timeout=5,
            check=False,
        )
        elapsed = time.perf_counter_ns() - started
        results.append(
            {
                "name": name,
                "argv": argv,
                "source_bytes": source.stat().st_size,
                "source_sha256": hashlib.sha256(source.read_bytes()).hexdigest(),
                "status": process.returncode,
                "elapsed_ms": elapsed / 1_000_000,
                "stdout_bytes": len(process.stdout),
                "stdout_sha256": hashlib.sha256(process.stdout).hexdigest(),
                "stderr_bytes": len(process.stderr),
                "matches_expected": None
                if expected is None
                else process.stdout == expected.read_bytes(),
            }
        )
    except subprocess.TimeoutExpired as error:
        elapsed = time.perf_counter_ns() - started
        results.append(
            {
                "name": name,
                "argv": argv,
                "source_bytes": source.stat().st_size,
                "source_sha256": hashlib.sha256(source.read_bytes()).hexdigest(),
                "timed_out_after_ms": elapsed / 1_000_000,
                "stdout_bytes_captured": len(error.stdout or b""),
                "stderr_bytes_captured": len(error.stderr or b""),
            }
        )

print(json.dumps(results, indent=2))
