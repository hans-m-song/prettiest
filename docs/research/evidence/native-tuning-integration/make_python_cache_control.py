#!/usr/bin/env python3
"""Create a Go build overlay that disables Python cache retention."""

import argparse
import json
import pathlib


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--root", type=pathlib.Path, required=True)
    parser.add_argument("--output", type=pathlib.Path, required=True)
    arguments = parser.parse_args()

    source_path = (arguments.root / "internal/lsp/jobs.go").resolve()
    source = source_path.read_text()
    marker = 'c.task.language == "python"'
    if source.count(marker) != 2:
        raise RuntimeError("expected two Python retention call sites in internal/lsp/jobs.go")

    arguments.output.mkdir(parents=True, exist_ok=True)
    replacement_path = arguments.output / "jobs-without-python-cache.go"
    replacement_path.write_text(source.replace(marker, "false"))
    overlay_path = arguments.output / "overlay.json"
    overlay_path.write_text(
        json.dumps({"Replace": {str(source_path): str(replacement_path)}})
    )
    print(overlay_path)


if __name__ == "__main__":
    main()
