#!/usr/bin/env python3
"""Build a reproducible macOS arm64 CLI/LSP candidate package.

Usage:
    python3 scripts/package-candidate.py --guide PATH [--output-dir DIR] [--replace]

The output is one atomically installed ``prettiest-darwin-arm64`` directory.
It contains the binary, source/build manifest, verification guide, license
notices, deterministic tar.gz archive, inner payload checksums and SHA256SUMS.
The default output
directory is ``bin`` at the repository root. Existing output is preserved
unless ``--replace`` names a previous package created by this script.
"""

from __future__ import annotations

import argparse
import gzip
import hashlib
import json
import os
import platform
import re
import shutil
import stat
import subprocess
import sys
import tarfile
import tempfile
from collections.abc import Iterable
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
PACKAGE_DIRNAME = "prettiest-darwin-arm64"
ARCHIVE_NAME = f"{PACKAGE_DIRNAME}.tar.gz"
CHECKSUMS_NAME = "SHA256SUMS"
PAYLOAD_CHECKSUMS_NAME = "PAYLOAD-SHA256SUMS"
MANIFEST_NAME = "MANIFEST.json"
PACKAGER_ID = "prettiest/package-candidate.py"
MANIFEST_VERSION = 1
TARGET = {"goos": "darwin", "goarch": "arm64", "cgoEnabled": False}
GRAMMAR_BUILD_TAGS = "-tags=grammar_subset,grammar_subset_css,grammar_subset_go,grammar_subset_html,grammar_subset_javascript,grammar_subset_swift,grammar_subset_python,grammar_subset_typescript,grammar_subset_yaml"
GO_BUILD_ENV = {
    "CGO_ENABLED": "0", "GOOS": "darwin", "GOARCH": "arm64",
    "GOPROXY": "off", "GOSUMDB": "off", "GOTOOLCHAIN": "local",
    "GOENV": "off", "GOWORK": "off", "GOFLAGS": "",
    "GOEXPERIMENT": "", "GOCACHEPROG": "", "GO111MODULE": "on",
    "GOARM64": "v8.0",
}
SOURCE_ROOT_FILES = (".gitignore", "LICENSE", "go.mod")
OPTIONAL_SOURCE_ROOT_FILES = ("go.sum",)
SOURCE_DIRS = ("cmd", "internal", "grammars", "third_party", "scripts")
PROTECTED_COMPONENTS = {
    ".aws",
    ".config",
    ".gcp",
    ".git",
    ".agents",
    ".codex",
    ".oci",
    ".ssh",
    "secrets.yaml",
}

# Keep this list explicit so new vendored material cannot silently ship without
# its notice being reviewed and added here.
THIRD_PARTY_LICENSES = (
    "third_party/NOTICES.md",
    "third_party/go-cmp/LICENSE",
    "third_party/go-cty/LICENSE",
    "third_party/go-versions/LICENSE",
    "third_party/go-textseg/LICENSE",
    "third_party/goldmark/LICENSE",
    "third_party/go-toml/LICENSE",
    "third_party/go-wordwrap/LICENSE.md",
    "third_party/gotreesitter/LICENSE",
    "third_party/hashicorp-hcl/LICENSE",
    "third_party/levenshtein/LICENSE",
    "third_party/levenshtein/NOTICE",
    "third_party/prettier/LICENSE",
    "third_party/regex-syntax/LICENSE-APACHE",
    "third_party/regex-syntax/LICENSE-MIT",
    "third_party/tree-sitter-javascript/LICENSE",
    "third_party/tree-sitter-typescript/LICENSE",
    "third_party/tree-sitter-yaml/LICENSE",
    "third_party/tree-sitter-json/LICENSE",
    "third_party/tree-sitter-html/LICENSE",
    "third_party/tree-sitter-go/LICENSE",
    "third_party/tree-sitter-swift/LICENSE",
    "third_party/tree-sitter-css/LICENSE",
    "third_party/tree-sitter-python/LICENSE",
    "third_party/tree-sitter/LICENSE",
    "third_party/width/Go-LICENSE",
    "third_party/width/Unicode-LICENSE",
    "third_party/width/east-asian-LICENSE",
    "third_party/width/emoji-regex-LICENSE",
    "third_party/width/narrow-emojis-LICENSE",
    "third_party/x-text/LICENSE",
    "third_party/x-text/PATENTS",
)


class PackageError(Exception):
    """An expected validation, build, or packaging failure."""


def is_within(path: Path, parent: Path) -> bool:
    try:
        path.relative_to(parent)
        return True
    except ValueError:
        return False


def has_protected_component(path: Path) -> bool:
    for component in path.parts:
        lowered = component.lower()
        if lowered in PROTECTED_COMPONENTS or lowered.startswith(".env"):
            return True
    return False


def path_exists(path: Path) -> bool:
    return os.path.lexists(path)


def resolve_output_dir(value: str | None) -> Path:
    requested = ROOT / "bin" if value is None else Path(value)
    if not requested.is_absolute():
        requested = Path.cwd() / requested
    try:
        resolved = requested.resolve(strict=False)
    except (OSError, RuntimeError) as exc:
        raise PackageError(f"cannot resolve output directory: {exc}") from exc

    if has_protected_component(resolved):
        raise PackageError("output directory cannot be inside a protected path")
    if resolved == ROOT or is_within(ROOT, resolved):
        raise PackageError(
            "output directory cannot be the repository root or one of its parents"
        )
    if is_within(resolved, ROOT):
        relative = resolved.relative_to(ROOT)
        if relative.parts[0] in {".git", ".agents", *SOURCE_DIRS}:
            raise PackageError("output directory cannot overlap Git metadata or packaged source inputs")

    if path_exists(requested) and requested.is_symlink():
        raise PackageError("output directory cannot be a symbolic link")
    if path_exists(resolved) and not resolved.is_dir():
        raise PackageError("output path exists and is not a directory")
    return resolved


def resolve_guide(value: str, output_dir: Path) -> bytes:
    requested = Path(value)
    if not requested.is_absolute():
        requested = Path.cwd() / requested
    if path_exists(requested) and requested.is_symlink():
        raise PackageError("verification guide cannot be a symbolic link")
    try:
        resolved = requested.resolve(strict=True)
    except (OSError, RuntimeError) as exc:
        raise PackageError(f"cannot resolve verification guide: {exc}") from exc
    if has_protected_component(resolved):
        raise PackageError("verification guide cannot be inside a protected path")
    if is_within(resolved, output_dir):
        raise PackageError("verification guide cannot be inside the output directory")
    try:
        mode = resolved.stat().st_mode
        if not stat.S_ISREG(mode):
            raise PackageError("verification guide must be a regular file")
        contents = resolved.read_bytes()
        contents.decode("utf-8")
    except (OSError, UnicodeDecodeError) as exc:
        raise PackageError(f"cannot read UTF-8 verification guide: {exc}") from exc
    return contents


def resolve_helper(value: str | None, output_dir: Path) -> bytes | None:
    if value is None:
        return None
    requested = Path(value)
    if not requested.is_absolute():
        requested = Path.cwd() / requested
    if path_exists(requested) and requested.is_symlink():
        raise PackageError("verification helper cannot be a symbolic link")
    try:
        resolved = requested.resolve(strict=True)
    except (OSError, RuntimeError) as exc:
        raise PackageError(f"cannot resolve verification helper: {exc}") from exc
    if has_protected_component(resolved):
        raise PackageError("verification helper cannot be inside a protected path")
    if is_within(resolved, output_dir):
        raise PackageError("verification helper cannot be inside the output directory")
    try:
        if not stat.S_ISREG(resolved.stat().st_mode):
            raise PackageError("verification helper must be a regular file")
        contents = resolved.read_bytes()
        contents.decode("utf-8")
    except (OSError, UnicodeDecodeError) as exc:
        raise PackageError(f"cannot read UTF-8 verification helper: {exc}") from exc
    return contents


def lstat_regular(path: Path) -> bool:
    try:
        return stat.S_ISREG(path.lstat().st_mode)
    except FileNotFoundError:
        return False


def walk_inputs(root: Path):
    # os.walk otherwise silently omits unreadable directories. A partial walk
    # cannot establish the source digest or the contents of a release archive.
    def on_error(error: OSError) -> None:
        raise PackageError(f"cannot enumerate package inputs: {error}") from error

    return os.walk(root, onerror=on_error, followlinks=False)


def source_files() -> list[tuple[str, Path]]:
    files: list[tuple[str, Path]] = []
    for relative in SOURCE_ROOT_FILES:
        path = ROOT / relative
        if not lstat_regular(path):
            raise PackageError(f"required source input is missing or not a regular file: {relative}")
        files.append((relative, path))

    for relative in OPTIONAL_SOURCE_ROOT_FILES:
        path = ROOT / relative
        if path_exists(path):
            if not lstat_regular(path):
                raise PackageError(f"optional source input is not a regular file: {relative}")
            files.append((relative, path))

    for relative_dir in SOURCE_DIRS:
        directory = ROOT / relative_dir
        if not directory.is_dir() or directory.is_symlink():
            raise PackageError(
                f"required source directory is missing or not a directory: {relative_dir}"
            )
        for current, directories, names in walk_inputs(directory):
            current_path = Path(current)
            if any(has_protected_component(Path(name)) for name in (*directories, *names)):
                raise PackageError(
                    "source inputs contain a protected path; refusing to package"
                )
            if any((current_path / name).is_symlink() for name in (*directories, *names)):
                raise PackageError("source input symlinks are unsupported; no input may be silently omitted")
            directories[:] = sorted(directories)
            for name in sorted(names):
                path = current_path / name
                if not lstat_regular(path):
                    raise PackageError("source inputs must be regular files")
                files.append((path.relative_to(ROOT).as_posix(), path))

    files.sort(key=lambda item: item[0])
    return files


def hash_source_inputs() -> tuple[str, list[dict[str, str]]]:
    overall = hashlib.sha256()
    records: list[dict[str, str]] = []
    for relative, path in source_files():
        encoded_path = relative.encode("utf-8")
        overall.update(encoded_path)
        overall.update(b"\0")
        per_file = hashlib.sha256()
        with path.open("rb") as source:
            while True:
                chunk = source.read(1024 * 1024)
                if not chunk:
                    break
                per_file.update(chunk)
                overall.update(chunk)
        overall.update(b"\0")
        records.append({"path": relative, "sha256": per_file.hexdigest()})
    return overall.hexdigest(), records


def require_toolchain() -> tuple[str, str]:
    if not lstat_regular(ROOT / "go.mod"):
        raise PackageError("go.mod is missing or not a regular file")
    module = (ROOT / "go.mod").read_text(encoding="utf-8")
    match = re.search(r"(?m)^[ \t]*toolchain[ \t]+(go\S+)[ \t]*$", module)
    if match is None:
        raise PackageError("go.mod must pin a Go toolchain with a toolchain directive")
    required = match.group(1)

    host_os = platform.system()
    host_arch = platform.machine().lower()
    if host_os != "Darwin" or host_arch not in {"arm64", "aarch64"}:
        raise PackageError(
            f"unsupported host {host_os}/{host_arch}; packaging requires Darwin arm64"
        )

    result = subprocess.run(
        go_command("version"),
        cwd=ROOT,
        check=False,
        capture_output=True,
        text=True,
    )
    if result.returncode != 0:
        raise PackageError(f"cannot identify Go toolchain: {result.stderr.strip()}")
    output = result.stdout.strip()
    version_match = re.match(r"go version (go\S+)\s+", output)
    if version_match is None:
        raise PackageError(f"unrecognized Go version output: {output}")
    version = version_match.group(1)
    if version != required:
        raise PackageError(f"unsupported Go toolchain {version}; go.mod requires {required}")
    return required, output


def git_metadata() -> dict[str, str | bool]:
    clt_git = Path("/Library/Developer/CommandLineTools/usr/bin/git")
    git = str(clt_git) if clt_git.is_file() and os.access(clt_git, os.X_OK) else "git"
    head = subprocess.run(
        [git, "rev-parse", "--verify", "HEAD"],
        cwd=ROOT,
        check=False,
        capture_output=True,
        text=True,
    )
    if head.returncode != 0:
        raise PackageError(f"cannot read Git HEAD: {head.stderr.strip()}")
    status = subprocess.run(
        [git, "status", "--porcelain", "--untracked-files=all", "--", "."],
        cwd=ROOT,
        check=False,
        capture_output=True,
        text=True,
    )
    if status.returncode != 0:
        raise PackageError(f"cannot read Git dirty state: {status.stderr.strip()}")
    return {"head": head.stdout.strip(), "dirty": bool(status.stdout)}


def sha256_file(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as source:
        while True:
            chunk = source.read(1024 * 1024)
            if not chunk:
                break
            digest.update(chunk)
    return digest.hexdigest()


def license_sources() -> list[str]:
    root = ROOT / "third_party"
    candidates: set[str] = set()
    for current, directories, names in walk_inputs(root):
        current_path = Path(current)
        directories[:] = sorted(
            name for name in directories if not (current_path / name).is_symlink()
        )
        for name in names:
            lowered = name.lower()
            if any(marker in lowered for marker in ("license", "notice", "copying", "patents")):
                path = current_path / name
                if lstat_regular(path):
                    candidates.add(path.relative_to(ROOT).as_posix())

    allowed = set(THIRD_PARTY_LICENSES)
    missing = sorted(allowed - candidates)
    unlisted = sorted(candidates - allowed)
    if missing or unlisted:
        details: list[str] = []
        if missing:
            details.append("missing whitelisted notices: " + ", ".join(missing))
        if unlisted:
            details.append("unlisted license-like files: " + ", ".join(unlisted))
        raise PackageError("; ".join(details))
    return sorted(allowed)


def copy_payload(
    stage: Path,
    guide: bytes,
    helper: bytes | None,
    license_paths: Iterable[str],
) -> None:
    (stage / "VERIFICATION.md").write_bytes(guide)
    (stage / "VERIFICATION.md").chmod(0o644)
    if helper is not None:
        (stage / "lsp-session.py").write_bytes(helper)
        (stage / "lsp-session.py").chmod(0o644)

    root_license = ROOT / "LICENSE"
    if not lstat_regular(root_license):
        raise PackageError("root LICENSE is missing or not a regular file")
    shutil.copyfile(root_license, stage / "LICENSE")
    (stage / "LICENSE").chmod(0o644)

    for relative in license_paths:
        source = ROOT / relative
        if not lstat_regular(source):
            raise PackageError(f"license or notice is missing or not a regular file: {relative}")
        destination = stage / "licenses" / relative
        destination.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(source, destination)
        destination.chmod(0o644)


def build_binary(stage: Path) -> None:
    binary = stage / "prettiest"
    command = go_command(
        "build",
        GRAMMAR_BUILD_TAGS,
        "-trimpath",
        "-buildvcs=false",
        "-o",
        str(binary),
        "./cmd/prettiest",
    )
    result = subprocess.run(command, cwd=ROOT, check=False, capture_output=True, text=True)
    if result.returncode != 0:
        output = "\n".join(
            part.strip() for part in (result.stdout, result.stderr) if part.strip()
        )
        raise PackageError(f"Go build failed (exit {result.returncode}):\n{output}")
    if not lstat_regular(binary):
        raise PackageError("Go build completed without producing a regular binary")
    binary.chmod(0o755)


def go_command(*arguments: str) -> list[str]:
    # Override build-affecting settings without reading their inherited values
    # or Go's persisted user configuration. Cache/temp locations may be supplied
    # by the caller and do not change the generated target or source selection.
    return ["/usr/bin/env", "-u", "GOROOT", *[f"{key}={value}" for key, value in GO_BUILD_ENV.items()], "go", *arguments]


def write_manifest(
    stage: Path,
    source_sha256: str,
    source_records: list[dict[str, str]],
    go_toolchain: str,
    go_version_output: str,
    git: dict[str, str | bool],
    license_paths: list[str],
) -> None:
    manifest = {
        "artifact": PACKAGE_DIRNAME,
        "binary": {"path": "prettiest", "sha256": sha256_file(stage / "prettiest")},
        "build": {
            "command": [
                "go",
                "build",
                GRAMMAR_BUILD_TAGS,
                "-trimpath",
                "-buildvcs=false",
                "-o",
                "<package>/prettiest",
                "./cmd/prettiest",
            ],
            "environment": GO_BUILD_ENV,
            "unsetEnvironment": ["GOROOT"],
            "target": TARGET,
        },
        "git": git,
        "go": {"toolchain": go_toolchain, "version": go_version_output},
        "licenses": ["LICENSE", *[f"licenses/{path}" for path in license_paths]],
        "packager": {"id": PACKAGER_ID, "manifestVersion": MANIFEST_VERSION},
        "source": {
            "fileCount": len(source_records),
            "files": source_records,
            "sha256": source_sha256,
            "sha256Input": "sorted path UTF-8, NUL, file bytes, NUL for each regular source file",
        },
        "verificationGuide": "VERIFICATION.md",
    }
    helper_path = stage / "lsp-session.py"
    if helper_path.exists():
        manifest["verificationHelper"] = {
            "path": "lsp-session.py",
            "sha256": sha256_file(helper_path),
        }
    output = json.dumps(manifest, indent=2, sort_keys=True, ensure_ascii=False) + "\n"
    (stage / MANIFEST_NAME).write_text(output, encoding="utf-8", newline="\n")
    (stage / MANIFEST_NAME).chmod(0o644)


def payload_files(stage: Path) -> list[Path]:
    files: list[Path] = []
    for current, directories, names in walk_inputs(stage):
        current_path = Path(current)
        if any((current_path / name).is_symlink() for name in directories):
            raise PackageError("unexpected symbolic-link directory in package payload")
        for name in names:
            path = current_path / name
            relative = path.relative_to(stage).as_posix()
            if relative in {ARCHIVE_NAME, CHECKSUMS_NAME}:
                continue
            if not lstat_regular(path):
                raise PackageError(f"unexpected non-regular package entry: {path.relative_to(stage)}")
            files.append(path)
    return sorted(files, key=lambda path: path.relative_to(stage).as_posix())


def add_tar_file(archive: tarfile.TarFile, stage: Path, path: Path) -> None:
    relative = path.relative_to(stage).as_posix()
    info = tarfile.TarInfo(f"{PACKAGE_DIRNAME}/{relative}")
    info.uid = 0
    info.gid = 0
    info.uname = ""
    info.gname = ""
    info.mtime = 0
    info.mode = 0o755 if os.access(path, os.X_OK) else 0o644
    info.size = path.stat().st_size
    with path.open("rb") as source:
        archive.addfile(info, source)


def write_archive(stage: Path) -> None:
    archive_path = stage / ARCHIVE_NAME
    files = payload_files(stage)
    with (
        archive_path.open("wb") as raw,
        gzip.GzipFile(filename="", mode="wb", fileobj=raw, mtime=0) as compressed,
        tarfile.open(fileobj=compressed, mode="w", format=tarfile.PAX_FORMAT) as archive,
    ):
        directory = tarfile.TarInfo(PACKAGE_DIRNAME)
        directory.type = tarfile.DIRTYPE
        directory.uid = 0
        directory.gid = 0
        directory.uname = ""
        directory.gname = ""
        directory.mtime = 0
        directory.mode = 0o755
        archive.addfile(directory)
        for path in files:
            add_tar_file(archive, stage, path)
    archive_path.chmod(0o644)


def write_payload_checksums(stage: Path) -> None:
    entries = [
        (path.relative_to(stage).as_posix(), sha256_file(path))
        for path in payload_files(stage)
        if path != stage / PAYLOAD_CHECKSUMS_NAME
    ]
    contents = "".join(f"{digest}  {relative}\n" for relative, digest in entries)
    destination = stage / PAYLOAD_CHECKSUMS_NAME
    destination.write_text(contents, encoding="utf-8", newline="\n")
    destination.chmod(0o644)


def write_checksums(stage: Path) -> None:
    entries = [
        (path.relative_to(stage).as_posix(), sha256_file(path))
        for path in payload_files(stage)
    ]
    archive = stage / ARCHIVE_NAME
    entries.append((ARCHIVE_NAME, sha256_file(archive)))
    entries.sort(key=lambda entry: entry[0])
    contents = "".join(f"{digest}  {relative}\n" for relative, digest in entries)
    (stage / CHECKSUMS_NAME).write_text(contents, encoding="utf-8", newline="\n")
    (stage / CHECKSUMS_NAME).chmod(0o644)


def verify_owned_package(path: Path) -> None:
    if path.is_symlink() or not path.is_dir():
        raise PackageError("--replace only applies to a previous package directory")
    manifest_path = path / MANIFEST_NAME
    if not lstat_regular(manifest_path):
        raise PackageError("existing output has no package manifest; refusing to replace it")
    try:
        manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
    except (OSError, UnicodeDecodeError, json.JSONDecodeError) as exc:
        raise PackageError(
            f"existing output manifest is unreadable; refusing to replace it: {exc}"
        ) from exc
    if not isinstance(manifest, dict):
        raise PackageError("existing output manifest is invalid; refusing to replace it")
    packager = manifest.get("packager", {})
    if not isinstance(packager, dict):
        raise PackageError("existing output manifest is invalid; refusing to replace it")
    if (
        manifest.get("artifact") != PACKAGE_DIRNAME
        or packager.get("id") != PACKAGER_ID
        or packager.get("manifestVersion") != MANIFEST_VERSION
    ):
        raise PackageError("existing output is not owned by this packager; refusing to replace it")


def remove_owned_tree(path: Path) -> None:
    """Remove a previously verified package or this invocation's private stage."""
    if path.is_symlink():
        raise PackageError(f"refusing to remove symbolic link: {path}")
    if not path.is_dir():
        path.unlink(missing_ok=True)
        return
    for entry in path.iterdir():
        if entry.is_symlink():
            entry.unlink()
        elif entry.is_dir():
            remove_owned_tree(entry)
        else:
            entry.unlink()
    path.rmdir()


def install_package(stage: Path, final: Path, replace: bool) -> None:
    if path_exists(final):
        if not replace:
            raise PackageError(
                f"output already exists: {final} (pass --replace to replace this package)"
            )
        verify_owned_package(final)
        backup = final.with_name(f".{PACKAGE_DIRNAME}.backup-{stage.name}")
        if path_exists(backup):
            raise PackageError(f"backup path already exists; refusing to replace output: {backup}")
        os.replace(final, backup)
        try:
            os.replace(stage, final)
        except OSError as exc:
            if path_exists(final):
                raise PackageError(
                    f"package install failed ({exc}); previous package remains at {backup} "
                    "because another output appeared at the destination"
                ) from exc
            try:
                os.replace(backup, final)
            except OSError as restore_error:
                raise PackageError(
                    f"package install failed ({exc}); previous package remains at {backup} "
                    f"because restore also failed ({restore_error})"
                ) from restore_error
            raise PackageError(
                f"package install failed; previous package restored from {backup}: {exc}"
            ) from exc
        # A previously generated directory may now contain user-added notes.
        # Retain it intact rather than deleting everything based on a marker.
        print(f"Previous package retained at {backup}", file=sys.stderr)
        return

    try:
        os.replace(stage, final)
    except OSError as exc:
        raise PackageError(f"cannot install package at {final}: {exc}") from exc


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        description="Build the standalone prettiest macOS arm64 candidate."
    )
    parser.add_argument(
        "--guide", required=True, help="UTF-8 verification guide copied as VERIFICATION.md"
    )
    parser.add_argument("--helper", help="optional UTF-8 LSP manual client copied as lsp-session.py")
    parser.add_argument("--output-dir", help="output parent directory (default: repository bin/)")
    parser.add_argument(
        "--replace", action="store_true", help="replace a prior package created by this script"
    )
    return parser


def main(argv: list[str] | None = None) -> int:
    args = build_parser().parse_args(argv)
    stage: Path | None = None
    try:
        output_dir = resolve_output_dir(args.output_dir)
        guide = resolve_guide(args.guide, output_dir)
        helper = resolve_helper(args.helper, output_dir)
        final = output_dir / PACKAGE_DIRNAME
        if path_exists(final):
            if not args.replace:
                raise PackageError(
                    f"output already exists: {final} (pass --replace to replace this package)"
                )
            verify_owned_package(final)

        output_dir.mkdir(parents=True, exist_ok=True)
        if output_dir.is_symlink() or not output_dir.is_dir():
            raise PackageError("output directory must be a real directory")

        go_toolchain, go_version_output = require_toolchain()
        git = git_metadata()
        source_sha256, source_records = hash_source_inputs()
        license_paths = license_sources()

        stage = Path(tempfile.mkdtemp(prefix=f".{PACKAGE_DIRNAME}.stage-", dir=output_dir))
        build_binary(stage)
        copy_payload(stage, guide, helper, license_paths)
        write_manifest(
            stage,
            source_sha256,
            source_records,
            go_toolchain,
            go_version_output,
            git,
            license_paths,
        )

        source_after_build, records_after_build = hash_source_inputs()
        if source_after_build != source_sha256 or records_after_build != source_records:
            raise PackageError(
                "source inputs changed during the build; discard this candidate and retry"
            )

        write_payload_checksums(stage)
        write_archive(stage)
        write_checksums(stage)

        source_before_install, records_before_install = hash_source_inputs()
        if source_before_install != source_sha256 or records_before_install != source_records:
            raise PackageError(
                "source inputs changed during packaging; discard this candidate and retry"
            )
        current_head = git_metadata()["head"]
        if current_head != git["head"]:
            raise PackageError("Git HEAD changed during packaging; discard this candidate and retry")

        install_package(stage, final, args.replace)
        stage = None
        print(f"Packaged macOS arm64 candidate: {final}")
        print(f"Binary SHA-256: {sha256_file(final / 'prettiest')}")
        print(f"Archive SHA-256: {sha256_file(final / ARCHIVE_NAME)}")
        print(f"Source files: {len(source_records)}; source SHA-256: {source_sha256}")
        return 0
    except (
        PackageError,
        OSError,
        subprocess.SubprocessError,
        tarfile.TarError,
        UnicodeError,
    ) as exc:
        print(f"package-candidate: {exc}", file=sys.stderr)
        return 1
    finally:
        if stage is not None and path_exists(stage):
            try:
                remove_owned_tree(stage)
            except (OSError, PackageError) as exc:
                print(
                    f"warning: could not remove temporary staging directory {stage}: {exc}",
                    file=sys.stderr,
                )


if __name__ == "__main__":
    raise SystemExit(main())
