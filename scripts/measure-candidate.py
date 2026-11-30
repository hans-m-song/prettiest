#!/usr/bin/env python3
"""Collect short-run, performance-only measurements for a candidate binary.

Usage: python3 scripts/measure-candidate.py --binary PATH --output FILE

This is not a correctness or conformance test. It records candidate outputs and
diagnostics for human inspection; a handful of warm-cache samples cannot
establish broad compatibility or representative release performance. By
default macOS ``/usr/bin/time -l`` samples process peak RSS. Use ``--no-memory``
when those process metrics are unavailable.

Read-only format status 1 means changes are needed under the D19 CLI contract;
status 0 is also accepted for unchanged input and retained older candidates.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import math
import os
import platform
import re
import selectors
import signal
import statistics
import subprocess
import sys
import tempfile
import threading
import time
from pathlib import Path

MAX_HEADER = 8 << 10
MAX_BODY = 16 << 20
MAX_CAPTURE = 128 << 20
WAIT_SECONDS = 30
CHILD_ENV = {"LANG": "C", "LC_ALL": "C"}
PROTECTED = {".aws", ".config", ".gcp", ".oci", ".ssh", "secrets.yaml"}
URI = "untitled:prettiest-m06-candidate.json"


class MeasurementFailure(Exception):
    pass


def now_ns() -> int:
    try:
        return time.perf_counter_ns()
    except Exception as exc:
        raise MeasurementFailure(f"monotonic clock failed: {exc}") from exc


def timed(operation):
    start = now_ns()
    value = operation()
    elapsed = now_ns() - start
    if elapsed < 0:
        raise MeasurementFailure("monotonic clock moved backwards")
    return elapsed / 1_000_000, value


def digest(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def summary(values: list[float | int]) -> dict:
    ordered = sorted(values)
    rank = max(1, math.ceil(0.95 * len(ordered)))
    return {
        "median": statistics.median(ordered),
        "p95_nearest_rank": ordered[rank - 1],
        "p95_method": "nearest rank",
        "samples": len(ordered),
    }


def row(index: int) -> dict:
    return {
        "id": index,
        "active": index % 2 == 0,
        "name": f"record {index} e\u0301\u754c\U0001f469\u200d\U0001f4bb",
        "values": [index, index + 1, index + 2],
        "nested": {"a": 1, "b": "text", "items": [{"key": "record", "value": index}]},
    }


def fixture(head: int) -> bytes:
    value = {"head": head, "tail": [row(i) for i in range(256)]}
    return json.dumps(value, ensure_ascii=False, separators=(",", ":")).encode("utf-8")


def protected(path: Path) -> bool:
    return any(
        part.lower() in PROTECTED or part.lower().startswith(".env")
        for part in path.parts
    )


def resolve_path(value: str, label: str, candidate: Path | None = None) -> Path:
    path = Path(value)
    if label == "output" and os.path.lexists(path):
        try:
            if candidate is not None and os.path.samefile(path, candidate):
                raise MeasurementFailure("--output aliases the candidate binary")
        except OSError:
            pass
        raise MeasurementFailure("--output already exists; refusing to overwrite it")
    try:
        resolved = path.resolve(strict=label == "binary")
    except (OSError, RuntimeError) as exc:
        raise MeasurementFailure(f"cannot resolve {label} path: {exc}") from exc
    if protected(resolved):
        raise MeasurementFailure(f"{label} path cannot be inside a protected path")
    return resolved


def group_exists(process: subprocess.Popen) -> bool:
    try:
        os.killpg(process.pid, 0)
        return True
    except ProcessLookupError:
        return False
    except PermissionError:
        return True


def wait_group(process: subprocess.Popen, seconds: float) -> bool:
    deadline = time.monotonic() + seconds
    while True:
        process.poll()  # Reap the directly owned child as soon as it exits.
        if process.returncode is not None and not group_exists(process):
            return True
        if time.monotonic() >= deadline:
            return False
        time.sleep(0.05)


def stop_child(process: subprocess.Popen) -> None:
    try:
        if process.stdin is not None:
            process.stdin.close()
    except (BrokenPipeError, OSError, ValueError):
        pass
    for signum in (signal.SIGINT, signal.SIGTERM, signal.SIGKILL):
        if process.returncode is not None and not group_exists(process):
            return
        try:
            os.killpg(process.pid, signum)
        except ProcessLookupError:
            pass
        except OSError as exc:
            raise MeasurementFailure(f"could not signal owned child process group: {exc}") from exc
        if wait_group(process, 2):
            return
    try:
        process.wait(timeout=1)
    except subprocess.TimeoutExpired:
        pass
    if group_exists(process):
        raise MeasurementFailure("owned child process group survived bounded INT/TERM/KILL cleanup")


def cleanup_child(process: subprocess.Popen) -> None:
    try:
        if process.stdin is not None:
            process.stdin.close()
    except (BrokenPipeError, OSError, ValueError):
        pass
    try:
        process.wait(timeout=2)
    except subprocess.TimeoutExpired:
        pass
    if process.returncode is None or group_exists(process):
        stop_child(process)


def capture(command: list[str], data: bytes, timeout: int = 60) -> tuple[int, bytes, bytes, float]:
    with tempfile.TemporaryFile() as stdout, tempfile.TemporaryFile() as stderr:
        start = now_ns()
        try:
            process = subprocess.Popen(
                command,
                stdin=subprocess.PIPE,
                stdout=stdout,
                stderr=stderr,
                env=CHILD_ENV,
                start_new_session=True,
            )
        except OSError as exc:
            raise MeasurementFailure(f"could not start {command[0]}: {exc}") from exc
        expired = threading.Event()

        def expire() -> None:
            if process.poll() is None or group_exists(process):
                expired.set()
                try:
                    os.killpg(process.pid, signal.SIGKILL)
                except ProcessLookupError:
                    pass

        # POSIX communicate(timeout=...) polls waitpid with sleeps up to 50 ms.
        # A watchdog bounds the process without adding that polling to timing.
        watchdog = threading.Timer(timeout, expire)
        watchdog.daemon = True
        try:
            watchdog.start()
            process.communicate(data)
            finished = now_ns()
        except OSError as exc:
            cleanup_child(process)
            raise MeasurementFailure(f"command I/O failed: {exc}") from exc
        except BaseException:
            cleanup_child(process)
            raise
        finally:
            watchdog.cancel()
            if watchdog.ident is not None:
                watchdog.join()
        # With output redirected to files, communicate() can return while a
        # descendant still owns those files. Stop the group before reading.
        if group_exists(process):
            stop_child(process)
            raise MeasurementFailure(f"command left a running process group: {command[0]}")
        if expired.is_set():
            raise MeasurementFailure(f"command exceeded {timeout}s: {command[0]}")
        elapsed = (finished - start) / 1_000_000
        stdout.seek(0)
        stderr.seek(0)
        output = stdout.read(MAX_CAPTURE + 1)
        errors = stderr.read(MAX_CAPTURE + 1)
        if len(output) > MAX_CAPTURE or len(errors) > MAX_CAPTURE:
            raise MeasurementFailure("child output exceeded the 128 MiB capture limit")
        return process.returncode, output, errors, elapsed


def rss(stderr: bytes) -> int:
    match = re.search(rb"(?m)^\s*(\d+)\s+maximum resident set size\s*$", stderr)
    if match is None:
        raise MeasurementFailure("/usr/bin/time -l did not report maximum resident set size")
    return int(match.group(1))


def wrapper_overhead(samples: int) -> dict:
    direct_command = ["/usr/bin/true"]
    wrapped_command = ["/usr/bin/time", "-l", *direct_command]
    records = []
    for index in range(samples):
        direct_code, _, _, direct_ms = capture(direct_command, b"")
        wrapped_code, _, errors, wrapped_ms = capture(wrapped_command, b"")
        if direct_code != 0 or wrapped_code != 0:
            raise MeasurementFailure("RSS wrapper overhead probe command failed")
        records.append({
            "sample": index + 1,
            "direct_command": direct_command,
            "wrapped_command": wrapped_command,
            "direct_wall_ms": direct_ms,
            "wrapped_wall_ms": wrapped_ms,
            "observed_wrapper_delta_ms": wrapped_ms - direct_ms,
            "wrapped_peak_rss_bytes": rss(errors),
        })
    return {
        "wrapper_command": ["/usr/bin/time", "-l"],
        "control_command": direct_command,
        "raw": records,
        "observed_wrapper_delta_ms": {
            "raw": [record["observed_wrapper_delta_ms"] for record in records],
            **summary([record["observed_wrapper_delta_ms"] for record in records]),
        },
        "interpretation": "paired no-op launch/exit context only; not subtracted from LSP timings",
    }


class LSP:
    def __init__(self, process: subprocess.Popen):
        self.process = process
        self.selector = selectors.DefaultSelector()
        self.selector.register(process.stdout, selectors.EVENT_READ)
        os.set_blocking(process.stdout.fileno(), False)
        os.set_blocking(process.stdin.fileno(), False)
        self.buffer = bytearray()
        self.diagnostics: list[dict] = []

    def send(self, message: dict, deadline: float) -> None:
        body = json.dumps(message, ensure_ascii=False, separators=(",", ":")).encode("utf-8")
        if len(body) > MAX_BODY:
            raise MeasurementFailure("outgoing LSP body exceeds the 16 MiB driver limit")
        frame = f"Content-Length: {len(body)}\r\n\r\n".encode("ascii") + body
        try:
            remaining = memoryview(frame)
            with selectors.DefaultSelector() as writer:
                writer.register(self.process.stdin, selectors.EVENT_WRITE)
                while remaining:
                    timeout = deadline - time.monotonic()
                    if timeout <= 0:
                        raise MeasurementFailure("timed out writing LSP frame")
                    try:
                        written = os.write(self.process.stdin.fileno(), remaining)
                        if written <= 0:
                            raise BrokenPipeError("LSP frame write made no progress")
                        remaining = remaining[written:]
                    except BlockingIOError:
                        if not writer.select(timeout):
                            raise MeasurementFailure("timed out waiting to write LSP frame")
                    except InterruptedError:
                        continue
        except (BrokenPipeError, OSError, ValueError) as exc:
            raise MeasurementFailure(f"LSP stdin closed while sending a frame: {exc}") from exc

    def _frame(self) -> dict | None:
        boundary = self.buffer.find(b"\r\n\r\n")
        if boundary < 0:
            if len(self.buffer) > MAX_HEADER:
                raise MeasurementFailure("LSP header exceeded the 8 KiB driver limit")
            return None
        header_end = boundary + 4
        if header_end > MAX_HEADER:
            raise MeasurementFailure("LSP header exceeded the 8 KiB driver limit")
        try:
            lines = bytes(self.buffer[:boundary]).decode("ascii").split("\r\n")
        except UnicodeDecodeError as exc:
            raise MeasurementFailure("LSP header was not ASCII") from exc
        lengths = []
        for line in lines:
            if ":" not in line:
                raise MeasurementFailure("malformed LSP header")
            name, value = line.split(":", 1)
            if name.lower() == "content-length":
                if not value.strip().isdigit():
                    raise MeasurementFailure("invalid LSP Content-Length")
                lengths.append(int(value.strip()))
        if len(lengths) != 1 or lengths[0] > MAX_BODY:
            raise MeasurementFailure("missing, duplicate, or oversized LSP Content-Length")
        total = header_end + lengths[0]
        if len(self.buffer) < total:
            return None
        body = bytes(self.buffer[header_end:total])
        del self.buffer[:total]
        try:
            value = json.loads(body.decode("utf-8"))
        except (UnicodeDecodeError, json.JSONDecodeError) as exc:
            raise MeasurementFailure(f"invalid UTF-8/JSON LSP body: {exc}") from exc
        if not isinstance(value, dict) or value.get("jsonrpc") != "2.0":
            raise MeasurementFailure("LSP message was not a JSON-RPC 2.0 object")
        return value

    def receive(self, deadline: float) -> dict:
        while True:
            if time.monotonic() >= deadline:
                raise MeasurementFailure(f"timed out waiting for LSP response after {WAIT_SECONDS}s")
            message = self._frame()
            if message is not None:
                if time.monotonic() >= deadline:
                    raise MeasurementFailure(f"timed out waiting for LSP response after {WAIT_SECONDS}s")
                return message
            remaining = deadline - time.monotonic()
            if remaining <= 0:
                raise MeasurementFailure(f"timed out waiting for LSP response after {WAIT_SECONDS}s")
            ready = self.selector.select(remaining)
            if not ready:
                raise MeasurementFailure(f"timed out waiting for LSP response after {WAIT_SECONDS}s")
            try:
                chunk = os.read(self.process.stdout.fileno(), 65536)
            except OSError as exc:
                raise MeasurementFailure(f"could not read LSP stdout: {exc}") from exc
            if not chunk:
                raise MeasurementFailure(
                    f"LSP stdout reached EOF (exit status {self.process.poll()})"
                )
            self.buffer.extend(chunk)

    def _diagnostic(self, message: dict) -> dict:
        params = message.get("params")
        if not isinstance(params, dict) or params.get("uri") != URI:
            raise MeasurementFailure("malformed or unexpected publishDiagnostics notification")
        version = params.get("version")
        values = params.get("diagnostics")
        if isinstance(version, bool) or not isinstance(version, int) or not isinstance(values, list):
            raise MeasurementFailure("publishDiagnostics lacked a supported document version")
        event = {"version": version, "count": len(values), "diagnostics": values}
        self.diagnostics.append(event)
        return event

    def notify(self, method: str, params: dict, deadline: float | None = None) -> float:
        deadline = deadline or time.monotonic() + WAIT_SECONDS
        self.send({"jsonrpc": "2.0", "method": method, "params": params}, deadline)
        return deadline

    def notify_and_wait_diagnostics(self, method: str, params: dict, version: int) -> dict:
        deadline = time.monotonic() + WAIT_SECONDS
        self.notify(method, params, deadline)
        return self.wait_diagnostics(version, deadline)

    def request(self, request_id: int, method: str, params: dict) -> dict | list | None:
        deadline = time.monotonic() + WAIT_SECONDS
        self.send({"jsonrpc": "2.0", "id": request_id, "method": method, "params": params}, deadline)
        while True:
            message = self.receive(deadline)
            if message.get("method") == "textDocument/publishDiagnostics":
                self._diagnostic(message)
                continue
            if "id" not in message or message["id"] != request_id:
                raise MeasurementFailure("received an unexpected LSP response/notification")
            if "error" in message:
                error = message["error"]
                code = error.get("code") if isinstance(error, dict) else None
                label = "cancelled" if code == -32800 else "JSON-RPC error"
                raise MeasurementFailure(f"LSP request {method} {label}: {error}")
            if "result" not in message:
                raise MeasurementFailure("LSP response had neither result nor error")
            return message["result"]

    def wait_diagnostics(self, version: int, deadline: float | None = None) -> dict:
        deadline = deadline or time.monotonic() + WAIT_SECONDS
        while True:
            message = self.receive(deadline)
            if message.get("method") == "textDocument/publishDiagnostics":
                event = self._diagnostic(message)
                if event["version"] < version:
                    continue
                if event["version"] > version:
                    raise MeasurementFailure(
                        f"received diagnostics for future version {event['version']} before {version}"
                    )
                return event
            raise MeasurementFailure("received a response before latest-version diagnostics")

    def close(self) -> None:
        self.selector.close()


def output_record(edits: list, include_edits: bool) -> dict:
    data = json.dumps(edits, ensure_ascii=False, separators=(",", ":")).encode("utf-8")
    result = {
        "representation": "UTF-8 JSON encoding of the LSP TextEdit array",
        "bytes": len(data), "sha256": digest(data), "edit_count": len(edits),
    }
    if include_edits:
        result["edits"] = edits
    return result


def run_lsp_sample(binary: Path, index: int, memory: bool) -> dict:
    with tempfile.TemporaryFile() as stderr:
        return collect_lsp_sample(binary, index, memory, stderr)


def collect_lsp_sample(binary, index, memory, stderr) -> dict:
    command = [str(binary), "lsp", "--stdio"]
    if memory:
        command = ["/usr/bin/time", "-l", *command]
    process = None
    client = None
    try:
        spawn_ms, process = timed(lambda: subprocess.Popen(
            command,
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            stderr=stderr,
            bufsize=0,
            env=CHILD_ENV,
            start_new_session=True,
        ))
        client = LSP(process)
        init_ms, initialized = timed(lambda: client.request(1, "initialize", {
            "processId": None,
            "clientInfo": {"name": "prettiest-m06-measurement", "version": "1"},
            "locale": "en",
            "rootUri": None,
            "capabilities": {
                "general": {"positionEncodings": ["utf-16"]},
                "textDocument": {"publishDiagnostics": {"versionSupport": True}},
            },
            "trace": "off",
            "workspaceFolders": None,
        }))
        encoding = initialized.get("capabilities", {}).get("positionEncoding") if isinstance(initialized, dict) else None
        if encoding != "utf-16":
            raise MeasurementFailure(f"LSP did not negotiate requested UTF-16 positions: {encoding!r}")
        client.notify("initialized", {})

        original = fixture(index)
        text = original.decode("utf-8")
        open_ms, open_diagnostics = timed(lambda: client.notify_and_wait_diagnostics(
            "textDocument/didOpen", {"textDocument": {
                "uri": URI, "languageId": "json", "version": 1, "text": text,
            }}, 1,
        ))
        open_format_ms, open_result = timed(lambda: client.request(2, "textDocument/formatting", {
            "textDocument": {"uri": URI}, "options": {"tabSize": 2, "insertSpaces": True},
        }))
        if not isinstance(open_result, list):
            raise MeasurementFailure("LSP formatting result was not an edit array")

        changed = fixture(index + 1)
        changed_text = changed.decode("utf-8")
        change_ms, change_diagnostics = timed(lambda: client.notify_and_wait_diagnostics(
            "textDocument/didChange", {"textDocument": {"uri": URI, "version": 2},
                "contentChanges": [{"text": changed_text}]}, 2,
        ))
        format_ms, format_result = timed(lambda: client.request(3, "textDocument/formatting", {
            "textDocument": {"uri": URI}, "options": {"tabSize": 2, "insertSpaces": True},
        }))
        if not isinstance(format_result, list):
            raise MeasurementFailure("LSP formatting result was not an edit array")

        client.request(4, "shutdown", {})
        client.notify("exit", {})
        process.stdin.close()
        try:
            returncode = process.wait(timeout=5)
        except subprocess.TimeoutExpired as exc:
            stop_child(process)
            raise MeasurementFailure("LSP did not exit after shutdown/exit") from exc
        if returncode != 0:
            raise MeasurementFailure(f"LSP exited with status {returncode}")
        result = {
            "sample": index + 1,
            "process_command": command,
            "process_spawn_ms": spawn_ms,
            "initialize_round_trip_ms": init_ms,
            "position_encoding": encoding,
            "open_to_diagnostics_ms": open_ms,
            "open_input": {"bytes": len(original), "sha256": digest(original)},
            "open_diagnostics": open_diagnostics,
            "format_after_open_ms": open_format_ms,
            "format_after_open_output": output_record(open_result, index == 0),
            "changed_input": {"head": index + 1, "bytes": len(changed), "sha256": digest(changed)},
            "change_to_latest_version_diagnostics_ms": change_ms,
            "change_diagnostics": change_diagnostics,
            "format_after_change_ms": format_ms,
            "format_after_change_output": output_record(format_result, index == 0),
            "diagnostic_events": client.diagnostics,
        }
        if memory:
            stderr.seek(0)
            result["peak_rss_bytes"] = rss(stderr.read(MAX_CAPTURE + 1))
        return result
    except MeasurementFailure:
        raise
    except Exception as exc:
        raise MeasurementFailure(f"LSP session failed: {exc}") from exc
    finally:
        try:
            if process is not None:
                cleanup_child(process)
        finally:
            if client is not None:
                client.close()
            if process is not None and process.stdout is not None:
                process.stdout.close()


def run(args) -> tuple[dict, int]:
    binary = resolve_path(args.binary, "binary")
    if not binary.is_file() or not os.access(binary, os.X_OK):
        raise MeasurementFailure("--binary must name an executable regular file")
    binary_bytes = binary.read_bytes()
    resolve_path(args.output, "output", binary)
    if args.samples < 1 or args.samples > 100:
        raise MeasurementFailure("--samples must be between 1 and 100")
    if not args.no_memory and (
        platform.system() != "Darwin"
        or not Path("/usr/bin/time").is_file()
        or not Path("/usr/bin/true").is_file()
    ):
        raise MeasurementFailure("macOS /usr/bin/time -l is unavailable; use --no-memory")

    base = fixture(0)
    report = {
        "schema_version": 1,
        "status": "running",
        "measurement_scope": "performance-only; no correctness or conformance conclusion",
        "limitations": [
            "Short run; filesystem cache state is uncontrolled and later launches may be warm.",
            "Output and diagnostics are recorded for human inspection, not compared to goldens.",
            "CLI timings include fresh process startup; LSP timings separate spawn, initialize, open, format, and edit-to-diagnostics.",
        ],
        "host": {
            "platform": platform.platform(), "system": platform.system(),
            "release": platform.release(), "machine": platform.machine(),
            "macos_version": platform.mac_ver()[0],
            "python_implementation": platform.python_implementation(),
            "python_version": platform.python_version(),
        },
        "candidate": {"path": str(binary), "sha256": digest(binary_bytes)},
        "driver": {"path": str(Path(__file__).resolve()), "sha256": digest(Path(__file__).read_bytes())},
        "cli_timing_method": "parent-observed Popen plus blocking communicate; independent deadline watchdog; no timeout waitpid polling; includes watchdog start and Python input transfer",
        "workload": {
            "language": "json", "formatting_policy": "candidate built-in defaults",
            "generator": "head number plus 256 deterministic nested records; Unicode labels exercise UTF-16 document positions",
            "input": {"bytes": len(base), "sha256": digest(base)},
            "samples_requested": args.samples,
        },
        "memory": {"enabled": not args.no_memory, "tool": "/usr/bin/time -l" if not args.no_memory else None},
        "failures": [],
    }

    try:
        command = [str(binary), "format", "--language", "json"]
        cli = {"command": command, "accepted_exit_codes": [0, 1], "raw": []}
        report["cli_fresh_process_stdin"] = cli
        for sample in range(args.samples):
            code, output_bytes, stderr_bytes, elapsed = capture(command, base)
            record = {
                "sample": sample + 1, "wall_ms": elapsed,
                "input_bytes": len(base), "input_sha256": digest(base),
                "output_bytes": len(output_bytes), "output_sha256": digest(output_bytes),
                "exit_code": code, "stderr": stderr_bytes[-8192:].decode("utf-8", errors="replace"),
            }
            if sample == 0:
                record["output_text"] = output_bytes.decode("utf-8", errors="replace")
            cli["raw"].append(record)
            if code not in (0, 1):
                raise MeasurementFailure(f"CLI format exited with status {code}")
        cli["wall_ms"] = summary([s["wall_ms"] for s in cli["raw"]])
        if not args.no_memory:
            memory_samples = []
            for _ in range(args.samples):
                code, _, errors, _ = capture(["/usr/bin/time", "-l", *command], base)
                if code not in (0, 1):
                    raise MeasurementFailure(f"CLI memory sample exited with status {code}")
                memory_samples.append(rss(errors))
            cli["peak_rss_bytes"] = {"raw": memory_samples, **summary(memory_samples)}
        report["cli_fresh_process_stdin"] = cli

        wrapper = None if args.no_memory else wrapper_overhead(args.samples)
        lsp = {
            "protocol": "LSP 3.17 JSON-RPC framing; UTF-16 negotiated; untitled URI; full-source changes",
            "process_command_template": (["/usr/bin/time", "-l"] if wrapper else []) + [str(binary), "lsp", "--stdio"],
            "timing_wrapper": wrapper,
            "timing_scope": "RPC measurements begin before frame encoding/write and end at the matching response or latest-version diagnostics; wrapper overhead is reported separately and not subtracted.",
            "raw": [],
        }
        report["lsp_stdio_persistent_sessions"] = lsp
        for index in range(args.samples):
            lsp["raw"].append(run_lsp_sample(binary, index, not args.no_memory))
        lsp_samples = lsp["raw"]
        metrics = (
            "process_spawn_ms", "initialize_round_trip_ms", "open_to_diagnostics_ms",
            "format_after_open_ms", "change_to_latest_version_diagnostics_ms", "format_after_change_ms",
        )
        lsp["timings_ms"] = {
            key: {"raw": [s[key] for s in lsp_samples], **summary([s[key] for s in lsp_samples])}
            for key in metrics
        }
        if not args.no_memory:
            values = [s["peak_rss_bytes"] for s in lsp_samples]
            lsp["peak_rss_bytes"] = {"raw": values, **summary(values)}
        report["status"] = "completed"
        return report, 0
    except (MeasurementFailure, OSError, ValueError, subprocess.SubprocessError) as exc:
        report["status"] = "measurement_failed"
        report["failures"].append(str(exc))
        return report, 1


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", required=True, help="exact standalone candidate binary")
    parser.add_argument("--output", required=True, help="JSON report path")
    parser.add_argument("--samples", type=int, default=5, help="sample count (default 5, maximum 100)")
    parser.add_argument("--no-memory", action="store_true", help="skip macOS /usr/bin/time -l RSS samples")
    args = parser.parse_args()
    try:
        report, status = run(args)
    except (MeasurementFailure, OSError, ValueError, subprocess.SubprocessError) as exc:
        report = {"schema_version": 1, "status": "measurement_failed", "failures": [str(exc)]}
        status = 1
    try:
        try:
            binary = resolve_path(args.binary, "binary")
        except MeasurementFailure:
            binary = None
        output = resolve_path(args.output, "output", binary)
        output.parent.mkdir(parents=True, exist_ok=True)
        with output.open("x", encoding="utf-8", newline="\n") as destination:
            destination.write(json.dumps(report, ensure_ascii=False, indent=2) + "\n")
    except (MeasurementFailure, OSError) as exc:
        print(f"measurement report could not be written: {exc}", file=sys.stderr)
        return 1
    print(output)
    return status


if __name__ == "__main__":
    raise SystemExit(main())
