#!/usr/bin/env python3
"""Capture matched Python E722 and Terraform duplicate-validation scaling."""

from __future__ import annotations

import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
import statistics
import subprocess
import sys
import tempfile
import time


EXCLUDED_DIRS = {".git", ".venv", "__pycache__", "node_modules", "provider_probe"}
EXCLUDED_ROOT_FILES = {
    "run_provider_comparison.py",
    "run_pyrefly_followup.py",
    "pyrefly_update_probe.py",
}
SOURCE_SUFFIXES = {".py", ".pyi"}
PYTHON_WORKERS = (1, 2, 4, 8, 16)
TERRAFORM_SIZES = (2, 16, 64, 256, 1024)
BASE_ENV = {
    "PATH": "/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin",
    "LANG": "C",
    "LC_ALL": "C",
    "TZ": "UTC",
    "HOME": "/Volumes/Data/tmp/prettiest-tuning-lint/home",
    "TMPDIR": "/Volumes/Data/tmp/prettiest-tuning-lint",
}


def digest(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def file_digest(path: Path) -> str:
    return digest(path.read_bytes())


def source_files(root: Path) -> list[Path]:
    result: list[Path] = []
    for directory, names, files in os.walk(root):
        names[:] = sorted(name for name in names if name not in EXCLUDED_DIRS)
        for name in sorted(files):
            path = Path(directory) / name
            if path.relative_to(root).as_posix() in EXCLUDED_ROOT_FILES:
                continue
            if path.suffix.lower() in SOURCE_SUFFIXES:
                result.append(path)
    return sorted(result, key=lambda path: path.relative_to(root).as_posix())


def manifest_hash(paths: list[Path], root: Path) -> str:
    data = bytearray()
    for path in sorted(paths, key=lambda item: item.relative_to(root).as_posix()):
        content = path.read_bytes()
        data.extend(
            f"{path.relative_to(root).as_posix()}\0{len(content)}\0{digest(content)}\n".encode()
        )
    return digest(bytes(data))


def rotated_order(items: list[str], round_index: int) -> list[str]:
    offset = round_index % len(items)
    ordered = items[offset:] + items[:offset]
    if round_index % 2:
        ordered.reverse()
    return ordered


def write_once(path: Path, content: bytes) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    if path.exists():
        if path.read_bytes() != content:
            raise RuntimeError(f"refusing to overwrite differing evidence input {path}")
        return
    path.write_bytes(content)


def stage_httpx(source: Path, evidence: Path) -> dict[str, object]:
    source = source.resolve(strict=True)
    files = source_files(source)
    if len(files) != 60:
        raise RuntimeError(f"expected 60 archive Python files, found {len(files)}")
    by_relative = {path.relative_to(source).as_posix(): path for path in files}
    if "httpx/_api.py" not in by_relative:
        raise RuntimeError("verified HTTPX source tree is missing httpx/_api.py")

    cohorts = {
        "api_file": [by_relative["httpx/_api.py"]],
        "package": [path for path in files if path.relative_to(source).parts[0] == "httpx"],
        "full_source_and_tests": files,
    }
    staged: dict[str, object] = {}
    for label, selected in cohorts.items():
        project = evidence / "httpx" / label
        output_files = []
        for original in selected:
            relative = original.relative_to(source)
            target = project / relative
            content = original.read_bytes()
            write_once(target, content)
            output_files.append(target)
        staged[label] = {
            "root": str(project.resolve()),
            "file_count": len(output_files),
            "source_bytes": sum(path.stat().st_size for path in output_files),
            "ordered_manifest_sha256": manifest_hash(output_files, project),
            "files": [
                {
                    "path": path.relative_to(project).as_posix(),
                    "bytes": path.stat().st_size,
                    "sha256": file_digest(path),
                }
                for path in sorted(output_files, key=lambda item: item.relative_to(project).as_posix())
            ],
        }
    return {
        "source_root": str(source),
        "source_file_count": len(files),
        "source_bytes": sum(path.stat().st_size for path in files),
        "ordered_manifest_sha256": manifest_hash(files, source),
        "cohorts": staged,
    }


def terraform_fixture(size: int, project: Path) -> dict[str, object]:
    project.mkdir(parents=True, exist_ok=True)
    file_records: list[dict[str, object]] = []
    for index in range(size):
        text = (
            f'# Generated scale fixture: {size} configuration files.\n'
            f'variable "v{index:04d}" {{\n  type = string\n}}\n'
            f'output "o{index:04d}" {{\n  value = var.v{index:04d}\n}}\n'
        )
        if index < 2:
            text += 'variable "shared" { type = string }\n'
            text += 'output "shared" { value = true }\n'
        target = project / f"{index:04d}.tf"
        write_once(target, text.encode())
        content = target.read_bytes()
        file_records.append(
            {
                "path": target.name,
                "bytes": len(content),
                "sha256": digest(content),
                "lines": content.count(b"\n"),
            }
        )
    ordered = bytearray()
    for record in file_records:
        ordered.extend(
            f"{record['path']}\0{record['bytes']}\0{record['sha256']}\n".encode()
        )
    return {
        "root": str(project.resolve()),
        "file_count": size,
        "source_bytes": sum(int(item["bytes"]) for item in file_records),
        "source_lines": sum(int(item["lines"]) for item in file_records),
        "expected_native_rules": ["terraform/duplicate-output", "terraform/duplicate-variable"],
        "expected_finding_count": 2,
        "ordered_manifest_sha256": digest(bytes(ordered)),
        "files": file_records,
    }


def timed(command: list[str], *, cwd: Path, env: dict[str, str]) -> dict[str, object]:
    started = time.perf_counter_ns()
    with tempfile.TemporaryFile() as stdout_file, tempfile.TemporaryFile() as stderr_file:
        with subprocess.Popen(command, cwd=cwd, env=env, stdout=stdout_file, stderr=stderr_file) as child:
            _, status, usage = os.wait4(child.pid, 0)
            child.returncode = os.waitstatus_to_exitcode(status)
        wall = time.perf_counter_ns() - started
        stdout_file.seek(0)
        stderr_file.seek(0)
        stdout = stdout_file.read().decode("utf-8", errors="replace")
        stderr = stderr_file.read().decode("utf-8", errors="replace")
    rss_multiplier = 1 if sys.platform == "darwin" else 1024
    return {
        "exit_code": child.returncode,
        "wall_ms": wall / 1e6,
        "user_cpu_ms": usage.ru_utime * 1000,
        "system_cpu_ms": usage.ru_stime * 1000,
        "peak_rss_bytes": usage.ru_maxrss * rss_multiplier,
        "stdout": stdout,
        "stderr": stderr,
    }


def median_summary(samples: list[dict[str, object]]) -> dict[str, object]:
    return {
        "sample_count": len(samples),
        "median_wall_ms": statistics.median(float(item["wall_ms"]) for item in samples),
        "median_total_cpu_ms": statistics.median(
            float(item["user_cpu_ms"]) + float(item["system_cpu_ms"]) for item in samples
        ),
        "median_peak_rss_bytes": statistics.median(int(item["peak_rss_bytes"]) for item in samples),
        "exit_codes": sorted({int(item["exit_code"]) for item in samples}),
    }


def python_findings(tool: str, sample: dict[str, object], project: Path) -> list[tuple[object, ...]]:
    payload = json.loads(str(sample["stdout"]))
    findings: list[tuple[object, ...]] = []
    if tool == "prettiest":
        if len(payload) != 1:
            raise RuntimeError(f"expected one workspace report, got {len(payload)}")
        report = payload[0]
        if report.get("scope") not in {"workspace", "file"} or report.get("error"):
            raise RuntimeError(f"incomplete Prettiest report: {report}")
        if not report["providers"] or not all(provider.get("completed") for provider in report["providers"]):
            raise RuntimeError(f"incomplete Prettiest provider result: {report}")
        for finding in report["findings"]:
            path = Path(finding["path"])
            relative = path.relative_to(project).as_posix() if path.is_absolute() else path.as_posix()
            findings.append(
                (
                    finding["rule"], finding.get("severity", ""), int(finding["line"]),
                    int(finding.get("endLine", 0)), relative, int(finding["column"]),
                    int(finding.get("endColumn", 0)),
                )
            )
    else:
        for finding in payload:
            path = Path(finding["filename"])
            relative = path.relative_to(project).as_posix() if path.is_absolute() else path.as_posix()
            findings.append(
                (
                    finding["code"], finding["severity"], int(finding["location"]["row"]),
                    int(finding["end_location"]["row"]), relative,
                    int(finding["location"]["column"]), int(finding["end_location"]["column"]),
                )
            )
    return sorted(findings)


def terraform_findings(tool: str, stdout: str, project: Path) -> list[tuple[object, ...]]:
    payload = json.loads(stdout)
    findings = []
    if tool == "prettiest":
        if len(payload) != 1:
            raise RuntimeError(f"expected one Prettiest Terraform report, got {len(payload)}")
        report = payload[0]
        if not report["providers"] or not all(provider.get("completed") for provider in report["providers"]):
            raise RuntimeError(f"incomplete Prettiest Terraform report: {report}")
        for finding in report["findings"]:
            path = Path(finding["path"])
            relative = path.relative_to(project).as_posix() if path.is_absolute() else path.as_posix()
            findings.append(
                (
                    finding["rule"], finding.get("severity", ""), int(finding["line"]),
                    int(finding.get("endLine", 0)), relative, int(finding["column"]),
                    int(finding.get("endColumn", 0)),
                )
            )
    else:
        rules = {
            "Duplicate output definition": "terraform/duplicate-output",
            "Duplicate variable declaration": "terraform/duplicate-variable",
        }
        for finding in payload.get("diagnostics", []):
            location = finding["range"]
            relative = Path(location["filename"]).name
            findings.append(
                (
                    rules.get(finding["summary"], "terraform/unmapped"), finding["severity"],
                    int(location["start"]["line"]), int(location["end"]["line"]), relative,
                    int(location["start"]["column"]), int(location["end"]["column"]),
                )
            )
    return sorted(findings)


def verify_terraform_match(native: list[tuple[object, ...]], upstream: list[tuple[object, ...]]) -> bool:
    if len(native) != len(upstream):
        return False
    for got, want in zip(native, upstream):
        if got[:5] != want[:5]:
            return False
        # Native HCL diagnostics select the duplicate label; Terraform selects
        # the complete block. Require the label span to lie inside the block.
        if not (int(want[5]) <= int(got[5]) < int(got[6]) <= int(want[6])):
            return False
    return True


def check_exit(run: dict[str, object], expected: int, label: str) -> None:
    if int(run["exit_code"]) != expected:
        raise RuntimeError(
            f"{label} exit {run['exit_code']} != expected {expected}; "
            f"stdout={run['stdout']!r}; stderr={run['stderr']!r}"
        )


def command_version(command: list[str], *, cwd: Path, env: dict[str, str]) -> dict[str, object]:
    result = timed(command, cwd=cwd, env=env)
    if int(result["exit_code"]) != 0:
        raise RuntimeError(f"version command failed: {command}: {result['stderr']}")
    return {"stdout": result["stdout"].strip(), "stderr": result["stderr"].strip()}


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--httpx-root", type=Path, required=True)
    parser.add_argument(
        "--httpx-verification",
        type=Path,
        default=Path("docs/research/evidence/project-workers/httpx-source-archive-verification.json"),
    )
    parser.add_argument("--prettiest", type=Path, required=True)
    parser.add_argument("--ruff", type=Path, required=True)
    parser.add_argument(
        "--terraform",
        type=Path,
        default=Path("/Volumes/Data/tmp/prettiest-tuning-lint/tooling/terraform-1.15.8/terraform"),
    )
    parser.add_argument("--workers-binary", type=Path, required=True)
    parser.add_argument("--evidence", type=Path, default=Path(__file__).resolve().parent)
    parser.add_argument("--scratch", type=Path, default=Path("/Volumes/Data/tmp/prettiest-tuning-lint"))
    parser.add_argument("--output", type=Path)
    parser.add_argument("--samples", type=int, default=7)
    parser.add_argument("--warmups", type=int, default=2)
    parser.add_argument("--worker-counts", default=",".join(map(str, PYTHON_WORKERS)))
    args = parser.parse_args()
    if args.samples < 3 or args.warmups < 1:
        parser.error("use at least three timed samples and one warmup")

    load_average_at_capture_start = os.getloadavg()
    evidence = args.evidence.resolve()
    prettiest = args.prettiest.resolve(strict=True)
    ruff = args.ruff.resolve(strict=True)
    terraform = args.terraform.resolve(strict=True)
    worker_binary = args.workers_binary.resolve(strict=True)
    scratch = args.scratch.resolve()
    workspaces = scratch / "workspaces"
    workspaces.mkdir(parents=True, exist_ok=True)
    tmp = Path(BASE_ENV["TMPDIR"])
    tmp.mkdir(parents=True, exist_ok=True)
    Path(BASE_ENV["HOME"]).mkdir(parents=True, exist_ok=True)
    env = dict(BASE_ENV)
    httpx = stage_httpx(args.httpx_root, workspaces)
    verification_path = args.httpx_verification.resolve(strict=True)
    httpx_verification = json.loads(verification_path.read_text())
    if not httpx_verification.get("exact_match"):
        raise RuntimeError(f"HTTPX archive verification did not pass: {httpx_verification}")
    if httpx["ordered_manifest_sha256"] != httpx_verification["ordered_input_manifest_sha256"]:
        raise RuntimeError("staged HTTPX source does not match the archive-verified manifest")

    terraform_release_dir = scratch / "tooling" / "terraform-1.15.8"
    terraform_zip = terraform_release_dir / "terraform_1.15.8_darwin_arm64.zip"
    terraform_sums = terraform_release_dir / "terraform_1.15.8_SHA256SUMS"
    checksum_line = next(
        line for line in terraform_sums.read_text().splitlines()
        if line.endswith("terraform_1.15.8_darwin_arm64.zip")
    )
    terraform_archive_sha256 = checksum_line.split()[0]
    if file_digest(terraform_zip) != terraform_archive_sha256:
        raise RuntimeError("Terraform release archive does not match its official SHA256SUMS entry")

    cli_config = workspaces / "terraform" / "empty.tfrc"
    write_once(cli_config, b"# Empty CLI configuration for hermetic validation runs.\n")
    terraform_projects = {}
    for size in TERRAFORM_SIZES:
        terraform_projects[str(size)] = terraform_fixture(
            size, workspaces / "terraform" / f"files-{size:04d}"
        )

    python_fixture = Path("internal/python/testdata/ruff/handlers.py").resolve(strict=True)
    native_fixture = timed(
        [str(prettiest), "lint", "--provider", "python-native", "--json", str(python_fixture)],
        cwd=Path.cwd(),
        env=env,
    )
    ruff_fixture = timed(
        [str(ruff), "check", "--isolated", "--no-cache", "--select", "E722", "--output-format", "json", str(python_fixture)],
        cwd=Path.cwd(),
        env={**env, "RAYON_NUM_THREADS": "1"},
    )
    check_exit(native_fixture, 1, "Prettiest positive E722 fixture")
    check_exit(ruff_fixture, 1, "Ruff positive E722 fixture")
    native_fixture_findings = python_findings(
        "prettiest", native_fixture, python_fixture.parent
    )
    ruff_fixture_findings = python_findings("ruff", ruff_fixture, python_fixture.parent)
    if native_fixture_findings != ruff_fixture_findings:
        raise RuntimeError(
            f"positive E722 fixture findings differ: {native_fixture_findings} != {ruff_fixture_findings}"
        )

    python_results: dict[str, object] = {}
    worker_counts = list(map(int, args.worker_counts.split(",")))
    for label, cohort in httpx["cohorts"].items():
        project = Path(cohort["root"])
        source_list = [project / item["path"] for item in cohort["files"]]
        variants = [f"{tool}/{workers}" for workers in worker_counts for tool in ("prettiest", "ruff")]
        commands: dict[str, tuple[list[str], Path, dict[str, str]]] = {}
        for workers in worker_counts:
            commands[f"prettiest/{workers}"] = (
                [str(prettiest), "lint", "--provider", "python-native", "--json", "--workspace", str(project)],
                project,
                {**env, "GOMAXPROCS": str(workers)},
            )
            commands[f"ruff/{workers}"] = (
                [str(ruff), "check", "--isolated", "--no-cache", "--select", "E722", "--output-format", "json", *map(str, source_list)],
                project,
                {**env, "RAYON_NUM_THREADS": str(workers)},
            )

        def verify_variant(variant: str, measured: dict[str, object]) -> int:
            tool = variant.split("/", 1)[0]
            if int(measured["exit_code"]) != 0:
                raise RuntimeError(f"{variant} did not complete cleanly: {measured}")
            normalized = python_findings(tool, measured, project)
            if normalized:
                raise RuntimeError(f"unexpected {variant} HTTPX E722 findings: {normalized}")
            return len(normalized)

        cold_runs: dict[str, dict[str, object]] = {}
        warmup_runs = {variant: [] for variant in variants}
        measured_runs = {variant: [] for variant in variants}
        phase_order: dict[str, list[dict[str, object]]] = {
            "unwarmed_process": [], "warmups": [], "samples": []
        }

        for phase, count in (("unwarmed_process", 1), ("warmups", args.warmups), ("samples", args.samples)):
            for round_index in range(count):
                for position, variant in enumerate(rotated_order(variants, round_index)):
                    command, cwd, run_env = commands[variant]
                    measured = timed(command, cwd=cwd, env=run_env)
                    finding_count = verify_variant(variant, measured)
                    measured.update(
                        {
                            "phase": phase,
                            "round": round_index + 1,
                            "position_in_round": position + 1,
                            "runtime_workers": int(variant.split("/", 1)[1]),
                            "warmups_before_sample": 0 if phase == "unwarmed_process" else args.warmups,
                            "os_page_cache_flushed": False,
                            "finding_count": finding_count,
                        }
                    )
                    phase_order[phase].append(
                        {"round": round_index + 1, "variant": variant, "position": position + 1}
                    )
                    if phase == "unwarmed_process":
                        cold_runs[variant] = measured
                    elif phase == "warmups":
                        warmup_runs[variant].append(measured)
                    else:
                        measured_runs[variant].append(measured)

        by_worker: dict[str, object] = {}
        for workers in worker_counts:
            names = {tool: f"{tool}/{workers}" for tool in ("prettiest", "ruff")}
            by_worker[str(workers)] = {
                "runtime_workers": workers,
                "unwarmed_process_samples": {tool: cold_runs[variant] for tool, variant in names.items()},
                "warmup_runs": {tool: warmup_runs[variant] for tool, variant in names.items()},
                "samples": {tool: measured_runs[variant] for tool, variant in names.items()},
                "summaries": {
                    tool: median_summary(measured_runs[variant]) for tool, variant in names.items()
                },
                "interleaving_order": phase_order,
                "exit_semantics": {"prettiest": 0, "ruff": 0},
                "finding_counts": {tool: 0 for tool in names},
                "finding_equivalence": True,
                "scope": "Ruff E722 and native syntax diagnostics over the archive-matched HTTPX corpus; no E722 findings present",
            }
        python_results[label] = by_worker

    terraform_results: dict[str, object] = {}
    terraform_env = {
        **env,
        "TF_CLI_CONFIG_FILE": str(cli_config.resolve()),
        "TF_IN_AUTOMATION": "1",
        "TF_INPUT": "0",
        "CHECKPOINT_DISABLE": "1",
    }
    terraform_commands: dict[str, tuple[list[str], Path, dict[str, str]]] = {}
    terraform_variants: list[str] = []
    for size, fixture in terraform_projects.items():
        project = Path(fixture["root"])
        for tool in ("prettiest", "terraform_validate"):
            variant = f"{size}/{tool}"
            terraform_variants.append(variant)
            if tool == "prettiest":
                command = [
                    str(prettiest), "lint", "--provider", "terraform-hcl", "--workspace",
                    str(project), "--json",
                ]
                run_env = env
            else:
                command = [str(terraform), f"-chdir={project}", "validate", "-json"]
                run_env = terraform_env
            terraform_commands[variant] = (command, project, run_env)

    terraform_raw = {
        size: {tool: [] for tool in ("prettiest", "terraform_validate")}
        for size in terraform_projects
    }
    terraform_cold = {
        size: {} for size in terraform_projects
    }
    terraform_warmups = {
        size: {tool: [] for tool in ("prettiest", "terraform_validate")}
        for size in terraform_projects
    }
    terraform_order = {"unwarmed_process": [], "warmups": [], "samples": []}

    for phase, count in (("unwarmed_process", 1), ("warmups", args.warmups), ("samples", args.samples)):
        for round_index in range(count):
            for position, variant in enumerate(rotated_order(terraform_variants, round_index)):
                size, tool = variant.split("/", 1)
                command, cwd, run_env = terraform_commands[variant]
                measured = timed(command, cwd=cwd, env=run_env)
                check_exit(measured, 1, f"{variant} {phase}")
                normalized = terraform_findings(tool, str(measured["stdout"]), cwd)
                expected_rules = {"terraform/duplicate-output", "terraform/duplicate-variable"}
                if len(normalized) != 2 or {str(item[0]) for item in normalized} != expected_rules:
                    raise RuntimeError(f"{variant} produced unexpected duplicate findings: {normalized}")
                measured.update(
                    {
                        "phase": phase,
                        "round": round_index + 1,
                        "position_in_round": position + 1,
                        "warmups_before_sample": 0 if phase == "unwarmed_process" else args.warmups,
                        "os_page_cache_flushed": False,
                        "normalized_findings": normalized,
                    }
                )
                terraform_order[phase].append(
                    {"round": round_index + 1, "variant": variant, "position": position + 1}
                )
                if phase == "unwarmed_process":
                    terraform_cold[size][tool] = measured
                elif phase == "warmups":
                    terraform_warmups[size][tool].append(measured)
                else:
                    terraform_raw[size][tool].append(measured)

    for size, fixture in terraform_projects.items():
        project = Path(fixture["root"])
        comparison_phases = {
            "unwarmed_process": {
                tool: [terraform_cold[size][tool]] for tool in ("prettiest", "terraform_validate")
            },
            "warmups": terraform_warmups[size],
            "samples": terraform_raw[size],
        }
        reference_findings = terraform_cold[size]["terraform_validate"]["normalized_findings"]
        equivalent = True
        for phase_results in comparison_phases.values():
            for index in range(len(phase_results["prettiest"])):
                native_findings = phase_results["prettiest"][index]["normalized_findings"]
                upstream_findings = phase_results["terraform_validate"][index]["normalized_findings"]
                if not verify_terraform_match(native_findings, upstream_findings):
                    equivalent = False
                    raise RuntimeError(
                        f"Terraform findings not equivalent at {size} files: {native_findings} != {upstream_findings}"
                    )
        tf_files = sorted(project.glob("*.tf"))
        terraform_results[size] = {
            "fixture": fixture,
            "unwarmed_process_samples": terraform_cold[size],
            "warmup_runs": terraform_warmups[size],
            "samples": terraform_raw[size],
            "summaries": {
                tool: median_summary(terraform_raw[size][tool])
                for tool in ("prettiest", "terraform_validate")
            },
            "interleaving_order": terraform_order,
            "exit_semantics": {"prettiest": 1, "terraform_validate": 1},
            "normalized_native_findings": terraform_cold[size]["prettiest"]["normalized_findings"],
            "normalized_terraform_findings": reference_findings,
            "finding_count_equivalent": len(reference_findings) == 2,
            "finding_span_equivalent": equivalent,
            "post_run_source_manifest_sha256": manifest_hash(tf_files, project),
            "coverage_limit": "duplicate variable/output validation only; not full Terraform semantic or provider validation",
        }

    worker_manifest = workspaces / "httpx" / "full_source_and_tests" / "manifest.json"
    worker_inputs = [
        {"path": str(Path(httpx["cohorts"]["full_source_and_tests"]["root"]) / item["path"]),
         "source": (Path(httpx["cohorts"]["full_source_and_tests"]["root"]) / item["path"]).read_bytes().decode("utf-8")}
        for item in httpx["cohorts"]["full_source_and_tests"]["files"]
    ]
    worker_manifest_bytes = (json.dumps(worker_inputs, separators=(",", ":")) + "\n").encode()
    write_once(worker_manifest, worker_manifest_bytes)
    worker_counts = list(map(int, args.worker_counts.split(",")))
    worker_variants = [str(workers) for workers in worker_counts]
    worker_cold: dict[str, dict[str, object]] = {}
    worker_samples = {str(workers): [] for workers in worker_counts}
    worker_order = {"unwarmed_process": [], "samples": []}
    for phase, count in (("unwarmed_process", 1), ("samples", args.samples)):
        for round_index in range(count):
            for position, worker_text in enumerate(rotated_order(worker_variants, round_index)):
                workers = int(worker_text)
                command = [
                    str(worker_binary), "--manifest", str(worker_manifest), "--workers", str(workers),
                    "--warmups", "0" if phase == "unwarmed_process" else str(args.warmups),
                    "--samples", "1",
                ]
                measured = timed(command, cwd=Path.cwd(), env={**env, "GOMAXPROCS": str(workers)})
                check_exit(measured, 0, f"scratch lint worker harness workers={workers}")
                payload = json.loads(str(measured["stdout"]))
                if not payload["all_samples_match_serial"] or payload["input_files"] != 60:
                    raise RuntimeError(f"scratch worker harness lost equality: {payload}")
                measured.update(
                    {
                        "phase": phase,
                        "round": round_index + 1,
                        "position_in_round": position + 1,
                        "runtime_workers": workers,
                        "warmups_before_timed_sample": payload["warmups"],
                        "os_page_cache_flushed": False,
                        "harness_report": payload,
                    }
                )
                worker_order[phase].append(
                    {"round": round_index + 1, "workers": workers, "position": position + 1}
                )
                if phase == "unwarmed_process":
                    worker_cold[worker_text] = measured
                else:
                    worker_samples[worker_text].append(measured)

    worker_results: dict[str, object] = {}
    for worker_text in worker_variants:
        samples_for_worker = worker_samples[worker_text]
        worker_results[worker_text] = {
            "runtime_workers": int(worker_text),
            "unwarmed_process_sample": worker_cold[worker_text],
            "warm_process_samples": samples_for_worker,
            "summary": median_summary(samples_for_worker),
            "median_in_process_wall_ms": statistics.median(
                float(item["harness_report"]["samples"][0]["wall_ms"])
                for item in samples_for_worker
            ),
            "median_serial_reference_wall_ms": statistics.median(
                float(item["harness_report"]["serial_reference_wall_ms"])
                for item in samples_for_worker
            ),
            "ordered_findings_sha256": samples_for_worker[0]["harness_report"]["samples"][0]["ordered_findings_sha256"],
            "interleaving_order": worker_order,
            "scope": "in-process GoTreeSitter Python.Lint over preloaded HTTPX source; research-only bounded worker harness, not the CLI implementation",
        }

    environment = {
        "date": "2026-11-29",
        "platform": platform.platform(),
        "architecture": platform.machine(),
        "logical_cpu_count": os.cpu_count(),
        "load_average_at_capture_start": load_average_at_capture_start,
        "python": platform.python_version(),
        "go": command_version(["/opt/homebrew/bin/go", "version"], cwd=Path.cwd(), env=env),
        "ruff_version": command_version([str(ruff), "--version"], cwd=Path.cwd(), env=env),
        "terraform_version": command_version([str(terraform), "version"], cwd=Path.cwd(), env=terraform_env),
        "prettiest_sha256": file_digest(prettiest),
        "ruff_sha256": file_digest(ruff),
        "terraform_sha256": file_digest(terraform),
        "terraform_release_archive_sha256": terraform_archive_sha256,
        "terraform_release_sums_sha256": file_digest(terraform_sums),
        "terraform_release_checksum_verified": True,
        "terraform_release_url": "https://releases.hashicorp.com/terraform/1.15.8/",
        "scratch_harness_sha256": file_digest(worker_binary),
        "scratch_harness_source_sha256": file_digest(Path(__file__).resolve().parent / "lintworkers" / "main.go"),
        "python_lint_source_sha256": file_digest(Path("internal/python/lint.go")),
        "native_cli_lint_source_sha256": file_digest(Path("internal/lint/native.go")),
        "terraform_lint_source_sha256": file_digest(Path("internal/lint/terraform.go")),
        "prettiest_path": str(prettiest),
        "ruff_path": str(ruff),
        "terraform_path": str(terraform),
        "scratch_harness_path": str(worker_binary),
        "scratch_root": str(scratch),
        "scratch_workspaces_root": str(workspaces),
        "python_positive_fixture": str(python_fixture),
        "python_positive_fixture_sha256": file_digest(python_fixture),
        "python_positive_fixture_native_exit": native_fixture["exit_code"],
        "python_positive_fixture_ruff_exit": ruff_fixture["exit_code"],
        "python_positive_fixture_native_findings": native_fixture_findings,
        "python_positive_fixture_ruff_findings": ruff_fixture_findings,
        "python_positive_fixture_findings_equal": native_fixture_findings == ruff_fixture_findings,
        "python_positive_fixture_samples": {"prettiest": native_fixture, "ruff": ruff_fixture},
        "httpx_archive_verification": httpx_verification,
        "httpx_archive_verification_sha256": file_digest(verification_path),
        "httpx_archive_file_sha256": httpx_verification["archive_sha256"],
        "warmup_note": "Warm samples are fresh processes following explicit untimed warmups. No OS page-cache flush was performed; no result claims a cold filesystem.",
        "comparison_order_note": "Native and upstream launches are interleaved by round; concurrency variants are run serially to avoid adding artificial contention.",
        "source_integrity": {
            "httpx_source_manifest_unchanged": manifest_hash(source_files(Path(httpx["source_root"])), Path(httpx["source_root"]))
            == httpx["ordered_manifest_sha256"],
            "httpx_staged_manifests_unchanged": {
                label: manifest_hash(
                    [Path(cohort["root"]) / item["path"] for item in cohort["files"]],
                    Path(cohort["root"]),
                )
                == cohort["ordered_manifest_sha256"]
                for label, cohort in httpx["cohorts"].items()
            },
            "terraform_source_manifests_unchanged": {
                size: manifest_hash(
                    sorted(Path(fixture["root"]).glob("*.tf")), Path(fixture["root"])
                )
                == fixture["ordered_manifest_sha256"]
                for size, fixture in terraform_projects.items()
            },
        },
        "load_average_at_capture_end": os.getloadavg(),
    }
    report = {
        "schema_version": 1,
        "environment": environment,
        "python_corpus": httpx,
        "python_scaling": python_results,
        "scratch_python_workers": worker_results,
        "terraform_projects": terraform_projects,
        "terraform_scaling": terraform_results,
    }
    output = args.output.resolve() if args.output else evidence / "lint-scaling-raw.json"
    write_once(output, (json.dumps(report, indent=2, sort_keys=True) + "\n").encode())
    print(json.dumps({"output": str(output), "prettiest_sha256": environment["prettiest_sha256"], "python_cohorts": list(python_results), "terraform_file_sizes": list(terraform_results), "worker_counts": list(worker_results)}, indent=2))


if __name__ == "__main__":
    main()
