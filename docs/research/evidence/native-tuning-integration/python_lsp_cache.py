#!/usr/bin/env python3
"""Compare Python LSP formatting with and without retained snapshot edits."""

import argparse
import hashlib
import json
import os
import pathlib
import platform
import statistics
import subprocess
import time


def read_exact(stream, length):
    chunks = []
    remaining = length
    while remaining:
        chunk = stream.read(remaining)
        if not chunk:
            raise RuntimeError("LSP output ended before the frame was complete")
        chunks.append(chunk)
        remaining -= len(chunk)
    return b"".join(chunks)


def send(process, value):
    body = json.dumps(value, separators=(",", ":")).encode()
    process.stdin.write(
        b"Content-Length: " + str(len(body)).encode() + b"\r\n\r\n" + body
    )


def receive(process):
    headers = {}
    while True:
        line = process.stdout.readline()
        if line in (b"\r\n", b"\n"):
            break
        if not line:
            raise RuntimeError("LSP output closed before the frame header")
        key, value = line.decode().split(":", 1)
        headers[key.lower()] = value.strip()
    return json.loads(read_exact(process.stdout, int(headers["content-length"])))


def wait_for_id(process, wanted):
    while True:
        frame = receive(process)
        if frame.get("id") == wanted:
            return frame


def format_once(process, uri, identifier):
    start = time.perf_counter_ns()
    send(
        process,
        {
            "jsonrpc": "2.0",
            "id": identifier,
            "method": "textDocument/formatting",
            "params": {
                "textDocument": {"uri": uri},
                "options": {"tabSize": 4, "insertSpaces": True},
            },
        },
    )
    response = wait_for_id(process, identifier)
    if "error" in response:
        raise RuntimeError(f"formatting request failed: {response['error']}")
    return (time.perf_counter_ns() - start) / 1e6, response["result"]


def run(binary, source, request_count):
    process = subprocess.Popen(
        [str(binary), "lsp"],
        stdin=subprocess.PIPE,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        bufsize=0,
    )
    uri = "file:///workspace/httpx/_client.py"
    try:
        send(
            process,
            {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "initialize",
                "params": {
                    "capabilities": {
                        "textDocument": {"publishDiagnostics": {"versionSupport": True}}
                    }
                },
            },
        )
        if "error" in wait_for_id(process, 1):
            raise RuntimeError("LSP initialization failed")
        send(process, {"jsonrpc": "2.0", "method": "initialized"})
        send(
            process,
            {
                "jsonrpc": "2.0",
                "method": "textDocument/didOpen",
                "params": {
                    "textDocument": {
                        "uri": uri,
                        "languageId": "python",
                        "version": 1,
                        "text": source,
                    }
                },
            },
        )
        while True:
            frame = receive(process)
            if frame.get("method") == "textDocument/publishDiagnostics" and frame[
                "params"
            ]["uri"] == uri:
                open_diagnostics = frame["params"]["diagnostics"]
                break

        timings = []
        first_result = None
        for identifier in range(2, request_count + 2):
            elapsed, result = format_once(process, uri, identifier)
            timings.append(elapsed)
            if first_result is None:
                first_result = result
            elif result != first_result:
                raise RuntimeError("formatting results changed within one snapshot")
        if (
            len(first_result) != 1
            or "cache_probe = 1" not in first_result[0]["newText"]
        ):
            raise RuntimeError("fixture did not produce its expected whitespace edit")

        updated_source = source.replace("cache_probe=1", "cache_probe=2", 1)
        if updated_source == source:
            raise RuntimeError("fixture source does not contain the cache probe")
        send(
            process,
            {
                "jsonrpc": "2.0",
                "method": "textDocument/didChange",
                "params": {
                    "textDocument": {"uri": uri, "version": 2},
                    "contentChanges": [{"text": updated_source}],
                },
            },
        )
        while True:
            frame = receive(process)
            if (
                frame.get("method") == "textDocument/publishDiagnostics"
                and frame["params"]["uri"] == uri
                and frame["params"].get("version") == 2
            ):
                change_diagnostics = frame["params"]["diagnostics"]
                break
        changed_ms, changed_result = format_once(process, uri, request_count + 10)
        if (
            len(changed_result) != 1
            or "cache_probe = 2" not in changed_result[0]["newText"]
        ):
            raise RuntimeError("formatting reused an edit from the prior document version")
        repeated_ms, repeated_result = format_once(process, uri, request_count + 11)
        if repeated_result != changed_result:
            raise RuntimeError("formatting result changed after a same-version repeat")

        shutdown_id = request_count + 12
        send(
            process,
            {"jsonrpc": "2.0", "id": shutdown_id, "method": "shutdown", "params": None},
        )
        wait_for_id(process, shutdown_id)
        send(process, {"jsonrpc": "2.0", "method": "exit"})
        process.stdin.close()
        process.stdout.read()
        _, status, usage = os.wait4(process.pid, 0)
        process.returncode = os.waitstatus_to_exitcode(status)
        if process.returncode != 0:
            raise RuntimeError(process.stderr.read().decode())

        ordered = sorted(timings)
        percentile95 = ordered[int(0.95 * (len(ordered) - 1))]
        rss_divisor = 1024 * 1024 if platform.system() == "Darwin" else 1024
        return {
            "binary": binary.name,
            "requests": request_count,
            "response_consistent": True,
            "edit_sha256_by_version": [
                hashlib.sha256(json.dumps(edits, sort_keys=True).encode()).hexdigest()
                for edits in (first_result, changed_result)
            ],
            "didopen_diagnostics": len(open_diagnostics),
            "didchange_diagnostics": len(change_diagnostics),
            "response_ms_first": round(timings[0], 3),
            "response_ms_median": round(statistics.median(timings), 3),
            "response_ms_p95": round(percentile95, 3),
            "response_ms_last": round(timings[-1], 3),
            "after_change_ms": round(changed_ms, 3),
            "post_change_repeat_ms": round(repeated_ms, 3),
            "edit_invalidation_verified": True,
            "child_cpu_ms": round((usage.ru_utime + usage.ru_stime) * 1000, 2),
            "peak_rss_mib": round(usage.ru_maxrss / rss_divisor, 2),
            "source_bytes": len(source.encode()),
            "edit_bytes": len(first_result[0]["newText"].encode()),
        }
    finally:
        if process.poll() is None:
            process.kill()
            process.wait()


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--control", type=pathlib.Path, required=True)
    parser.add_argument("--candidate", type=pathlib.Path, required=True)
    parser.add_argument("--source", type=pathlib.Path, required=True)
    parser.add_argument("--requests", type=int, default=40)
    arguments = parser.parse_args()
    original = arguments.source.read_text()
    source = original + "\ncache_probe=1\n"
    runs = []
    orders = (
        (arguments.control, arguments.candidate),
        (arguments.candidate, arguments.control),
    )
    for order in orders:
        for binary in order:
            runs.append(run(binary, source, arguments.requests))
    if any(row["edit_sha256_by_version"] != runs[0]["edit_sha256_by_version"] for row in runs):
        raise RuntimeError("control and candidate returned different formatting edits")
    print(
        json.dumps(
            {
                "platform": platform.platform(),
                "source": str(arguments.source),
                "source_sha256": digest(arguments.source),
                "control_sha256": digest(arguments.control),
                "candidate_sha256": digest(arguments.candidate),
                "runs": runs,
            },
            sort_keys=True,
        )
    )


if __name__ == "__main__":
    main()
