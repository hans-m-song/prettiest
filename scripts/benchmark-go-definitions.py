#!/usr/bin/env python3
"""Compare same-file Go definitions or references and stdio latency with gopls.

The two repository fixtures are copied into a temporary module. The net/http
fixture is opened from the chosen toolchain so gopls can load its real package.
All edits stay in the language servers' overlays. On macOS and Linux, JSONL
output reports times only for sessions with consistent warm targets and the
expected edit shift.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import resource
import runpy
import shutil
import statistics
import subprocess
import sys
import tempfile
import time
from pathlib import Path
from typing import Any

HERE = Path(__file__).resolve()
REPO = HERE.parent.parent
CLIENT = runpy.run_path(str(HERE.with_name("benchmark-go-document-symbols.py")))
Client, BenchmarkError, lsp_range = (CLIENT[key] for key in ("Client", "BenchmarkError", "lsp_range"))
PROBES = {
    "syntax": (
        ("return cloneNode(t.nodes[index])", "cloneNode"),
        ("id := children[index].Node", "children"),
        ("child := t.nodes[id]", "id"),
    ),
    "textdoc": (
        ("!validVersion(version)", "validVersion"),
        ("appendString(ctx, meter, &builder, text[:start])", "appendString"),
        ("end > len(value)", "value"),
    ),
    "net-http": (
        ('Error(w, "404 page not found"', "Error"),
        ("HandlerFunc(NotFound)", "NotFound"),
        ("stripHostPort(r.Host)", "stripHostPort"),
    ),
}
# These bindings are lexical locals. gopls's complete reference set therefore
# fits within the one document that Prettiest examines.
REFERENCE_PROBES = {
    "syntax": (
        ("id := children[index].Node", "children"),
        ("child := t.nodes[id]", "id"),
        ("return id, child.Named", "child"),
    ),
    "textdoc": (
        ("appendString(ctx, meter, &builder, text[:start])", "builder"),
        ("appendString(ctx, meter, &builder, change.Text)", "change"),
        ("end > len(value)", "value"),
    ),
    "net-http": (
        ("host = stripHostPort(r.Host)", "host"),
        ("path = cleanPath(path)", "path"),
        ('Error(w, "404 page not found"', "w"),
    ),
}


def position(source: str, anchor: str, word: str) -> dict[str, int]:
    offset = source.index(anchor) + anchor.index(word) + min(1, len(word) - 1)
    prefix = source[:offset]
    column = len(prefix.rsplit("\n", 1)[-1].encode("utf-16-le")) // 2
    return {"line": prefix.count("\n"), "character": column}


def target(raw: Any) -> dict[str, Any]:
    items = [raw] if isinstance(raw, dict) else raw
    if not isinstance(items, list) or len(items) != 1 or not isinstance(items[0], dict):
        raise BenchmarkError(f"expected one definition target, got {raw!r}")
    item = items[0]
    uri = item.get("targetUri", item.get("uri"))
    selection = lsp_range(item.get("targetSelectionRange", item.get("range")))
    if not isinstance(uri, str) or selection is None:
        raise BenchmarkError(f"definition target is missing URI or range: {item!r}")
    return {"uri": uri, "range": list(selection)}


def reference_targets(raw: Any) -> list[dict[str, Any]]:
    if not isinstance(raw, list) or not raw:
        raise BenchmarkError(f"expected reference locations, got {raw!r}")
    return sorted((target(item) for item in raw), key=lambda item: (item["uri"], item["range"]))


def shifted_target(item: dict[str, Any], uri: str) -> dict[str, Any]:
    if item["uri"] != uri:
        raise BenchmarkError(f"probe resolved outside its document: {item!r}")
    first_line, first_column, last_line, last_column = item["range"]
    return {"uri": uri, "range": [first_line + 1, first_column, last_line + 1, last_column]}


def elapsed(start: int) -> float:
    return (time.perf_counter_ns() - start) / 1_000_000


def run_trial(job: dict[str, Any]) -> dict[str, Any]:
    fixture = Path(job["fixture"])
    source = fixture.read_bytes().decode("utf-8")
    uri = fixture.as_uri()
    root = Path(job["workspace"])
    root_uri = root.as_uri()
    operation = job.get("operation", "definition")
    find_references = operation == "references"
    probes_by_fixture = REFERENCE_PROBES if find_references else PROBES
    probes = [position(source, *probe) for probe in probes_by_fixture[job["label"]]]

    started = time.perf_counter_ns()
    proc = subprocess.Popen(
        job["command"], cwd=root, env=job.get("env"),
        stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
    )
    client = Client(proc, job["timeout"])
    try:
        initialization = client.request("initialize", {
            "rootUri": root_uri,
            "workspaceFolders": [{"uri": root_uri, "name": "definitions-benchmark"}],
            "capabilities": {
                "general": {"positionEncodings": ["utf-16"]},
                "textDocument": {"definition": {"linkSupport": True}},
            },
        })
        startup = elapsed(started)
        if not initialization["result"]["capabilities"].get(operation + "Provider"):
            raise BenchmarkError(f"server did not advertise Go {operation} support")
        client.notify("initialized", {})

        def lookup(index: int, shift: int = 0) -> Any:
            point = probes[index].copy()
            point["line"] += shift
            params: dict[str, Any] = {"textDocument": {"uri": uri}, "position": point}
            if find_references:
                params["context"] = {"includeDeclaration": True}
            raw = client.request("textDocument/" + operation, params)["result"]
            return reference_targets(raw) if find_references else target(raw)

        started = time.perf_counter_ns()
        client.notify("textDocument/didOpen", {"textDocument": {
            "uri": uri, "languageId": "go", "version": 1, "text": source,
        }})
        initial = [lookup(0)]
        first = elapsed(started)
        initial += [lookup(index) for index in range(1, len(probes))]
        warm = []
        for index in range(job["iterations"]):
            probe = index % len(probes)
            started = time.perf_counter_ns()
            actual = lookup(probe)
            warm.append(elapsed(started))
            if actual != initial[probe]:
                raise BenchmarkError("target changed on an unchanged document")

        zero = {"line": 0, "character": 0}
        newline = "\r\n" if "\r\n" in source else "\n"
        started = time.perf_counter_ns()
        client.notify("textDocument/didChange", {
            "textDocument": {"uri": uri, "version": 2},
            "contentChanges": [{
                "range": {"start": zero, "end": zero},
                "text": "// temporary editor overlay" + newline,
            }],
        })
        edited = [lookup(0, 1)]
        changed = elapsed(started)
        edited += [lookup(index, 1) for index in range(1, len(probes))]
        for before, after in zip(initial, edited):
            expected = (
                [shifted_target(item, uri) for item in before]
                if find_references else shifted_target(before, uri)
            )
            if after != expected:
                raise BenchmarkError(f"same-file target failed to follow the edit: {before!r}, {after!r}")

        client.request("shutdown", {})
        client.notify("exit", {})
        assert proc.stdin
        proc.stdin.close()
        if proc.wait(timeout=job["timeout"]) != 0:
            raise BenchmarkError("language server did not exit successfully")
        peak = resource.getrusage(resource.RUSAGE_CHILDREN).ru_maxrss
        return {
            "startup_ms": startup, "first_ms": first, "warm_ms": warm, "edit_ms": changed,
            "peak_rss_mib": peak / (1024 * 1024 if sys.platform == "darwin" else 1024),
            "initial": initial, "edited": edited,
        }
    finally:
        if proc.poll() is None:
            proc.terminate()
            try:
                proc.wait(timeout=3)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()


def prepare(workspace: Path, go_root: Path) -> dict[str, tuple[Path, Path]]:
    (workspace / "go.mod").write_text("module example.invalid/prettiest-definitions\ngo 1.21\n", encoding="utf-8")
    fixtures = {}
    for label, directory, name in (
        ("syntax", REPO / "internal/syntax", "tree.go"),
        ("textdoc", REPO / "internal/lsp/textdoc", "document.go"),
    ):
        package = workspace / label
        package.mkdir()
        for path in directory.glob("*.go"):
            if not path.name.endswith("_test.go"):
                shutil.copyfile(path, package / path.name)
        fixtures[label] = (package / name, workspace)
    stdlib = go_root / "src/net/http"
    fixtures["net-http"] = (stdlib / "server.go", stdlib)
    return fixtures


def summarize(trials: list[dict[str, Any]]) -> dict[str, Any]:
    result = {
        key: round(statistics.median(trial[key] for trial in trials), 3)
        for key in ("startup_ms", "first_ms", "edit_ms", "peak_rss_mib")
    }
    result["warm_ms"] = round(statistics.median(t for trial in trials for t in trial["warm_ms"]), 3)
    result["max_peak_rss_mib"] = round(max(trial["peak_rss_mib"] for trial in trials), 3)
    for key in ("initial", "edited"):
        result[key] = trials[0][key]
        if any(trial[key] != result[key] for trial in trials):
            raise BenchmarkError("definition targets changed between sessions")
    return result


def main() -> int:
    if sys.argv[1:] == ["--worker"]:
        print(json.dumps(run_trial(json.load(sys.stdin))))
        return 0

    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", required=True, type=Path, help="Prettiest executable")
    parser.add_argument("--gopls", required=True, type=Path, help="gopls executable")
    parser.add_argument("--go-root", required=True, type=Path, help="toolchain directory with bin/go and src/net/http")
    parser.add_argument("--go-cache", type=Path, help="optional reusable Go build cache")
    parser.add_argument("--scratch-dir", type=Path, help="parent directory for temporary module and caches")
    parser.add_argument("--fixture", action="append", choices=PROBES, help="repeat to select fixtures (default: all)")
    parser.add_argument("--operation", choices=("definition", "references"), default="definition")
    parser.add_argument("--sessions", type=int, default=5)
    parser.add_argument("--iterations", type=int, default=25)
    parser.add_argument("--timeout", type=float, default=40)
    args = parser.parse_args()
    if args.sessions < 1 or args.iterations < 1 or args.timeout <= 0:
        parser.error("sessions, iterations and timeout must be positive")
    go_root = args.go_root.resolve()
    for binary in (args.binary, args.gopls, go_root / "bin/go"):
        if not binary.is_file():
            parser.error(f"executable not found: {binary}")

    mismatched = False
    with tempfile.TemporaryDirectory(prefix="prettiest-go-definitions-", dir=args.scratch_dir) as holder:
        workspace = Path(holder).resolve()
        fixtures = prepare(workspace, go_root)
        go_cache = args.go_cache.resolve() if args.go_cache else workspace / "go-build"
        go_cache.mkdir(parents=True, exist_ok=True)
        go_env = {
            "PATH": str(go_root / "bin") + os.pathsep + os.defpath,
            "GOROOT": str(go_root), "GOCACHE": str(go_cache),
            "GOPATH": str(workspace / "gopath"), "GOPLSCACHE": str(workspace / "gopls-cache"),
            "GOENV": "off", "GOPROXY": "off", "GOSUMDB": "off", "GOTOOLCHAIN": "local",
        }
        engines = {
            "Prettiest": ([str(args.binary.resolve()), "lsp"], None),
            "gopls": ([str(args.gopls.resolve()), "serve"], go_env),
        }
        versions = {
            "go": subprocess.check_output(
                [str(go_root / "bin/go"), "version"], env=go_env, text=True, timeout=args.timeout,
            ).strip(),
            "gopls": subprocess.check_output(
                [str(args.gopls.resolve()), "version"], env=go_env, text=True, timeout=args.timeout,
            ).strip(),
        }
        for label in args.fixture or fixtures:
            fixture, root = fixtures[label]
            data = fixture.read_bytes()
            results: dict[str, list[dict[str, Any]]] = {name: [] for name in engines}
            for _ in range(args.sessions):
                for name, (command, env) in engines.items():
                    job = {
                        "label": label, "fixture": str(fixture), "workspace": str(root),
                        "command": command, "env": env, "timeout": args.timeout,
                        "iterations": args.iterations, "operation": args.operation,
                    }
                    process = subprocess.run(
                        [sys.executable, str(HERE), "--worker"], input=json.dumps(job),
                        capture_output=True, text=True, timeout=args.timeout * 4, check=False,
                    )
                    if process.returncode:
                        raise BenchmarkError(f"{label} / {name}: {process.stderr.strip()}")
                    results[name].append(json.loads(process.stdout))
            summary = {name: summarize(trials) for name, trials in results.items()}
            matches = all(summary["Prettiest"][key] == summary["gopls"][key] for key in ("initial", "edited"))
            mismatched |= not matches
            print(json.dumps({
                "fixture": label, "bytes": len(data), "sha256": hashlib.sha256(data).hexdigest(),
                "operation": args.operation,
                "source": str(fixture), "versions": versions,
                "sessions": args.sessions, "warm_requests_per_session": args.iterations,
                "matched_initial_and_edited_targets": matches, "results": summary,
            }), flush=True)
    return int(mismatched)


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except (BenchmarkError, OSError, ValueError, subprocess.SubprocessError, TimeoutError) as error:
        raise SystemExit(str(error))
