"""Compare serial and bounded parallel Go report checks with gofmt."""

import argparse
import csv
import json
import os
import random
import subprocess
import sys
import tempfile
import time
from pathlib import Path


def source_files(goroot):
    return sorted(
        path
        for group in ("go", "net", "encoding", "compress")
        for path in (goroot / "src" / group).rglob("*.go")
        if "testdata" not in path.parts
        and not path.name.startswith(("_", "."))
        and path.is_file()
        and not path.is_symlink()
    )


def invoke(arguments):
    with tempfile.TemporaryFile() as stdout, tempfile.TemporaryFile() as stderr:
        started = time.perf_counter_ns()
        process = subprocess.Popen(arguments, stdout=stdout, stderr=stderr)
        _, status, usage = os.wait4(process.pid, 0)
        exit_code = os.waitstatus_to_exitcode(status)
        process.returncode = exit_code
        wall_ms = (time.perf_counter_ns() - started) / 1_000_000
        stdout.seek(0)
        stderr.seek(0)
        result = (exit_code, stdout.read(), stderr.read())
        mib = 1_048_576 if sys.platform == "darwin" else 1_024
        metrics = (
            usage.ru_maxrss / mib,
            1_000 * (usage.ru_utime + usage.ru_stime),
            wall_ms,
        )
        return result, metrics


def reported_paths(variant, result):
    exit_code, stdout, stderr = result
    if variant == "gofmt":
        if exit_code != 0 or stderr:
            raise ValueError(f"gofmt returned {exit_code}: {stderr[:200]!r}")
        return stdout.splitlines()

    if stdout:
        raise ValueError(f"{variant} wrote unexpected stdout: {stdout[:200]!r}")
    paths = []
    suffix = b" needs formatting"
    for line in stderr.splitlines():
        if not line.endswith(suffix):
            raise ValueError(f"{variant} wrote unexpected stderr: {line[:200]!r}")
        paths.append(os.fsencode(json.loads(line[: -len(suffix)])))
    expected_exit = int(bool(paths))
    if exit_code != expected_exit:
        raise ValueError(f"{variant} returned {exit_code}, expected {expected_exit}")
    return paths


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--binary", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--rounds", type=int, default=7)
    args = parser.parse_args()
    if args.rounds < 1:
        parser.error("--rounds must be at least 1")

    goroot = Path(subprocess.check_output(["go", "env", "GOROOT"], text=True).strip())
    files = source_files(goroot)
    variants = {
        "serial": [str(args.binary), "format"],
        "workers3": [str(args.binary), "format", "--workers=3"],
        "gofmt": [str(goroot / "bin" / "gofmt"), "-l"],
    }
    randomizer = random.Random(2911)
    expected_paths = None

    args.output.parent.mkdir(parents=True, exist_ok=True)
    with args.output.open("w", newline="") as output:
        rows = csv.writer(output, lineterminator="\n")
        rows.writerow(
            ["variant", "round", "exit_code", "peak_rss_mib", "cpu_ms", "wall_ms", "changed_files"]
        )
        warmup_order = list(variants)
        randomizer.shuffle(warmup_order)
        for variant in warmup_order:
            result, _ = invoke([*variants[variant], *(str(path) for path in files)])
            paths = reported_paths(variant, result)
            if expected_paths is None:
                expected_paths = paths
            elif paths != expected_paths:
                raise ValueError(f"{variant} changed-path order differs during warmup")

        for round_index in range(args.rounds):
            order = list(variants)
            randomizer.shuffle(order)
            for variant in order:
                result, metrics = invoke([*variants[variant], *(str(path) for path in files)])
                paths = reported_paths(variant, result)
                if expected_paths is None:
                    expected_paths = paths
                elif paths != expected_paths:
                    raise ValueError(f"{variant} changed-path order differs in round {round_index}")
                rows.writerow([variant, round_index, result[0], *metrics, len(paths)])
                output.flush()

    print(f"files={len(files)} bytes={sum(path.stat().st_size for path in files)} changed={len(expected_paths)}")
    print(f"raw measurements saved to {args.output}")


if __name__ == "__main__":
    main()
