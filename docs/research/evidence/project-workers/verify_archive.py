#!/usr/bin/env python3
"""Verify the HTTPX source files in a checkout against its codeload archive."""

from __future__ import annotations

import argparse
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import tarfile


def digest(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--root", type=Path, required=True)
    parser.add_argument("--archive", type=Path, required=True)
    args = parser.parse_args()
    root = args.root.resolve()

    local: dict[str, bytes] = {}
    for top in ("httpx", "tests"):
        base = root / top
        for directory, names, files in os.walk(base):
            names.sort()
            for filename in sorted(files):
                path = Path(directory) / filename
                if path.suffix.lower() not in {".py", ".pyi"}:
                    continue
                local[path.relative_to(root).as_posix()] = path.read_bytes()

    archive_files: dict[str, bytes] = {}
    with tarfile.open(args.archive, "r:gz") as archive:
        for member in archive.getmembers():
            path = PurePosixPath(member.name)
            if not member.isfile() or path.suffix.lower() not in {".py", ".pyi"}:
                continue
            relative = PurePosixPath(*path.parts[1:])
            if not relative.parts or relative.parts[0] not in {"httpx", "tests"}:
                continue
            stream = archive.extractfile(member)
            if stream is None:
                raise RuntimeError(f"cannot read archive member {member.name}")
            archive_files[relative.as_posix()] = stream.read()

    local_paths = set(local)
    archive_paths = set(archive_files)
    missing_local = sorted(archive_paths - local_paths)
    extra_local = sorted(local_paths - archive_paths)
    content_mismatches = sorted(
        path for path in local_paths & archive_paths if digest(local[path]) != digest(archive_files[path])
    )
    manifest = hashlib.sha256()
    for path in sorted(archive_files):
        data = archive_files[path]
        manifest.update(f"{path}\0{len(data)}\0{digest(data)}\n".encode())

    report = {
        "archive": str(args.archive.resolve()),
        "archive_sha256": digest(args.archive.read_bytes()),
        "local_source_file_count": len(local),
        "archive_source_file_count": len(archive_files),
        "archive_source_bytes": sum(map(len, archive_files.values())),
        "ordered_input_manifest_sha256": manifest.hexdigest(),
        "missing_local_files": missing_local,
        "extra_local_files": extra_local,
        "content_mismatches": content_mismatches,
        "exact_match": not missing_local and not extra_local and not content_mismatches,
    }
    print(json.dumps(report, indent=2))
    if not report["exact_match"]:
        raise SystemExit(1)


if __name__ == "__main__":
    main()
