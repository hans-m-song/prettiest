#!/usr/bin/env python3
"""Check formatter output against upstream tools, then compare process latency.

Each fixture is checked byte-for-byte against both its checked-in oracle and
the original tool before it contributes timing samples. Timings include process
startup, stdin transport, formatting and stdout capture. This is an engineering
comparison harness, not a claim of broad language conformance.
"""

from __future__ import annotations

import argparse
import difflib
import json
import shutil
import statistics
import subprocess
import sys
import time
from pathlib import Path

MAX_FIXTURE_BYTES = 64 << 20
TOOL_NAMES = ("prettier", "ruff", "gofmt", "terraform", "swift-format", "taplo")
PRETTIER_PARSERS = {
    "json": "json",
    "typescript": "typescript",
    "css": "css",
    "markdown": "markdown",
    "html": "html",
    "javascriptreact": "babel",
    "yaml": "yaml",
    "ansible": "yaml",
    "toml": "toml",
}


class BenchmarkError(Exception):
    pass


def arguments() -> argparse.Namespace:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--binary", required=True, type=Path, help="Prettiest CLI executable"
    )
    parser.add_argument(
        "--manifest",
        type=Path,
        default=Path("internal/format/testdata/upstream/cases.json"),
        help="JSON fixture manifest (default: %(default)s)",
    )
    parser.add_argument(
        "--prettier", type=Path, help="Prettier 3 CLI entrypoint, such as prettier.cjs"
    )
    parser.add_argument(
        "--node", default="node", help="Node executable used for Prettier"
    )
    parser.add_argument("--ruff", type=Path, help="Ruff executable")
    parser.add_argument("--gofmt", type=Path, help="gofmt executable")
    parser.add_argument("--terraform", type=Path, help="Terraform CLI executable")
    parser.add_argument("--swift-format", type=Path, help="swift-format executable")
    parser.add_argument("--taplo", type=Path, help="Taplo TOML formatter executable")
    parser.add_argument(
        "--warmups", type=int, default=2, help="untimed launches per side and fixture"
    )
    parser.add_argument(
        "--samples", type=int, default=9, help="alternating timed launches per side"
    )
    parser.add_argument(
        "--timeout", type=float, default=30.0, help="per-process timeout in seconds"
    )
    parser.add_argument(
        "--require-tool",
        action="append",
        choices=TOOL_NAMES,
        default=[],
        help="fail unless at least one case for this tool completes successfully",
    )
    parser.add_argument(
        "--json", action="store_true", help="print machine-readable results"
    )
    return parser.parse_args()


def executable(value: Path | None, fallback: str) -> str | None:
    if value is not None:
        resolved = value.expanduser().resolve()
        if not resolved.is_file():
            raise BenchmarkError(f"tool executable does not exist: {resolved}")
        return str(resolved)
    return shutil.which(fallback)


def load_cases(manifest: Path) -> tuple[Path, list[dict]]:
    try:
        manifest = manifest.expanduser().resolve(strict=True)
        raw = json.loads(manifest.read_text(encoding="utf-8"))
    except (OSError, UnicodeError, json.JSONDecodeError) as exc:
        raise BenchmarkError(f"cannot read fixture manifest: {exc}") from exc
    if not isinstance(raw, list) or not raw:
        raise BenchmarkError("fixture manifest must be a nonempty JSON array")
    cases: list[dict] = []
    for index, item in enumerate(raw):
        if not isinstance(item, dict) or not all(
            isinstance(item.get(key), str) and item[key]
            for key in ("language", "input", "expected", "tool")
        ):
            raise BenchmarkError(
                f"fixture {index} requires nonempty language, input, expected and tool strings"
            )
        if item["tool"] not in TOOL_NAMES:
            raise BenchmarkError(
                f"fixture {index} has unsupported upstream tool {item['tool']!r}"
            )
        input_path = (manifest.parent / item["input"]).resolve()
        expected_path = (manifest.parent / item["expected"]).resolve()
        try:
            source = input_path.read_bytes()
            expected = expected_path.read_bytes()
        except OSError as exc:
            raise BenchmarkError(
                f"fixture {index} cannot read input/oracle: {exc}"
            ) from exc
        if len(source) > MAX_FIXTURE_BYTES or len(expected) > 2 * MAX_FIXTURE_BYTES:
            raise BenchmarkError(f"fixture {index} exceeds the supported fixture size")
        cases.append(
            {
                "id": str(item.get("id", input_path.stem)),
                "language": item["language"],
                "tool": item["tool"],
                "input_path": input_path,
                "expected_path": expected_path,
                "source": source,
                "expected": expected,
            }
        )
    return manifest, cases


def command_for(
    tool: str,
    language: str,
    filename: str,
    args: argparse.Namespace,
    paths: dict[str, str | None],
) -> list[str]:
    if tool == "prettier":
        if args.prettier is None:
            raise BenchmarkError("Prettier fixtures require --prettier PATH")
        parser = PRETTIER_PARSERS.get(language)
        if parser is None:
            raise BenchmarkError(
                f"no Prettier parser mapping is declared for {language!r}"
            )
        node = executable(None, args.node)
        if node is None:
            raise BenchmarkError(f"Node executable {args.node!r} is unavailable")
        try:
            prettier = args.prettier.expanduser().resolve(strict=True)
        except OSError as exc:
            raise BenchmarkError(f"Prettier entrypoint is unavailable: {exc}") from exc
        return [
            node,
            str(prettier),
            "--no-config",
            "--no-editorconfig",
            "--parser",
            parser,
        ]
    executable_path = paths.get(tool)
    if executable_path is None:
        raise BenchmarkError(
            f"upstream executable {tool!r} is unavailable; pass its path explicitly"
        )
    if tool == "ruff":
        return [
            executable_path,
            "format",
            "--isolated",
            "--stdin-filename",
            filename,
            "-",
        ]
    if tool == "gofmt":
        return [executable_path]
    if tool == "terraform":
        return [executable_path, "fmt", "-"]
    if tool == "swift-format":
        return [executable_path, "format", "--configuration", "{}", "-"]
    if tool == "taplo":
        return [executable_path, "format", "--no-auto-config", "-"]
    raise BenchmarkError(f"unsupported tool {tool}")


def prettiest_command(binary: Path, language: str) -> list[str]:
    return [str(binary), "format", "--language", language]


def tool_versions(
    args: argparse.Namespace, paths: dict[str, str | None]
) -> dict[str, str]:
    go = shutil.which("go")
    node = executable(None, args.node)
    prettier: Path | None = None
    if args.prettier is not None:
        try:
            candidate = args.prettier.expanduser().resolve(strict=True)
            if candidate.is_file():
                prettier = candidate
        except OSError:
            pass
    commands: dict[str, list[str] | None] = {
        "prettier": [node, str(prettier), "--version"] if node and prettier else None,
        "ruff": [paths["ruff"], "--version"] if paths["ruff"] else None,
        "gofmt": [go, "version", paths["gofmt"]] if go and paths["gofmt"] else None,
        "terraform": [paths["terraform"], "version"] if paths["terraform"] else None,
        "swift-format": [paths["swift-format"], "--version"]
        if paths["swift-format"]
        else None,
        "taplo": [paths["taplo"], "--version"] if paths["taplo"] else None,
    }
    versions = {}
    for name, command in commands.items():
        if command is None:
            versions[name] = "unavailable"
            continue
        try:
            completed = subprocess.run(
                command,
                stdout=subprocess.PIPE,
                stderr=subprocess.STDOUT,
                timeout=10,
                check=False,
            )
            lines = completed.stdout.decode("utf-8", errors="replace").splitlines()
            versions[name] = (
                lines[0]
                if lines
                else f"version unavailable (exit {completed.returncode})"
            )
        except (OSError, subprocess.TimeoutExpired):
            versions[name] = "version command failed"
    return versions


def run(
    command: list[str], source: bytes, timeout: float
) -> tuple[bytes, float, int, bytes]:
    started = time.perf_counter_ns()
    try:
        completed = subprocess.run(
            command,
            input=source,
            capture_output=True,
            timeout=timeout,
            check=False,
        )
    except (OSError, subprocess.TimeoutExpired) as exc:
        raise BenchmarkError(
            f"command failed to complete ({command[0]}): {exc}"
        ) from exc
    elapsed_ms = (time.perf_counter_ns() - started) / 1_000_000
    return completed.stdout, elapsed_ms, completed.returncode, completed.stderr


def diff(expected: bytes, actual: bytes, expected_name: str, actual_name: str) -> str:
    left = expected.decode("utf-8", errors="replace").splitlines(keepends=True)
    right = actual.decode("utf-8", errors="replace").splitlines(keepends=True)
    body = "".join(
        difflib.unified_diff(
            left, right, fromfile=expected_name, tofile=actual_name, n=3
        )
    )
    if not body:
        first = next(
            (index for index, (a, b) in enumerate(zip(expected, actual)) if a != b),
            min(len(expected), len(actual)),
        )
        body = (
            f"byte lengths differ: expected={len(expected)}, actual={len(actual)}\n"
            f"first differing byte={first}, expected={expected[first : first + 16]!r}, actual={actual[first : first + 16]!r}\n"
        )
    return body


def main() -> int:
    args = arguments()
    if args.warmups < 0 or args.samples < 3 or args.timeout <= 0:
        raise BenchmarkError(
            "warmups must be nonnegative, samples at least 3, and timeout positive"
        )
    binary = args.binary.expanduser().resolve(strict=True)
    manifest, cases = load_cases(args.manifest)
    paths = {
        "ruff": executable(args.ruff, "ruff"),
        "gofmt": executable(args.gofmt, "gofmt"),
        "terraform": executable(args.terraform, "terraform"),
        "swift-format": executable(args.swift_format, "swift-format"),
        "taplo": executable(args.taplo, "taplo"),
    }
    versions = tool_versions(args, paths)
    coverage = {
        tool: sum(case["tool"] == tool for case in cases) for tool in TOOL_NAMES
    }
    language_coverage: dict[str, int] = {}
    for case in cases:
        language_coverage[case["language"]] = (
            language_coverage.get(case["language"], 0) + 1
        )
    missing_required: list[str] = []
    records = []
    mismatches = []
    unavailable = []
    for case in cases:
        upstream_path = str(case["input_path"])
        try:
            upstream_command = command_for(
                case["tool"], case["language"], upstream_path, args, paths
            )
        except BenchmarkError as exc:
            unavailable.append(
                {"case": case["id"], "tool": case["tool"], "reason": str(exc)}
            )
            continue
        expected = case["expected"]
        prettiest = prettiest_command(binary, case["language"])
        upstream_output, _, upstream_status, upstream_stderr = run(
            upstream_command, case["source"], args.timeout
        )
        prettiest_output, _, prettiest_status, _ = run(
            prettiest, case["source"], args.timeout
        )
        errors = []
        if upstream_status != 0:
            errors.append(
                {
                    "side": "upstream-status",
                    "diff": f"upstream formatter must exit 0, got {upstream_status}\n{upstream_stderr.decode('utf-8', errors='replace')}",
                    "status": upstream_status,
                }
            )
        expected_prettiest_status = 1 if expected != case["source"] else 0
        if prettiest_status != expected_prettiest_status:
            errors.append(
                {
                    "side": "prettiest-status",
                    "diff": f"expected Prettiest exit {expected_prettiest_status} for this input/output pair, got {prettiest_status}\n",
                    "status": prettiest_status,
                }
            )
        if upstream_output != expected:
            errors.append(
                {
                    "side": "upstream-vs-oracle",
                    "diff": diff(
                        expected,
                        upstream_output,
                        str(case["expected_path"]),
                        case["tool"],
                    ),
                    "status": upstream_status,
                }
            )
        if prettiest_output != expected:
            errors.append(
                {
                    "side": "prettiest-vs-oracle",
                    "diff": diff(
                        expected,
                        prettiest_output,
                        str(case["expected_path"]),
                        "prettiest",
                    ),
                    "status": prettiest_status,
                }
            )
        if errors:
            mismatches.append(
                {
                    "case": case["id"],
                    "language": case["language"],
                    "tool": case["tool"],
                    "errors": errors,
                }
            )
            continue

        samples_prettiest: list[float] = []
        samples_upstream: list[float] = []
        for _ in range(args.warmups):
            for command, expected_status, side in (
                (prettiest, expected_prettiest_status, "Prettiest"),
                (upstream_command, 0, "upstream"),
            ):
                output, _, status, stderr = run(command, case["source"], args.timeout)
                if status != expected_status or output != expected:
                    detail = diff(expected, output, str(case["expected_path"]), side)
                    raise BenchmarkError(
                        f"{case['id']}: {side} warmup did not match oracle "
                        f"(status {status}, expected {expected_status})\n{detail}\n"
                        f"{stderr[:2000].decode('utf-8', errors='replace')}"
                    )
        for index in range(args.samples):
            order = (
                (prettiest, samples_prettiest),
                (upstream_command, samples_upstream),
            )
            if index % 2:
                order = tuple(reversed(order))
            for command, results in order:
                output, elapsed, status, _ = run(command, case["source"], args.timeout)
                if output != expected:
                    raise BenchmarkError(
                        f"{case['id']}: output changed during timed run (status {status})"
                    )
                if command is upstream_command and status != 0:
                    raise BenchmarkError(
                        f"{case['id']}: upstream exited {status} during timed run"
                    )
                if command is prettiest and status != expected_prettiest_status:
                    raise BenchmarkError(
                        f"{case['id']}: Prettiest exited {status} during timed run"
                    )
                results.append(elapsed)
        median_prettiest = statistics.median(samples_prettiest)
        median_upstream = statistics.median(samples_upstream)
        records.append(
            {
                "case": case["id"],
                "language": case["language"],
                "tool": case["tool"],
                "input_bytes": len(case["source"]),
                "samples": args.samples,
                "prettiest_median_ms": median_prettiest,
                "prettiest_min_ms": min(samples_prettiest),
                "prettiest_max_ms": max(samples_prettiest),
                "upstream_median_ms": median_upstream,
                "upstream_min_ms": min(samples_upstream),
                "upstream_max_ms": max(samples_upstream),
                "ratio_prettiest_over_upstream": median_prettiest / median_upstream
                if median_upstream
                else None,
                "process_startup_included": True,
            }
        )

    benchmarked_by_tool = {
        tool: sum(record["tool"] == tool for record in records) for tool in TOOL_NAMES
    }
    missing_required = [
        tool for tool in args.require_tool if benchmarked_by_tool[tool] == 0
    ]

    result = {
        "binary": str(binary),
        "manifest": str(manifest),
        "warmups": args.warmups,
        "samples": args.samples,
        "cases_total": len(cases),
        "coverage_by_tool": coverage,
        "benchmarked_by_tool": benchmarked_by_tool,
        "coverage_by_language": language_coverage,
        "tool_versions": versions,
        "benchmarked": records,
        "mismatches": mismatches,
        "unavailable": unavailable,
        "missing_required_tools": missing_required,
    }
    if args.json:
        print(json.dumps(result, indent=2))
    else:
        print(f"Manifest: {manifest}")
        print(
            f"Cases: {len(cases)} | samples: {args.samples} | warmups: {args.warmups}"
        )
        print(
            "Manifest coverage:",
            ", ".join(f"{tool}={count}" for tool, count in coverage.items()),
        )
        print(
            "Benchmarked:",
            ", ".join(f"{tool}={count}" for tool, count in benchmarked_by_tool.items()),
        )
        print(
            "Languages:",
            ", ".join(
                f"{language}={count}"
                for language, count in sorted(language_coverage.items())
            ),
        )
        print(
            "Ratio interpretation: below 1 means Prettiest was faster for that matched fixture; startup is included."
        )
        print(
            "Tools:",
            ", ".join(f"{tool}={version}" for tool, version in versions.items()),
        )
        for record in records:
            ratio = record["ratio_prettiest_over_upstream"]
            print(
                f"{record['case']} ({record['input_bytes']} B): "
                f"{record['prettiest_median_ms']:.2f} ms "
                f"[{record['prettiest_min_ms']:.2f}-{record['prettiest_max_ms']:.2f}] / "
                f"{record['upstream_median_ms']:.2f} ms "
                f"[{record['upstream_min_ms']:.2f}-{record['upstream_max_ms']:.2f}], ratio {ratio:.2f}"
            )
        for mismatch in mismatches:
            print(
                f"\nMISMATCH: {mismatch['case']} ({mismatch['language']} vs {mismatch['tool']})",
                file=sys.stderr,
            )
            for error in mismatch["errors"]:
                print(f"[{error['side']}]\n{error['diff']}", file=sys.stderr)
        for item in unavailable:
            print(
                f"UNAVAILABLE: {item['case']} ({item['tool']}): {item['reason']}",
                file=sys.stderr,
            )
        for tool in missing_required:
            print(f"MISSING REQUIRED COVERAGE: {tool}", file=sys.stderr)
    return 1 if mismatches or unavailable or missing_required or not records else 0


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except BenchmarkError as exc:
        print(f"benchmark-upstream: {exc}", file=sys.stderr)
        raise SystemExit(2) from exc
