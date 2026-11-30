"""Compare fresh CLI launches on the recorded diagnostic fixtures."""

import argparse
import json
import shutil
import statistics
import subprocess
import tempfile
import time
from pathlib import Path


def candidate_findings(payload):
    (report,) = payload
    if (
        not report["providers"]
        or report["providerFailures"]
        or not all(p["completed"] for p in report["providers"])
    ):
        raise ValueError("incomplete Prettiest report")
    return sorted(
        (
            f["rule"],
            f.get("severity", ""),
            f["line"],
            f.get("endLine", 0),
            Path(f["path"]).name,
            f["column"],
            f.get("endColumn", 0),
        )
        for f in report["findings"]
    )


def ruff_findings(payload):
    return sorted(
        (
            f["code"],
            f["severity"],
            f["location"]["row"],
            f["end_location"]["row"],
            "handlers.py" if f["filename"] == "-" else Path(f["filename"]).name,
            f["location"]["column"],
            f["end_location"]["column"],
        )
        for f in payload
    )


def terraform_findings(payload):
    rules = {
        "Duplicate output definition": "terraform/duplicate-output",
        "Duplicate variable declaration": "terraform/duplicate-variable",
    }
    return sorted(
        (
            rules[f["summary"]],
            f["severity"],
            f["range"]["start"]["line"],
            f["range"]["end"]["line"],
            f["range"]["filename"],
            f["range"]["start"]["column"],
            f["range"]["end"]["column"],
        )
        for f in payload["diagnostics"]
    )


def eslint_findings(payload):
    return sorted(
        (
            f["ruleId"],
            {1: "warning", 2: "error"}[f["severity"]],
            f["line"],
            f["endLine"],
            Path(report["filePath"]).name,
            f["column"],
            f["endColumn"],
        )
        for report in payload
        for f in report["messages"]
    )


def golangci_findings(payload):
    return sorted(
        (
            f["FromLinter"],
            f["Severity"],
            f["Pos"]["Line"],
            0,
            Path(f["Pos"]["Filename"]).name,
            f["Pos"]["Column"],
            0,
        )
        for f in payload["Issues"]
    )


def measure(name, commands, normalize, golden, samples, warmups, cwd=None):
    times = [[], []]
    expected = normalize(json.loads(golden.read_bytes()))
    for iteration in range(-warmups, samples):
        for side in [0, 1] if iteration % 2 == 0 else [1, 0]:
            start = time.perf_counter_ns()
            result = subprocess.run(
                commands[side], check=False, capture_output=True, timeout=30, cwd=cwd
            )
            elapsed = (time.perf_counter_ns() - start) / 1e6
            if result.returncode != 1:
                raise ValueError(
                    f"{name}: {commands[side]} returned {result.returncode}: {result.stderr!r}"
                )
            report = json.loads(result.stdout)
            findings = normalize(report) if side else candidate_findings(report)
            if normalize is terraform_findings and side == 0:
                # Terraform highlights the block header. Prettiest highlights the name.
                valid = len(findings) == len(expected) and all(
                    got[:5] == want[:5] and want[5] <= got[5] < got[6] <= want[6]
                    for got, want in zip(findings, expected)
                )
            else:
                valid = findings == expected
            if not valid:
                raise ValueError(f"{name}: findings {findings} do not match {expected}")
            if iteration >= 0:
                times[side].append(elapsed)
    candidate, upstream = map(statistics.median, times)
    print(
        f"{name}: Prettiest {candidate:.2f} ms, upstream {upstream:.2f} ms, ratio {candidate / upstream:.2f}"
    )


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", required=True, type=Path)
    parser.add_argument(
        "--companions",
        action="store_true",
        help="also measure adapter overhead with eslint and golangci-lint on PATH",
    )
    parser.add_argument("--ruff", default="ruff")
    parser.add_argument("--terraform", default="terraform")
    parser.add_argument("--samples", type=int, default=9)
    parser.add_argument("--warmups", type=int, default=2)
    args = parser.parse_args()
    if args.samples < 3 or args.warmups < 0:
        parser.error("use at least three samples and nonnegative warmups")
    binary = str(args.binary.resolve(strict=True))
    root = Path(__file__).resolve().parents[1]
    python = root / "internal/python/testdata/ruff/handlers.py"
    module = root / "internal/lint/testdata/terraform-duplicate"
    measure(
        "Ruff E722",
        [
            [binary, "lint", "--provider", "python-native", "--json", python],
            [
                args.ruff,
                "check",
                "--isolated",
                "--no-cache",
                "--select",
                "E722",
                "--output-format",
                "json",
                python,
            ],
        ],
        ruff_findings,
        python.with_suffix(".json"),
        args.samples,
        args.warmups,
    )
    measure(
        "Terraform duplicates",
        [
            [
                binary,
                "lint",
                "--provider",
                "terraform-hcl",
                "--workspace",
                module,
                "--json",
            ],
            [args.terraform, f"-chdir={module}", "validate", "-json"],
        ],
        terraform_findings,
        module / "validate.json",
        args.samples,
        args.warmups,
    )

    if args.companions:
        fixtures = root / "internal/lint/testdata/companions"
        with tempfile.TemporaryDirectory() as tmp:
            project = Path(tmp).resolve()
            shutil.copyfile(fixtures / "check.go.txt", project / "check.go")
            shutil.copyfile(fixtures / "sample.js", project / "sample.js")
            (project / "go.mod").write_text("module example.org/fixture\n\ngo 1.27\n")
            (project / "package.json").write_text('{"private":true}\n')
            (project / "eslint.config.mjs").write_text(
                'export default [{rules: {"no-debugger":"error"}}];\n'
            )
            measure(
                "ESLint adapter",
                [
                    [
                        binary,
                        "lint",
                        "--provider",
                        "eslint",
                        "--json",
                        project / "sample.js",
                    ],
                    ["eslint", "-f", "json", "sample.js"],
                ],
                eslint_findings,
                fixtures / "eslint.json",
                args.samples,
                args.warmups,
                project,
            )
            measure(
                "golangci-lint adapter",
                [
                    [
                        binary,
                        "lint",
                        "--provider",
                        "golangci-lint",
                        "--workspace",
                        project,
                        "--json",
                    ],
                    [
                        "golangci-lint",
                        "run",
                        "--no-config",
                        "--modules-download-mode=readonly",
                        "--output.json.path=stdout",
                        "--output.text.path=stderr",
                        "--uniq-by-line=false",
                        "--show-stats=false",
                        "--path-mode=abs",
                        "./...",
                    ],
                ],
                golangci_findings,
                fixtures / "golangci.json",
                args.samples,
                args.warmups,
                project,
            )


if __name__ == "__main__":
    main()
