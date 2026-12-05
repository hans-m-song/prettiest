#!/usr/bin/env python3
"""Interleave fresh-process grammar-load and CLI measurements on macOS."""

import argparse
import csv
import os
import random
import statistics
import sys
import time


def parse_args():
    parser = argparse.ArgumentParser()
    parser.add_argument("--baseline", required=True, help="gzip/read-all CLI binary")
    parser.add_argument("--stream", required=True, help="streamed gzip+gob CLI binary")
    parser.add_argument("--raw-gob", required=True, help="raw-gob CLI binary")
    parser.add_argument("--load-baseline", required=True, help="baseline Language() harness")
    parser.add_argument("--load-stream", required=True, help="stream Language() harness")
    parser.add_argument("--load-raw-gob", required=True, help="raw-gob Language() harness")
    parser.add_argument("--swift-corpus", required=True, help="27.8 KB Swift corpus fixture")
    parser.add_argument("--output", default="measurements.csv")
    parser.add_argument("--samples", type=int, default=10)
    parser.add_argument("--warmups", type=int, default=1)
    parser.add_argument("--seed", type=int, default=20261129)
    return parser.parse_args()


def run_once(binary, args, payload):
    binary = os.path.abspath(binary)
    read_fd, write_fd = os.pipe()
    output_read_fd, output_write_fd = os.pipe()
    devnull = os.open(os.devnull, os.O_WRONLY)
    started = time.perf_counter_ns()
    pid = os.fork()
    if pid == 0:
        os.dup2(read_fd, 0)
        os.dup2(output_write_fd, 1)
        os.dup2(devnull, 2)
        os.close(read_fd)
        os.close(write_fd)
        os.close(output_read_fd)
        os.close(output_write_fd)
        os.close(devnull)
        os.execv(binary, [binary] + args)

    os.close(read_fd)
    os.close(output_write_fd)
    if payload:
        os.write(write_fd, payload)
    os.close(write_fd)
    _, status, usage = os.wait4(pid, 0)
    chunks = []
    while True:
        chunk = os.read(output_read_fd, 4096)
        if not chunk:
            break
        chunks.append(chunk)
    os.close(output_read_fd)
    os.close(devnull)

    elapsed_ms = (time.perf_counter_ns() - started) / 1e6
    output = b"".join(chunks).decode("utf-8", "replace").strip().replace("\n", "|")
    return {
        "wall_ms": elapsed_ms,
        "user_ms": usage.ru_utime * 1000,
        "sys_ms": usage.ru_stime * 1000,
        "rss_mib": usage.ru_maxrss / (1024 * 1024),
        "exit": os.waitstatus_to_exitcode(status),
        "stdout": output,
    }


def main():
    if sys.platform != "darwin":
        raise SystemExit("ru_maxrss conversion in this driver expects macOS")
    options = parse_args()
    variants = {
        "baseline": (options.baseline, options.load_baseline),
        "stream": (options.stream, options.load_stream),
        "raw-gob": (options.raw_gob, options.load_raw_gob),
    }
    corpus = os.path.abspath(options.swift_corpus)
    cases = []
    for variant, (binary, loader) in variants.items():
        cases.extend(
            [
                ("swift_load", variant, loader, [], b""),
                (
                    "swift_cli",
                    variant,
                    binary,
                    ["format", "--language", "swift"],
                    b"let answer: Int = 42\n",
                ),
                (
                    "swift_corpus",
                    variant,
                    binary,
                    ["format", "--language", "swift", corpus],
                    b"",
                ),
                (
                    "python_cli",
                    variant,
                    binary,
                    ["format", "--language", "python"],
                    b"def f(x):\n    return x + 1\n",
                ),
            ]
        )

    rng = random.Random(options.seed)
    rows = []
    for round_index in range(options.warmups + options.samples):
        order = list(cases)
        rng.shuffle(order)
        for case, variant, binary, command, payload in order:
            measured = run_once(binary, command, payload)
            rows.append(
                {
                    "case": case,
                    "variant": variant,
                    "round": round_index,
                    **measured,
                }
            )

    with open(options.output, "w", newline="") as result_file:
        writer = csv.DictWriter(result_file, fieldnames=list(rows[0]))
        writer.writeheader()
        writer.writerows(rows)

    for case in sorted({row["case"] for row in rows}):
        for variant in ("baseline", "stream", "raw-gob"):
            sample = [
                row
                for row in rows
                if row["case"] == case
                and row["variant"] == variant
                and int(row["round"]) >= options.warmups
            ]
            median = lambda field: statistics.median(row[field] for row in sample)
            cpu_ms = median("user_ms") + median("sys_ms")
            exits = sorted({row["exit"] for row in sample})
            print(
                f"{case},{variant},n={len(sample)},"
                f"wall={median('wall_ms'):.2f}ms,cpu={cpu_ms:.2f}ms,"
                f"rss={median('rss_mib'):.2f}MiB,exit={exits}"
            )


if __name__ == "__main__":
    main()
