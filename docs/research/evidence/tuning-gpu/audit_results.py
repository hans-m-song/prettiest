#!/usr/bin/env python3
"""Cross-check saved Go and Metal sweep records for equal work and counts."""

import json
import sys
from pathlib import Path


def fail(message: str) -> None:
    raise SystemExit(message)


def load(path: Path) -> dict:
    with path.open() as source:
        return json.load(source)


def main() -> None:
    if len(sys.argv) != 2:
        fail("usage: audit_results.py RESULTS_DIRECTORY")
    directory = Path(sys.argv[1])
    cases = []
    cpu_paths = sorted(directory.glob("cpu_*.json"))
    if not cpu_paths:
        fail(f"no cpu_*.json files in {directory}")

    for cpu_path in cpu_paths:
        suffix = cpu_path.name.removeprefix("cpu_")
        metal_path = directory / f"metal_{suffix}"
        if not metal_path.exists():
            fail(f"missing Metal result for {cpu_path.name}: {metal_path.name}")
        cpu = load(cpu_path)
        metal = load(metal_path)
        if cpu["inputs"] != metal["input"]:
            fail(f"source path, byte count, or SHA-256 differs for {suffix}")
        if cpu["dataset_bytes"] != metal["dataset_bytes"]:
            fail(f"dataset byte count differs for {suffix}")
        if cpu["expected_quotes"] != metal["expected_quotes"]:
            fail(f"scalar oracle quote count differs for {suffix}")
        if not cpu["oracle_verified"] or not metal["oracle_verified"]:
            fail(f"top-level oracle flag is false for {suffix}")

        cpu_workers = {item["workers"]: item for item in cpu["worker_batches"]}
        gpu_configs = metal["results"]
        if not gpu_configs:
            fail(f"no GPU configurations in {suffix}")
        observed_workers = set()
        for config in gpu_configs:
            workers = config["workers"]
            observed_workers.add(workers)
            if workers not in cpu_workers:
                fail(f"CPU result lacks {workers} workers for {suffix}")
            cpu_window = cpu_workers[workers]
            if (config["min_window_bytes"], config["max_window_bytes"]) != (
                cpu_window["window_bytes_min"],
                cpu_window["window_bytes_max"],
            ):
                fail(f"CPU and GPU windows differ for {suffix}, {workers} workers")
            if config["bytes_in_flight_per_batch"] != cpu["dataset_bytes"]:
                fail(f"GPU byte work differs from CPU batch for {suffix}")
            if config["expected_quotes"] != cpu["expected_quotes"]:
                fail(f"GPU expected count differs from CPU for {suffix}")
            if not all(sample["correct"] and sample["actual_quotes"] == cpu["expected_quotes"] for sample in config["samples"]):
                fail(f"GPU sample count failed oracle for {suffix}")
            if config["oracle_verified_samples"] != metal["samples_per_configuration"] + metal["warmups_per_configuration"]:
                fail(f"GPU verified-sample count differs for {suffix}")

        if not observed_workers.issubset(cpu_workers):
            fail(f"CPU result lacks one or more GPU worker counts for {suffix}")

        cases.append(
            {
                "case": suffix.removesuffix(".json"),
                "dataset_bytes": cpu["dataset_bytes"],
                "expected_quotes": cpu["expected_quotes"],
                "input_sha256": [item["sha256"] for item in cpu["inputs"]],
                "go_version": cpu["go_version"],
                "metal_device": metal["device"],
                "cpu_peak_rss_bytes": cpu["peak_rss_bytes_after_all_methods"],
                "metal_peak_rss_start_bytes": metal["peak_rss_at_start_bytes"],
                "metal_peak_rss_end_bytes": metal["peak_rss_at_end_bytes"],
                "cpu_serial_median_ns": cpu["serial_bytes_count_median_ns_per_call"],
                "cpu_worker_batches": [
                    {
                        "workers": item["workers"],
                        "window_bytes_min": item["window_bytes_min"],
                        "window_bytes_max": item["window_bytes_max"],
                        "median_ns_per_batch": item["median_ns_per_batch"],
                        "effective_bytes_per_second": item["effective_bytes_per_second"],
                    }
                    for item in cpu["worker_batches"]
                ],
                "metal_configurations": [
                    {
                        "kernel": item["kernel"],
                        "work_bytes_per_thread": item["work_bytes_per_thread"],
                        "threadgroup_width": item.get("threadgroup_width", metal.get("threadgroup_width")),
                        "workers": item["workers"],
                        "mode": item["mode"],
                        "min_window_bytes": item["min_window_bytes"],
                        "max_window_bytes": item["max_window_bytes"],
                        "batch_median_ns": item["batch_median_ns"],
                        "upload_median_ns": item["upload_median_ns"],
                        "submit_wait_and_reduce_median_ns": item["submit_wait_and_reduce_median_ns"],
                        "gpu_span_median_ns": item["gpu_span_median_ns"],
                        "effective_bytes_per_second": item["effective_bytes_per_second"],
                        "input_buffer_bytes_total": item["input_buffer_bytes_total"],
                        "output_buffer_bytes_total": item["output_buffer_bytes_total"],
                        "retained_buffer_bytes_total": item["retained_buffer_bytes_total"],
                    }
                    for item in gpu_configs
                ],
            }
        )

    summary = {
        "all_input_hashes_match": True,
        "all_work_bytes_match": True,
        "all_cpu_and_gpu_counts_match_scalar_oracle": True,
        "cases": cases,
    }
    print(json.dumps(summary, indent=2, sort_keys=True))


if __name__ == "__main__":
    main()
