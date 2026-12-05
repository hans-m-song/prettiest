#!/usr/bin/env python3
"""Supplement the lint sweep with native Go and Ruff default scheduling."""

from __future__ import annotations

import argparse
import hashlib
import json
import os
from pathlib import Path
import statistics
import subprocess
import sys
import tempfile
import time


SAFE_ENV = {
    "PATH": "/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin",
    "LANG": "C",
    "LC_ALL": "C",
    "TZ": "UTC",
    "HOME": "/Volumes/Data/tmp/prettiest-tuning-lint/home",
    "TMPDIR": "/Volumes/Data/tmp/prettiest-tuning-lint",
}


def sha256(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


def timed(command: list[str], cwd: Path) -> dict[str, object]:
    started = time.perf_counter_ns()
    with tempfile.TemporaryFile() as stdout_file, tempfile.TemporaryFile() as stderr_file:
        with subprocess.Popen(command, cwd=cwd, env=SAFE_ENV, stdout=stdout_file, stderr=stderr_file) as child:
            _, wait_status, usage = os.wait4(child.pid, 0)
            child.returncode = os.waitstatus_to_exitcode(wait_status)
        wall_ms = (time.perf_counter_ns() - started) / 1e6
        stdout_file.seek(0)
        stderr_file.seek(0)
        stdout = stdout_file.read().decode("utf-8", errors="replace")
        stderr = stderr_file.read().decode("utf-8", errors="replace")
    return {
        "exit_code": child.returncode,
        "wall_ms": wall_ms,
        "user_cpu_ms": usage.ru_utime * 1000,
        "system_cpu_ms": usage.ru_stime * 1000,
        "peak_rss_bytes": usage.ru_maxrss if sys.platform == "darwin" else usage.ru_maxrss * 1024,
        "stdout": stdout,
        "stderr": stderr,
    }


def normalize(tool: str, stdout: str, root: Path) -> list[tuple[object, ...]]:
    payload = json.loads(stdout)
    result = []
    if tool == "prettiest":
        if len(payload) != 1 or payload[0].get("scope") != "workspace":
            raise RuntimeError(f"incomplete native workspace report: {payload}")
        report = payload[0]
        if report.get("error") or not report["providers"] or not all(
            provider.get("completed") for provider in report["providers"]
        ):
            raise RuntimeError(f"incomplete native provider result: {report}")
        for finding in report["findings"]:
            path = Path(finding["path"])
            relative = path.relative_to(root).as_posix() if path.is_absolute() else path.as_posix()
            result.append(
                (finding["rule"], finding.get("severity", ""), int(finding["line"]),
                 int(finding.get("endLine", 0)), relative, int(finding["column"]),
                 int(finding.get("endColumn", 0)))
            )
    else:
        for finding in payload:
            path = Path(finding["filename"])
            relative = path.relative_to(root).as_posix() if path.is_absolute() else path.as_posix()
            result.append(
                (finding["code"], finding["severity"], int(finding["location"]["row"]),
                 int(finding["end_location"]["row"]), relative,
                 int(finding["location"]["column"]), int(finding["end_location"]["column"]))
            )
    return sorted(result)


def summary(samples: list[dict[str, object]]) -> dict[str, object]:
    return {
        "sample_count": len(samples),
        "median_wall_ms": statistics.median(float(item["wall_ms"]) for item in samples),
        "median_total_cpu_ms": statistics.median(
            float(item["user_cpu_ms"]) + float(item["system_cpu_ms"]) for item in samples
        ),
        "median_peak_rss_bytes": statistics.median(int(item["peak_rss_bytes"]) for item in samples),
        "exit_codes": sorted({int(item["exit_code"]) for item in samples}),
    }


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--raw", type=Path, required=True)
    parser.add_argument("--prettiest", type=Path, required=True)
    parser.add_argument("--ruff", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--samples", type=int, default=7)
    parser.add_argument("--warmups", type=int, default=2)
    args = parser.parse_args()
    raw_path = args.raw.resolve(strict=True)
    binary = args.prettiest.resolve(strict=True)
    ruff = args.ruff.resolve(strict=True)
    base = json.loads(raw_path.read_text())
    expected_binary = base["environment"]["prettiest_sha256"]
    if sha256(binary) != expected_binary:
        raise RuntimeError("candidate binary hash differs from the original sample set")
    Path(SAFE_ENV["HOME"]).mkdir(parents=True, exist_ok=True)
    Path(SAFE_ENV["TMPDIR"]).mkdir(parents=True, exist_ok=True)

    cohorts: dict[str, object] = {}
    for cohort_name, cohort in base["python_corpus"]["cohorts"].items():
        root = Path(cohort["root"]).resolve(strict=True)
        files = [root / item["path"] for item in cohort["files"]]
        native = [str(binary), "lint", "--provider", "python-native", "--json", "--workspace", str(root)]
        upstream = [
            str(ruff), "check", "--isolated", "--no-cache", "--select", "E722",
            "--output-format", "json", *map(str, files),
        ]
        commands = {"prettiest": native, "ruff": upstream}

        def run_and_check(tool: str, phase: str, round_index: int, position: int) -> dict[str, object]:
            result = timed(commands[tool], root)
            expected_exit = 0
            if int(result["exit_code"]) != expected_exit:
                raise RuntimeError(f"{tool} {phase} returned {result['exit_code']}: {result['stderr']}")
            findings = normalize(tool, str(result["stdout"]), root)
            if findings:
                raise RuntimeError(f"unexpected HTTPX E722 findings: {findings}")
            result.update(
                {
                    "phase": phase,
                    "round": round_index + 1,
                    "position_in_round": position + 1,
                    "runtime_setting": "default (GOMAXPROCS and RAYON_NUM_THREADS unset)",
                    "os_page_cache_flushed": False,
                    "normalized_findings": findings,
                }
            )
            return result

        cold = {}
        for position, tool in enumerate(("prettiest", "ruff")):
            cold[tool] = run_and_check(tool, "unwarmed_process", 0, position)
        warmups = {tool: [] for tool in commands}
        for round_index in range(args.warmups):
            tools = list(commands)
            if round_index % 2:
                tools.reverse()
            for position, tool in enumerate(tools):
                warmups[tool].append(run_and_check(tool, "warmup", round_index, position))
        samples = {tool: [] for tool in commands}
        order = []
        for round_index in range(args.samples):
            tools = list(commands)
            if round_index % 2:
                tools.reverse()
            for position, tool in enumerate(tools):
                samples[tool].append(run_and_check(tool, "sample", round_index, position))
                order.append({"round": round_index + 1, "tool": tool, "position": position + 1})

        cohorts[cohort_name] = {
            "root": str(root),
            "file_count": cohort["file_count"],
            "source_bytes": cohort["source_bytes"],
            "ordered_manifest_sha256": cohort["ordered_manifest_sha256"],
            "unwarmed_process_samples": cold,
            "warmup_runs": warmups,
            "samples": samples,
            "summaries": {tool: summary(runs) for tool, runs in samples.items()},
            "interleaving_order": order,
            "finding_counts": {"prettiest": 0, "ruff": 0},
            "finding_equivalence": True,
            "exit_semantics": {"prettiest": 0, "ruff": 0},
        }

    report = {
        "date": "2026-11-29",
        "prettiest_path": str(binary),
        "prettiest_sha256": sha256(binary),
        "ruff_path": str(ruff),
        "ruff_sha256": sha256(ruff),
        "ruff_version": timed([str(ruff), "--version"], Path.cwd())["stdout"].strip(),
        "samples": args.samples,
        "warmups": args.warmups,
        "warmup_note": "Fresh process launches after explicit per-tool warmups; no OS page-cache flush was performed.",
        "scope": "Default-scheduler native CLI and Ruff E722 over the same archive-matched HTTPX cohorts.",
        "cohorts": cohorts,
    }
    output = args.output.resolve()
    if output.exists():
        raise RuntimeError(f"refusing to overwrite existing result file {output}")
    output.parent.mkdir(parents=True, exist_ok=True)
    output.write_text(json.dumps(report, indent=2, sort_keys=True) + "\n")
    print(json.dumps({"output": str(output), "cohorts": list(cohorts)}, indent=2))


if __name__ == "__main__":
    main()
