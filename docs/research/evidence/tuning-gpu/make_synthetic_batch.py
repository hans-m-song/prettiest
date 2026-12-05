#!/usr/bin/env python3
"""Repeat real lockfile bytes to make a reproducible synthetic scale input."""

import argparse
import hashlib
import json
from pathlib import Path


def sha256(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--size", type=int, default=32 * 1024 * 1024)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("sources", nargs="+", type=Path)
    args = parser.parse_args()
    if args.size < 1:
        parser.error("--size must be positive")

    source_parts = []
    source_metadata = []
    for path in args.sources:
        data = path.read_bytes()
        source_parts.append(data)
        source_metadata.append({"path": str(path), "bytes": len(data), "sha256": sha256(data)})
    source = b"".join(source_parts)
    if not source:
        parser.error("source inputs must not be empty")

    repeats = (args.size + len(source) - 1) // len(source)
    result = (source * repeats)[: args.size]
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_bytes(result)
    print(
        json.dumps(
            {
                "label": "synthetic repeated lockfile batch",
                "output": str(args.output),
                "output_bytes": len(result),
                "output_sha256": sha256(result),
                "source_bytes_per_cycle": len(source),
                "source_cycle_count": repeats,
                "sources": source_metadata,
                "separators_inserted": False,
            },
            indent=2,
        )
    )


if __name__ == "__main__":
    main()
