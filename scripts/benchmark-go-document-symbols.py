#!/usr/bin/env python3
"""Compare hierarchical Go documentSymbol output and stdio latency."""

from __future__ import annotations

import argparse
import collections
import hashlib
import json
import math
import os
import resource
import statistics
import subprocess
import sys
import tempfile
import threading
import time
from pathlib import Path
from queue import Empty, Queue
from typing import Any


class BenchmarkError(RuntimeError):
    pass


class Client:
    def __init__(self, proc: subprocess.Popen[bytes], timeout: float) -> None:
        self.proc, self.timeout = proc, timeout
        self.messages: Queue[dict[str, Any] | BaseException] = Queue()
        self.next_id = 0
        threading.Thread(target=self._read, daemon=True).start()

    def _read(self) -> None:
        assert self.proc.stdout
        try:
            while True:
                headers = {}
                while True:
                    line = self.proc.stdout.readline()
                    if not line:
                        raise EOFError("server closed stdout")
                    if line in (bytes((13, 10)), bytes((10,))):
                        break
                    key, value = line.decode("ascii").split(":", 1)
                    headers[key.lower().strip()] = value.strip()
                size = int(headers["content-length"])
                body = self.proc.stdout.read(size)
                if len(body) != size:
                    raise EOFError("server closed inside a JSON-RPC message")
                self.messages.put(json.loads(body))
        except BaseException as error:
            self.messages.put(error)

    def _send(self, message: dict[str, Any]) -> None:
        assert self.proc.stdin
        body = json.dumps(message, ensure_ascii=False, separators=(",", ":")).encode()
        header = (
            f"Content-Length: {len(body)}"
            + chr(13) + chr(10) + chr(13) + chr(10)
        )
        self.proc.stdin.write(header.encode("ascii") + body)
        self.proc.stdin.flush()

    def notify(self, method: str, params: dict[str, Any]) -> None:
        self._send({"jsonrpc": "2.0", "method": method, "params": params})

    def request(self, method: str, params: dict[str, Any]) -> dict[str, Any]:
        self.next_id += 1
        request_id = self.next_id
        self._send(
            {
                "jsonrpc": "2.0",
                "id": request_id,
                "method": method,
                "params": params,
            }
        )
        until = time.monotonic() + self.timeout
        while True:
            wait = until - time.monotonic()
            if wait <= 0:
                raise TimeoutError(f"timed out waiting for {method}")
            try:
                value = self.messages.get(timeout=wait)
            except Empty as error:
                raise TimeoutError(f"timed out waiting for {method}") from error
            if isinstance(value, BaseException):
                raise BenchmarkError(f"waiting for {method}: {value}")
            if value.get("id") != request_id:
                continue
            if "error" in value:
                raise BenchmarkError(f"{method}: {value['error']}")
            return value


def canonical(value: Any) -> str:
    return json.dumps(value, sort_keys=True, ensure_ascii=False, separators=(",", ":"))


def lsp_position(value: Any) -> tuple[int, int] | None:
    if not isinstance(value, dict):
        return None
    line, char = value.get("line"), value.get("character")
    if isinstance(line, int) and isinstance(char, int):
        return line, char
    return None


def lsp_range(value: Any) -> tuple[int, int, int, int] | None:
    if not isinstance(value, dict):
        return None
    start, end = lsp_position(value.get("start")), lsp_position(value.get("end"))
    return (*start, *end) if start is not None and end is not None else None


def normalize(raw: Any) -> list[dict[str, Any]]:
    if not isinstance(raw, list):
        raise BenchmarkError("documentSymbol result was not a list")
    result = []

    def visit(items: list[Any], parents: tuple[str, ...]) -> None:
        for item in items:
            if not isinstance(item, dict):
                raise BenchmarkError("documentSymbol returned a non-object")
            name, kind = item.get("name"), item.get("kind")
            if not isinstance(name, str) or not isinstance(kind, int):
                raise BenchmarkError("symbol is missing name or numeric kind")
            detail = item.get("detail", "")
            result.append(
                {
                    "parent": list(parents),
                    "name": name,
                    "kind": kind,
                    "detail": detail if isinstance(detail, str) else "",
                    "range": lsp_range(item.get("range")),
                    "selection_range": lsp_range(item.get("selectionRange")),
                }
            )
            children = item.get("children", [])
            if not isinstance(children, list):
                raise BenchmarkError(f"{name} has non-list children")
            visit(children, parents + (name,))

    visit(raw, ())
    return result


def edit_position(source: str) -> tuple[int, int]:
    for row, line in enumerate(source.splitlines()):
        content = line.lstrip()
        if not content.startswith("//"):
            continue
        column = len(line) - len(content) + 2
        if column < len(line) and line[column] == " ":
            column += 1
        if column < len(line) and line[:column].isascii() and line[column].isascii():
            return row, column
    raise BenchmarkError("fixture has no ASCII edit target in a line comment")


def run_worker(job: dict[str, Any]) -> dict[str, Any]:
    fixture = Path(job["fixture"])
    source = fixture.read_bytes().decode("utf-8")
    uri = fixture.resolve().as_uri()
    root_uri = Path(job["workspace"]).resolve().as_uri()
    row, column = job["edit"]
    started = time.perf_counter_ns()
    proc = subprocess.Popen(
        job["command"],
        cwd=job["workspace"],
        stdin=subprocess.PIPE,
        stdout=subprocess.PIPE,
        stderr=subprocess.DEVNULL,
    )
    client = Client(proc, job["timeout"])
    try:
        client.request(
            "initialize",
            {
                "processId": os.getpid(),
                "clientInfo": {"name": "go-outline-benchmark", "version": "1"},
                "rootUri": root_uri,
                "workspaceFolders": [{"uri": root_uri, "name": "outline-benchmark"}],
                "capabilities": {
                    "general": {"positionEncodings": ["utf-16"]},
                    "textDocument": {
                        "documentSymbol": {
                            "dynamicRegistration": False,
                            "hierarchicalDocumentSymbolSupport": True,
                        }
                    },
                    "workspace": {"workspaceFolders": True},
                },
            },
        )
        startup = (time.perf_counter_ns() - started) / 1_000_000
        client.notify("initialized", {})
        client.notify(
            "textDocument/didOpen",
            {"textDocument": {"uri": uri, "languageId": "go", "version": 1, "text": source}},
        )
        params = {"textDocument": {"uri": uri}}
        before = time.perf_counter_ns()
        raw = client.request("textDocument/documentSymbol", params)["result"]
        first_ms = (time.perf_counter_ns() - before) / 1_000_000
        original = canonical(raw)
        outputs, steady, changed, comment_outputs = [original], [], [], []

        for _ in range(job["warmup"]):
            outputs.append(canonical(client.request("textDocument/documentSymbol", params)["result"]))
        for _ in range(job["iterations"]):
            before = time.perf_counter_ns()
            value = client.request("textDocument/documentSymbol", params)["result"]
            steady.append((time.perf_counter_ns() - before) / 1_000_000)
            outputs.append(canonical(value))

        for version in range(2, 2 + job["changed"]):
            before = time.perf_counter_ns()
            client.notify(
                "textDocument/didChange",
                {
                    "textDocument": {"uri": uri, "version": version},
                    "contentChanges": [
                        {
                            "range": {
                                "start": {"line": row, "character": column},
                                "end": {"line": row, "character": column + 1},
                            },
                            "text": "x" if version % 2 == 0 else "y",
                        }
                    ],
                },
            )
            value = client.request("textDocument/documentSymbol", params)["result"]
            changed.append((time.perf_counter_ns() - before) / 1_000_000)
            encoded = canonical(value)
            outputs.append(encoded)
            comment_outputs.append(encoded)

        probe = "PrettiestOutlineBenchmarkProbe"
        newline = chr(13) + chr(10) if chr(13) + chr(10) in source else chr(10)
        separator = "" if source.endswith((chr(10), chr(13))) else newline
        updated = source + separator + f"func {probe}() {{}}{newline}"
        client.notify(
            "textDocument/didChange",
            {
                "textDocument": {"uri": uri, "version": 2 + job["changed"]},
                "contentChanges": [{"text": updated}],
            },
        )
        changed_symbols = normalize(client.request("textDocument/documentSymbol", params)["result"])
        found = [
            value for value in changed_symbols
            if value["name"] == probe and not value["parent"]
        ]
        probe_ok = len(found) == 1 and found[0]["kind"] == 12
        client.request("shutdown", {})
        client.notify("exit", {})
        if proc.stdin:
            proc.stdin.close()
        exit_code = proc.wait(timeout=job["timeout"])
        return {
            "startup_ms": startup,
            "first_ms": first_ms,
            "steady_ms": steady,
            "changed_ms": changed,
            "peak_rss": resource.getrusage(resource.RUSAGE_CHILDREN).ru_maxrss,
            "peak_rss_unit": "bytes" if sys.platform == "darwin" else "KiB",
            "exit_code": exit_code,
            "symbols": normalize(raw),
            "raw_symbols": raw,
            "stable": len(set(outputs)) == 1,
            "comment_stable": all(value == original for value in comment_outputs),
            "probe_ok": probe_ok,
            "probe_symbol": found[0] if len(found) == 1 else None,
        }
    except BaseException:
        if proc.poll() is None:
            proc.terminate()
            try:
                proc.wait(timeout=3)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()
        raise


def make_fixture(source_path: Path, keep: bool) -> tuple[Any, Path, Path, dict[str, Any]]:
    data = source_path.read_bytes()
    source = data.decode("utf-8")
    edit = edit_position(source)
    holder = None if keep else tempfile.TemporaryDirectory(prefix="prettiest-go-outline-")
    workspace = (
        Path(tempfile.mkdtemp(prefix="prettiest-go-outline-"))
        if keep
        else Path(holder.name)
    )
    fixture = workspace / "server.go"
    fixture.write_bytes(data)
    version = subprocess.run(
        ["go", "version"], check=True, text=True, capture_output=True
    ).stdout.strip()
    go_version = version.split()[2].removeprefix("go") if len(version.split()) > 2 else "1.21"
    (workspace / "go.mod").write_text(
        "module example.invalid/prettiest-outline" + chr(10) * 2
        + "go " + go_version + chr(10),
        encoding="utf-8",
    )
    return holder, workspace, fixture, {
        "source": str(source_path.resolve()),
        "fixture": str(fixture.resolve()),
        "workspace": str(workspace.resolve()),
        "bytes": len(data),
        "lines": source.count(chr(10)) + (not source.endswith(chr(10))),
        "sha256": hashlib.sha256(data).hexdigest(),
        "go_version": version,
        "edit_line": edit[0],
        "edit_character": edit[1],
    }


def compare(left: list[dict[str, Any]], right: list[dict[str, Any]], fields: tuple[str, ...]) -> dict[str, Any]:
    def key(item: dict[str, Any]) -> tuple[Any, ...]:
        return tuple(
            tuple(item[field]) if field in ("parent", "range", "selection_range") and item[field] is not None
            else item[field]
            for field in fields
        )
    a, b = collections.Counter(map(key, left)), collections.Counter(map(key, right))
    return {
        "matched": sum((a & b).values()),
        "prettiest_total": sum(a.values()),
        "gopls_total": sum(b.values()),
        "prettiest_only": [list(value) + [count] for value, count in (a - b).items()],
        "gopls_only": [list(value) + [count] for value, count in (b - a).items()],
    }


def parity(left_runs: list[dict[str, Any]], right_runs: list[dict[str, Any]]) -> dict[str, Any]:
    left, right = left_runs[0], right_runs[0]
    a, b = left["symbols"], right["symbols"]
    left_json, right_json = canonical(left["raw_symbols"]), canonical(right["raw_symbols"])
    if any(run["symbols"] != a for run in left_runs) or any(run["symbols"] != b for run in right_runs):
        raise BenchmarkError("symbols differed between sessions")
    base = ("parent", "name")
    ranges = base + ("range", "selection_range")
    return {
        "prettiest_count": len(a),
        "gopls_count": len(b),
        "name_kind": compare(a, b, ("name", "kind")),
        "hierarchy_name_kind": compare(a, b, base + ("kind",)),
        "hierarchy_name_ranges": compare(a, b, ranges),
        "hierarchy_name_kind_ranges": compare(a, b, ranges + ("kind",)),
        "details": {
            "prettiest_nonempty": sum(bool(item["detail"]) for item in a),
            "gopls_nonempty": sum(bool(item["detail"]) for item in b),
            "exact": compare(a, b, ranges + ("detail",)),
        },
        "full_output": {
            "json_equal": left_json == right_json,
            "prettiest_bytes": len(left_json.encode()),
            "gopls_bytes": len(right_json.encode()),
            "prettiest_sha256": hashlib.sha256(left_json.encode()).hexdigest(),
            "gopls_sha256": hashlib.sha256(right_json.encode()).hexdigest(),
        },
    }


def p95(values: list[float]) -> float:
    return sorted(values)[math.ceil(0.95 * len(values)) - 1]


def digest(path: Path) -> str:
    value = hashlib.sha256()
    with path.open("rb") as stream:
        for block in iter(lambda: stream.read(1 << 20), b""):
            value.update(block)
    return value.hexdigest()


def launch(
    command: list[str], server: str, workspace: Path, fixture: Path,
    edit: tuple[int, int], args: argparse.Namespace, measured: bool
) -> dict[str, Any]:
    job = {
        "command": command,
        "workspace": str(workspace),
        "fixture": str(fixture),
        "edit": edit,
        "timeout": args.timeout,
        "warmup": args.warmup_requests if measured else 0,
        "iterations": args.iterations if measured else 0,
        "changed": args.changed_iterations if measured else 0,
    }
    done = subprocess.run(
        [sys.executable, str(Path(__file__).resolve()), "--worker", json.dumps(job)],
        text=True,
        capture_output=True,
        timeout=args.timeout * (job["warmup"] + job["iterations"] + job["changed"] + 10),
    )
    if done.returncode:
        raise BenchmarkError(f"{server} worker failed: {done.stderr}")
    result = json.loads(done.stdout)
    result["server"] = server
    return result


def run(args: argparse.Namespace) -> dict[str, Any]:
    prettiest = Path(args.prettiest).expanduser().resolve(strict=True)
    gopls = Path(args.gopls).expanduser().resolve(strict=True)
    if not prettiest.is_file() or not gopls.is_file():
        raise BenchmarkError("server executable is not a file")
    source_path = args.source
    if source_path is None:
        goroot = subprocess.run(
            ["go", "env", "GOROOT"], check=True, text=True, capture_output=True
        ).stdout.strip()
        source_path = Path(goroot) / "src/net/http/server.go"
    source_path = source_path.expanduser().resolve(strict=True)
    holder, workspace, fixture, info = make_fixture(source_path, args.keep_fixture)
    commands = {"prettiest": [str(prettiest), "lsp"], "gopls": [str(gopls)]}
    edit = (info["edit_line"], info["edit_character"])
    try:
        for name, command in commands.items():
            launch(command, name, workspace, fixture, edit, args, False)
        runs = {"prettiest": [], "gopls": []}
        for index in range(args.sessions):
            order = ("prettiest", "gopls") if index % 2 == 0 else ("gopls", "prettiest")
            for name in order:
                runs[name].append(
                    launch(commands[name], name, workspace, fixture, edit, args, True)
                )
        for side in runs.values():
            for sample in side:
                if sample["exit_code"] or not sample["stable"] or not sample["comment_stable"] or not sample["probe_ok"]:
                    raise BenchmarkError(f"{sample['server']} failed a stability or symbol-change check")
        report = {
            "fixture": info,
            "protocol": {
                "method": "textDocument/documentSymbol",
                "hierarchical": True,
                "unmeasured_warmup_sessions": 1,
                "measured_sessions_per_server": args.sessions,
                "warmup_requests": args.warmup_requests,
                "steady_requests_per_session": args.iterations,
                "comment_change_cycles_per_session": args.changed_iterations,
                "true_symbol_probe": "full-text didChange appends one top-level Function",
            },
            "parity": parity(runs["prettiest"], runs["gopls"]),
        }
        for name, side in runs.items():
            steady = [v for sample in side for v in sample["steady_ms"]]
            changed = [v for sample in side for v in sample["changed_ms"]]
            rss = [sample["peak_rss"] for sample in side]
            scale = 1024 * 1024 if side[0]["peak_rss_unit"] == "bytes" else 1024
            binary = prettiest if name == "prettiest" else gopls
            report[name] = {
                "binary": str(binary),
                "sha256": digest(binary),
                "startup_ms": [sample["startup_ms"] for sample in side],
                "first_symbol_ms": [sample["first_ms"] for sample in side],
                "steady_ms": {"samples": len(steady), "median": statistics.median(steady), "p95": p95(steady)},
                "changed_ms": {"samples": len(changed), "median": statistics.median(changed), "p95": p95(changed)},
                "peak_rss_mib": {"median": statistics.median(rss) / scale, "maximum": max(rss) / scale},
                "all_probes_passed": all(sample["probe_ok"] for sample in side),
                "sessions": [
                    {key: value for key, value in sample.items() if key not in ("raw_symbols", "symbols")}
                    for sample in side
                ],
            }
        return report
    finally:
        if holder is not None:
            holder.cleanup()


def summary(report: dict[str, Any]) -> str:
    lines = [f"Fixture: {report['fixture']['source']} ({report['fixture']['bytes']} bytes, {report['fixture']['lines']} lines)"]
    for name in ("prettiest", "gopls"):
        item = report[name]
        lines.append(
            f"{name}: startup {statistics.median(item['startup_ms']):.2f} ms; first {statistics.median(item['first_symbol_ms']):.2f} ms; "
            f"steady {item['steady_ms']['median']:.2f}/{item['steady_ms']['p95']:.2f} ms; "
            f"changed {item['changed_ms']['median']:.2f}/{item['changed_ms']['p95']:.2f} ms; "
            f"RSS {item['peak_rss_mib']['median']:.1f}/{item['peak_rss_mib']['maximum']:.1f} MiB"
        )
    p = report["parity"]
    lines.append(
        f"symbols {p['prettiest_count']}/{p['gopls_count']}; exact kinds/ranges "
        f"{p['hierarchy_name_kind_ranges']['matched']}; exact details "
        f"{p['details']['exact']['matched']}; full JSON {p['full_output']['json_equal']}; "
        f"append-symbol probes {report['prettiest']['all_probes_passed']}/{report['gopls']['all_probes_passed']}"
    )
    return chr(10).join(lines)


def main() -> int:
    if len(sys.argv) > 1 and sys.argv[1] == "--worker":
        try:
            print(json.dumps(run_worker(json.loads(sys.argv[2])), separators=(",", ":")))
            return 0
        except BaseException as error:
            print(f"worker: {error}", file=sys.stderr)
            return 1
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--prettiest", default="bin/prettiest")
    parser.add_argument("--gopls", default="/Volumes/Data/cache/go/bin/gopls")
    parser.add_argument("--source", type=Path)
    parser.add_argument("--sessions", type=int, default=5)
    parser.add_argument("--iterations", type=int, default=30)
    parser.add_argument("--changed-iterations", type=int, default=30)
    parser.add_argument("--warmup-requests", type=int, default=3)
    parser.add_argument("--timeout", type=float, default=60)
    parser.add_argument("--keep-fixture", action="store_true")
    parser.add_argument("--output", type=Path)
    args = parser.parse_args()
    if min(args.sessions, args.iterations, args.changed_iterations) < 1:
        parser.error("session and request counts must be positive")
    try:
        result = run(args)
    except (BenchmarkError, OSError, subprocess.SubprocessError) as error:
        raise SystemExit(str(error)) from error
    encoded = json.dumps(result, indent=2, ensure_ascii=False) + chr(10)
    if args.output:
        args.output.expanduser().write_text(encoded, encoding="utf-8")
    print(summary(result))
    if args.output:
        print(f"Full report: {args.output.expanduser().resolve()}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
