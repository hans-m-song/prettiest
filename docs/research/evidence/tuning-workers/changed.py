"""Exercise actual changes on matched, intentionally edited standard library sources."""

import hashlib
import json
import re
import subprocess
import sys
from pathlib import Path

from stdlib import measure_sets


def main():
    candidate, workers, ruff, scratch, output = map(Path, sys.argv[1:])
    manifest = json.loads((output / "stdlib-manifest.json").read_text())
    files = []
    records = []
    for r in manifest["files"]:
        if not r["normalized_matches"]:
            continue
        original = (scratch / "normalized" / r["path"]).read_bytes()
        assert hashlib.sha256(original).hexdigest() == r["output_sha256"]
        edited, count = re.subn(
            rb"(?m)^( *[A-Za-z_]\w*) = (?=[^=\n ])", rb"\1=", original, count=1
        )
        if not count:
            continue
        p = scratch / "changed" / r["path"]
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_bytes(edited)
        a = subprocess.run([candidate, "format", p], capture_output=True, check=False)
        b = subprocess.run(
            [ruff, "format", "--isolated", "--no-cache", "--stdin-filename", p, "-"],
            input=edited,
            capture_output=True,
            check=True,
        )
        match = (
            a.returncode == 1
            and a.stdout == original == b.stdout
            and not (a.stderr or b.stderr)
        )
        records.append(
            {
                "path": r["path"],
                "bytes": len(edited),
                "both_restore_original": match,
                "edited_sha256": hashlib.sha256(edited).hexdigest(),
            }
        )
        if match:
            files.append((p, True))
    (output / "changed-manifest.json").write_text(json.dumps(records, indent=2) + "\n")
    measure_sets(candidate, workers, ruff, output / "changed.csv", [("changed", files)])


if __name__ == "__main__":
    main()
