#!/usr/bin/env python3
"""Run matched HTTPX formatter scaling, CLI, and Ruff checks on macOS."""

from __future__ import annotations

import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import statistics
import subprocess
import sys
import tempfile
import time
from datetime import date


EXCLUDED_DIRS = {".git", ".venv", "__pycache__", "node_modules", "provider_probe"}
EXCLUDED_ROOT_FILES = {"run_provider_comparison.py", "run_pyrefly_followup.py", "pyrefly_update_probe.py"}
SOURCE_SUFFIXES = {".py", ".pyi"}


def source_files(root: Path, subtree: str) -> list[Path]:
    base = root / subtree
    items: list[Path] = []
    for directory, names, files in os.walk(base):
        names[:] = sorted(name for name in names if name not in EXCLUDED_DIRS)
        for name in sorted(files):
            path = Path(directory) / name
            if path.relative_to(root).as_posix() in EXCLUDED_ROOT_FILES:
                continue
            if path.suffix.lower() in SOURCE_SUFFIXES:
                items.append(path)
    return sorted(items, key=lambda path: path.relative_to(root).as_posix())


def sha256(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as stream:
        for block in iter(lambda: stream.read(1024 * 1024), b""):
            digest.update(block)
    return digest.hexdigest()


def run(command: list[str], *, cwd: Path, env: dict[str, str] | None = None) -> subprocess.CompletedProcess[str]:
    return subprocess.run(command, cwd=cwd, env=env, text=True, capture_output=True, check=False)


def prepare_ruff_tree(root: Path, inputs: list[Path], ruff: Path, output_parent: Path) -> tuple[Path, list[str]]:
    output = Path(tempfile.mkdtemp(prefix="httpx-ruff-formatted-", dir=output_parent))
    args: list[str] = []
    for source in inputs:
        relative = source.relative_to(root)
        target = output / relative
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(source, target)
        args.append(relative.as_posix())

    # Carry formatter configuration and metadata, while leaving source discovery
    # to the manifest so every tool sees the same files.
    for name in ("pyproject.toml", "ruff.toml", ".ruff.toml"):
        source = root / name
        if source.is_file():
            shutil.copy2(source, output / name)

    result = run([str(ruff), "format", "--no-cache", "--quiet", *args], cwd=output, env={"RAYON_NUM_THREADS": "1"})
    if result.returncode != 0:
        raise RuntimeError(f"Ruff formatting copy failed ({result.returncode}):\n{result.stdout}{result.stderr}")
    changed = [
        path.relative_to(root).as_posix()
        for path in inputs
        if (output / path.relative_to(root)).read_bytes() != path.read_bytes()
    ]
    return output, changed


def timed(command: list[str], *, cwd: Path, env: dict[str, str] | None = None) -> dict[str, object]:
    started = time.perf_counter()
    with tempfile.TemporaryFile() as stdout_file, tempfile.TemporaryFile() as stderr_file:
        with subprocess.Popen(command, cwd=cwd, env=env, stdout=stdout_file, stderr=stderr_file) as child:
            _, status, usage = os.wait4(child.pid, 0)
            child.returncode = os.waitstatus_to_exitcode(status)
        wall_seconds = time.perf_counter() - started
        stdout_file.seek(0)
        stderr_file.seek(0)
        stdout = stdout_file.read().decode("utf-8", errors="replace")
        stderr = stderr_file.read().decode("utf-8", errors="replace")
    rss_scale = 1 if sys.platform == "darwin" else 1024
    values: dict[str, object] = {
        "exit_code": child.returncode,
        "wall_seconds": wall_seconds,
        "user_seconds": usage.ru_utime,
        "system_seconds": usage.ru_stime,
        "peak_rss_bytes": usage.ru_maxrss * rss_scale,
        "stdout": stdout,
        "stderr": stderr,
    }
    return values


def run_summary(runs: list[dict[str, object]]) -> dict[str, object]:
    def median(field: str) -> float | int | None:
        values = [run[field] for run in runs if isinstance(run[field], (int, float))]
        return statistics.median(values) if values else None

    return {
        "runs": runs,
        "median_wall_seconds": median("wall_seconds"),
        "median_user_seconds": median("user_seconds"),
        "median_system_seconds": median("system_seconds"),
        "median_peak_rss_bytes": median("peak_rss_bytes"),
        "exit_codes": [run["exit_code"] for run in runs],
    }


def measure_worker_rss(
    bench: Path,
    root: Path,
    subtree: str,
    reference_root: Path,
    workers: str,
    process_runs: int,
    expected_outcome_sha256: str,
) -> dict[str, object]:
    by_worker: dict[str, object] = {}
    worker_counts = list(map(int, workers.split(",")))
    runs_by_worker = {worker: [] for worker in worker_counts}
    for run_index in range(process_runs):
        offset = run_index % len(worker_counts)
        order = worker_counts[offset:] + worker_counts[:offset]
        for worker_count in order:
            measured = timed(
                [
                    str(bench), "--root", str(root), "--subtree", subtree,
                    "--only-workers", str(worker_count), "--warmups", "1",
                    "--samples", "1", "--expected-root", str(reference_root),
                ],
                cwd=root,
            )
            if measured["exit_code"] != 0:
                raise RuntimeError(f"RSS sample failed at {worker_count} workers: {measured['stderr']}")
            payload = json.loads(str(measured["stdout"]))
            sample = payload["settings"][0]["samples"][0]
            if sample["ordered_outcome_sha256"] != expected_outcome_sha256:
                raise RuntimeError(f"RSS sample at {worker_count} workers changed ordered formatter outputs")
            runs_by_worker[worker_count].append({
                "peak_rss_bytes": measured["peak_rss_bytes"],
                "time_wrapper_wall_seconds": measured["wall_seconds"],
                "time_wrapper_user_seconds": measured["user_seconds"],
                "time_wrapper_system_seconds": measured["system_seconds"],
                "format_wall_ms": sample["wall_ms"],
                "format_user_cpu_ms": sample["user_cpu_ms"],
                "format_system_cpu_ms": sample["system_cpu_ms"],
                "format_total_alloc_bytes": sample["total_alloc_bytes"],
                "ordered_outcome_sha256": sample["ordered_outcome_sha256"],
                "reference_exact_output_files": sample["reference_exact_output_files"],
                "reference_mismatched_files": sample["reference_mismatched_files"],
            })
    for worker_count in worker_counts:
        runs = runs_by_worker[worker_count]
        by_worker[str(worker_count)] = {
            "runs": runs,
            "median_peak_rss_bytes": statistics.median(run["peak_rss_bytes"] for run in runs),
            "median_format_wall_ms": statistics.median(run["format_wall_ms"] for run in runs),
            "median_format_cpu_ms": statistics.median(
                run["format_user_cpu_ms"] + run["format_system_cpu_ms"] for run in runs
            ),
            "median_format_total_alloc_bytes": statistics.median(run["format_total_alloc_bytes"] for run in runs),
        }
    return by_worker


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--root", type=Path, required=True)
    parser.add_argument("--subtree", default=".")
    parser.add_argument("--bench", type=Path, required=True)
    parser.add_argument("--prettiest", type=Path, required=True)
    parser.add_argument("--ruff", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--workers", default="1,2,4,8")
    parser.add_argument("--warmups", type=int, default=2)
    parser.add_argument("--samples", type=int, default=7)
    parser.add_argument("--process-runs", type=int, default=5)
    args = parser.parse_args()

    root = args.root.resolve()
    output = args.output.resolve()
    output.parent.mkdir(parents=True, exist_ok=True)
    bench = args.bench.resolve()
    prettiest = args.prettiest.resolve()
    ruff = args.ruff.resolve()
    inputs = source_files(root, args.subtree)
    if not inputs:
        raise SystemExit(f"no .py/.pyi files found under {root / args.subtree}")
    relative_paths = [path.relative_to(root).as_posix() for path in inputs]
    before_hashes = {relative: sha256(root / relative) for relative in relative_paths}

    reference_root, ruff_changed = prepare_ruff_tree(root, inputs, ruff, output.parent)
    bench_process = run(
        [
            str(bench), "--root", str(root), "--subtree", args.subtree,
            "--workers", args.workers, "--warmups", str(args.warmups),
            "--samples", str(args.samples), "--expected-root", str(reference_root),
        ],
        cwd=root,
    )
    if bench_process.returncode != 0:
        raise RuntimeError(f"in-process benchmark failed ({bench_process.returncode}):\n{bench_process.stderr}")
    in_process = json.loads(bench_process.stdout)
    first_setting = in_process["settings"][0]
    ordered_outcomes = first_setting["samples"][0]["ordered_outcomes"]
    matched_paths = [item["path"] for item in ordered_outcomes if item.get("reference_equal")]
    changed_paths = [item["path"] for item in ordered_outcomes if item["changed"]]
    worker_rss = measure_worker_rss(
        bench, root, args.subtree, reference_root, args.workers, args.process_runs,
        first_setting["samples"][0]["ordered_outcome_sha256"],
    )

    scope_paths = {
        "full_input_set": relative_paths,
        "exact_output_match_subset": matched_paths,
    }
    e2e: dict[str, object] = {}
    for label, paths in scope_paths.items():
        if not paths:
            e2e[label] = {"prettiest": None, "ruff": {}}
            continue
        prettiest_command = [str(prettiest), "format", "--language", "python", *paths]
        worker_counts = list(map(int, args.workers.split(",")))
        prettiest_runs: list[dict[str, object]] = []
        ruff_runs = {worker: [] for worker in worker_counts}
        for run_index in range(args.process_runs):
            commands: list[tuple[str, int, list[str], dict[str, str] | None]] = [
                ("prettiest", 0, prettiest_command, None)
            ]
            commands.extend(
                (
                    "ruff", worker_count,
                    [str(ruff), "format", "--check", "--no-cache", "--output-format", "concise", *paths],
                    {"RAYON_NUM_THREADS": str(worker_count)},
                )
                for worker_count in worker_counts
            )
            if run_index % 2:
                commands.reverse()
            for tool, worker_count, command, environment in commands:
                measured = timed(command, cwd=root, env=environment)
                if tool == "prettiest":
                    prettiest_runs.append(measured)
                else:
                    ruff_runs[worker_count].append(measured)
        e2e[label] = {
            "file_count": len(paths),
            "prettiest": run_summary(prettiest_runs),
            "ruff": {str(worker): run_summary(runs) for worker, runs in ruff_runs.items()},
        }

    after_hashes = {relative: sha256(root / relative) for relative in relative_paths}
    if before_hashes != after_hashes:
        raise RuntimeError("one or more input Python files changed during report-only measurements")

    report = {
        "date": date.today().isoformat(),
        "source_root": str(root),
        "subtree": args.subtree,
        "source_file_count": len(inputs),
        "source_bytes": sum(path.stat().st_size for path in inputs),
        "source_manifest_sha256": in_process["ordered_input_manifest_sha256"],
        "prettiest_binary": str(prettiest),
        "prettiest_sha256": sha256(prettiest),
        "ruff_binary": str(ruff),
        "ruff_version": run([str(ruff), "--version"], cwd=root).stdout.strip(),
        "ruff_reference_tree": str(reference_root),
        "ruff_changed_files": ruff_changed,
        "prettiest_changed_files": changed_paths,
        "exact_output_match_files": matched_paths,
        "exact_output_mismatch_files": [
            item["path"] for item in ordered_outcomes if not item.get("reference_equal")
        ],
        "in_process": in_process,
        "separate_process_worker_rss": worker_rss,
        "report_only_cli": e2e,
        "input_hashes_unchanged": before_hashes == after_hashes,
    }
    output.write_text(json.dumps(report, indent=2) + "\n")
    print(json.dumps({
        "output": str(output),
        "source_file_count": len(inputs),
        "source_bytes": report["source_bytes"],
        "exact_output_matches": len(matched_paths),
        "exact_output_mismatches": len(report["exact_output_mismatch_files"]),
        "prettiest_changed": len(changed_paths),
        "ruff_changed": len(ruff_changed),
        "inputs_unchanged": report["input_hashes_unchanged"],
    }, indent=2))


if __name__ == "__main__":
    main()
