"""Build standalone scratch scanner variants using Go overlays; requires Darwin/arm64."""

import argparse
import json
import subprocess
from pathlib import Path


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("scratch", type=Path)
    args = parser.parse_args()
    base = Path("internal/format/jsonstream/scanner.go").resolve()
    tags = next(
        line.split(": ", 1)[1]
        for line in Path(".github/workflows/golangci-lint.yml").read_text().splitlines()
        if line.startswith("      GRAMMAR_TAGS: ")
    )
    scratch = args.scratch.resolve()
    for algorithm in ("dual", "fused"):
        for window in (16, 32, 64, 128, 256):
            name = f"{algorithm}-{window}"
            source = scratch / (name + ".go")
            source.write_bytes(base.read_bytes())
            with Path(
                "docs/research/evidence/resource-spikes/stream-search.patch"
            ).open("rb") as patch:
                subprocess.run(
                    ["patch", source],
                    stdin=patch,
                    stdout=subprocess.DEVNULL,
                    check=True,
                )
            s = source.read_text().replace(
                "span := min(s.reader", f"span := min({window}, s.reader"
            )
            replacements = {str(base): str(source)}
            if algorithm == "fused":
                s = s.replace('\n\t"bytes"', "")
                start = s.index("if close := bytes.IndexByte")
                end = s.index("n, err := s.reader.Discard", start)
                s = (
                    s[:start]
                    + "chunk = chunk[:ordinaryPrefix(chunk)]\n\t\t\t"
                    + s[end:]
                )
                s += "\n//go:noescape\nfunc ordinaryPrefix(data []byte) int\n"
                replacements[str(base.with_name("special_arm64.s"))] = str(
                    Path(__file__).with_name("special_arm64.s.in").resolve()
                )
            source.write_text(s)
            overlay = scratch / (name + ".json")
            overlay.write_text(json.dumps({"Replace": replacements}))
            subprocess.run(
                [
                    "go",
                    "build",
                    "-trimpath",
                    "-pgo=off",
                    "-tags=" + tags,
                    "-overlay=" + str(overlay),
                    "-o",
                    scratch / name,
                    "./cmd/prettiest",
                ],
                check=True,
            )


if __name__ == "__main__":
    main()
