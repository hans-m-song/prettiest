import json
import os
import platform
import select
import statistics
import subprocess
import threading
import time
from pathlib import Path
from urllib.parse import unquote, urlparse

ROOT = Path(__file__).resolve().parent
INTERPRETER = ROOT / ".venv" / "bin" / "python"
RUFF = Path("/Volumes/Data/tmp/prettiest-python-study-20261124/uv-cache/archive-v0/QiZd0NzZVPetUneP/bin/ruff")
TY = Path("/Volumes/Data/tmp/prettiest-python-study-20261124/uv-cache/archive-v0/o1aOnAxQpg_VdpSg/bin/ty")
PYREFLY = Path("/Volumes/Data/tmp/prettiest-python-provider-comparison-20261125/uv-cache/archive-v0/XrhuqaJMBMpRTy1c/bin/pyrefly")
PYRIGHT = Path("/Volumes/Data/tmp/prettiest-python-provider-comparison-20261125/npm/node_modules/pyright/langserver.index.js")
PROVIDER_URI = (ROOT / "provider_probe" / "provider.py").as_uri()
CONSUMER_URI = (ROOT / "provider_probe" / "consumer.py").as_uri()
PROVIDER_V1 = "from httpx import Client\n\n\ndef build_value() -> Client:\n    return Client()\n"
PROVIDER_V2 = "from httpx import Client\n\n\ndef build_value() -> int:\n    return 0\n"
CONSUMER = "from provider_probe.provider import build_value\n\nvalue: int = build_value()\n"

SCRATCH_HOME = Path("/Volumes/Data/tmp/prettiest-python-provider-comparison-20261125/home")
SCRATCH_TMP = Path("/Volumes/Data/tmp/prettiest-python-provider-comparison-20261125/tmp")
SCRATCH_HOME.mkdir(parents=True, exist_ok=True)
SCRATCH_TMP.mkdir(parents=True, exist_ok=True)
CHILD_ENV = {
    "PATH": "/opt/homebrew/bin:/usr/bin:/bin:/usr/sbin:/sbin",
    "HOME": str(SCRATCH_HOME),
    "TMPDIR": str(SCRATCH_TMP),
    "VIRTUAL_ENV": str(ROOT / ".venv"),
    "PYTHONNOUSERSITE": "1",
}

def diagnostic_summary(params):
    return [
        {
            "code": d.get("code"),
            "message": d.get("message"),
            "range": d.get("range"),
            "severity": d.get("severity"),
        }
        for d in params.get("diagnostics", [])
    ]

def hover_text(result):
    if not result:
        return ""
    contents = result.get("contents", "")
    if isinstance(contents, str):
        return contents
    if isinstance(contents, list):
        parts = []
        for item in contents:
            parts.append(item if isinstance(item, str) else item.get("value", json.dumps(item)))
        return "\n".join(parts)
    if isinstance(contents, dict):
        return contents.get("value", json.dumps(contents))
    return str(contents)

class LspClient:
    def __init__(self, name, argv, settings=None):
        self.name = name
        self.argv = [str(x) for x in argv]
        self.settings = settings or {}
        self.buffer = bytearray()
        self.notifications = []
        self.request_id = 0
        self.started_at = time.perf_counter()
        self.log_path = Path("/Volumes/Data/tmp/prettiest-python-provider-comparison-20261125") / (name + ".stderr.log")
        self.log_file = self.log_path.open("wb")
        self.process = subprocess.Popen(
            self.argv,
            cwd=ROOT,
            env=CHILD_ENV,
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            stderr=self.log_file,
            bufsize=0,
        )

    def send(self, message):
        payload = json.dumps(message, separators=(",", ":")).encode("utf-8")
        self.process.stdin.write(
            b"Content-Length: " + str(len(payload)).encode("ascii") + b"\r\n\r\n" + payload
        )
        self.process.stdin.flush()

    def _read_message(self, timeout=8):
        deadline = time.perf_counter() + timeout
        while True:
            marker = self.buffer.find(b"\r\n\r\n")
            if marker >= 0:
                header = bytes(self.buffer[:marker]).decode("ascii", "replace")
                size = None
                for line in header.split("\r\n"):
                    if line.lower().startswith("content-length:"):
                        size = int(line.split(":", 1)[1].strip())
                if size is None:
                    raise RuntimeError(self.name + " sent an LSP message without Content-Length")
                start = marker + 4
                if len(self.buffer) >= start + size:
                    raw = bytes(self.buffer[start:start + size])
                    del self.buffer[:start + size]
                    return json.loads(raw.decode("utf-8"))
            if self.process.poll() is not None:
                self.log_file.flush()
                stderr = self.log_path.read_text(errors="replace")
                raise RuntimeError(self.name + " exited " + str(self.process.returncode) + ": " + stderr[-2000:])
            remaining = deadline - time.perf_counter()
            if remaining <= 0:
                raise TimeoutError(self.name + " LSP response timed out")
            ready, _, _ = select.select([self.process.stdout.fileno()], [], [], remaining)
            if not ready:
                raise TimeoutError(self.name + " LSP response timed out")
            chunk = os.read(self.process.stdout.fileno(), 65536)
            if not chunk:
                continue
            self.buffer.extend(chunk)

    def _handle_server_message(self, message):
        if "method" in message and "id" in message:
            method = message["method"]
            params = message.get("params", {})
            if method == "workspace/configuration":
                result = []
                for item in params.get("items", []):
                    section = item.get("section")
                    if self.name == "pyright" and section == "python":
                        result.append({
                            "pythonPath": str(INTERPRETER),
                            "analysis": {
                                "typeCheckingMode": "basic",
                                "diagnosticMode": "workspace",
                            },
                        })
                    else:
                        result.append({})
                self.send({"jsonrpc": "2.0", "id": message["id"], "result": result})
            elif method == "workspace/workspaceFolders":
                folders = params.get("workspaceFolders")
                if folders is None:
                    folders = [{"uri": ROOT.as_uri(), "name": ROOT.name}]
                self.send({"jsonrpc": "2.0", "id": message["id"], "result": folders})
            else:
                self.send({"jsonrpc": "2.0", "id": message["id"], "result": None})
            return
        if "method" in message:
            self.notifications.append(message)

    def receive(self, timeout=8):
        message = self._read_message(timeout)
        self._handle_server_message(message)
        return message

    def call(self, method, params, timeout=8):
        self.request_id += 1
        request_id = self.request_id
        self.send({"jsonrpc": "2.0", "id": request_id, "method": method, "params": params})
        deadline = time.perf_counter() + timeout
        while True:
            remaining = deadline - time.perf_counter()
            if remaining <= 0:
                raise TimeoutError(self.name + " request timed out: " + method)
            message = self.receive(remaining)
            if message.get("id") == request_id and ("result" in message or "error" in message):
                if "error" in message:
                    raise RuntimeError(self.name + " " + method + " error: " + json.dumps(message["error"]))
                return message.get("result")

    def notify(self, method, params):
        self.send({"jsonrpc": "2.0", "method": method, "params": params})

    def initialize(self, options=None):
        params = {
            "processId": os.getpid(),
            "rootUri": ROOT.as_uri(),
            "workspaceFolders": [{"uri": ROOT.as_uri(), "name": ROOT.name}],
            "capabilities": {
                "workspace": {
                    "configuration": True,
                    "workspaceFolders": True,
                },
                "textDocument": {
                    "publishDiagnostics": {"versionSupport": True},
                    "hover": {"contentFormat": ["markdown", "plaintext"]},
                    "definition": {"linkSupport": True},
                },
            },
            "clientInfo": {"name": "provider-comparison-probe", "version": "1"},
        }
        if options:
            params["initializationOptions"] = options
        result = self.call("initialize", params, timeout=20)
        self.notify("initialized", {})
        if self.name == "pyright":
            self.notify("workspace/didChangeConfiguration", {"settings": {
                "python": {
                    "pythonPath": str(INTERPRETER),
                    "analysis": {
                        "typeCheckingMode": "basic",
                        "diagnosticMode": "workspace",
                    },
                }
            }})
        return result

    def open(self, uri, text, version=1):
        self.notify("textDocument/didOpen", {
            "textDocument": {
                "uri": uri,
                "languageId": "python",
                "version": version,
                "text": text,
            }
        })

    def wait_diagnostics(self, uri, after=0, timeout=8):
        deadline = time.perf_counter() + timeout
        while True:
            for message in self.notifications[after:]:
                if message.get("method") == "textDocument/publishDiagnostics" and message.get("params", {}).get("uri") == uri:
                    return message.get("params", {})
            remaining = deadline - time.perf_counter()
            if remaining <= 0:
                return None
            try:
                self.receive(remaining)
            except TimeoutError:
                return None

    def hover(self, uri, line, character, timeout=8):
        result = self.call("textDocument/hover", {
            "textDocument": {"uri": uri},
            "position": {"line": line, "character": character},
        }, timeout=timeout)
        return {"raw": result, "text": hover_text(result)}

    def definition(self, uri, line, character):
        return self.call("textDocument/definition", {
            "textDocument": {"uri": uri},
            "position": {"line": line, "character": character},
        }, timeout=8)

    def change(self, uri, text, version):
        self.notify("textDocument/didChange", {
            "textDocument": {"uri": uri, "version": version},
            "contentChanges": [{"text": text}],
        })

    def shutdown(self):
        if self.process.poll() is None:
            try:
                self.call("shutdown", None, timeout=4)
                self.notify("exit", {})
                self.process.wait(timeout=4)
            except Exception:
                self.process.terminate()
                try:
                    self.process.wait(timeout=3)
                except subprocess.TimeoutExpired:
                    self.process.kill()
                    self.process.wait(timeout=3)
        self.log_file.flush()
        self.log_file.close()

class RssSampler:
    def __init__(self, clients):
        self.clients = clients
    def start(self):
        pass
    def finish(self):
        return {
            "available": False,
            "reason": "macOS sandbox denies process inspection (ps returns Operation not permitted); no RSS value recorded",
        }

def server_spec(kind):
    if kind == "ty":
        return [TY, "server"], None
    if kind == "pyrefly":
        return [PYREFLY, "lsp", "--indexing-mode", "lazy-blocking", "--build-system-blocking"], None
    if kind == "pyright":
        return ["/Users/axatol/.nvm/versions/node/v24.19.0/bin/node", PYRIGHT, "--stdio"], None
    raise ValueError(kind)

def reduce_definition(result):
    if isinstance(result, list):
        result = result[0] if result else None
    if not isinstance(result, dict):
        return result
    target = result.get("targetUri") or result.get("uri")
    selection = result.get("targetSelectionRange") or result.get("range")
    return {
        "uri": target,
        "line": selection.get("start", {}).get("line") if selection else None,
        "character": selection.get("start", {}).get("character") if selection else None,
    }

def run_pair(kind):
    argv, options = server_spec(kind)
    ruff = LspClient("ruff-" + kind, [RUFF, "server", "--quiet"])
    server = LspClient(kind, argv)
    sampler = RssSampler([ruff, server])
    sampler.start()
    result = {"provider": kind}
    try:
        ruff_init_start = time.perf_counter()
        ruff.initialize()
        result["ruff_initialize_ms"] = round((time.perf_counter() - ruff_init_start) * 1000, 1)
        server_init_start = time.perf_counter()
        server.initialize(options)
        result["type_server_initialize_ms"] = round((time.perf_counter() - server_init_start) * 1000, 1)
        result["type_server_spawn_to_initialize_ms"] = round((time.perf_counter() - server.started_at) * 1000, 1)
        result["ruff_spawn_to_initialize_ms"] = round((time.perf_counter() - ruff.started_at) * 1000, 1)

        ruff_cursor = len(ruff.notifications)
        type_cursor = len(server.notifications)
        ruff.open(PROVIDER_URI, PROVIDER_V1)
        ruff.open(CONSUMER_URI, CONSUMER)
        server.open(PROVIDER_URI, PROVIDER_V1)
        server.open(CONSUMER_URI, CONSUMER)
        result["ruff_initial_consumer_diagnostics"] = diagnostic_summary(ruff.wait_diagnostics(CONSUMER_URI, ruff_cursor, 6) or {})
        initial_diag = server.wait_diagnostics(CONSUMER_URI, type_cursor, 8)
        result["initial_consumer_diagnostics"] = diagnostic_summary(initial_diag or {})
        result["initial_consumer_diagnostics_received"] = initial_diag is not None

        hover_start = time.perf_counter()
        initial_hover = server.hover(CONSUMER_URI, 2, 15)
        result["initial_hover"] = initial_hover["text"]
        result["initial_hover_ms"] = round((time.perf_counter() - hover_start) * 1000, 1)
        result["initial_hover_mentions_client"] = "Client" in initial_hover["text"]
        definition = server.definition(CONSUMER_URI, 2, 15)
        result["definition_from_consumer"] = reduce_definition(definition)

        warm_samples = []
        for _ in range(8):
            started = time.perf_counter()
            server.hover(CONSUMER_URI, 2, 15)
            warm_samples.append(round((time.perf_counter() - started) * 1000, 2))
        result["warm_hover_ms"] = {
            "samples": warm_samples,
            "median": round(statistics.median(warm_samples), 2),
        }

        update_cursor = len(server.notifications)
        update_started = time.perf_counter()
        server.change(PROVIDER_URI, PROVIDER_V2, 2)
        ruff.change(PROVIDER_URI, PROVIDER_V2, 2)
        update_hover = None
        updated_at = None
        deadline = time.perf_counter() + 8
        while time.perf_counter() < deadline:
            candidate = server.hover(CONSUMER_URI, 2, 15, timeout=3)
            if "int" in candidate["text"] and "Client" not in candidate["text"]:
                update_hover = candidate
                updated_at = time.perf_counter()
                break
            time.sleep(0.05)
        result["after_unsaved_cross_file_edit_hover"] = update_hover["text"] if update_hover else None
        result["unsaved_cross_file_type_update_observed"] = update_hover is not None
        result["edit_to_updated_hover_ms"] = round((updated_at - update_started) * 1000, 1) if updated_at else None
        updated_diag = server.wait_diagnostics(CONSUMER_URI, update_cursor, 1.5)
        result["consumer_diagnostics_after_edit"] = diagnostic_summary(updated_diag or {})
        result["consumer_diagnostics_after_edit_received"] = updated_diag is not None
        result["ruff_diagnostics_after_edit"] = diagnostic_summary(
            ruff.wait_diagnostics(CONSUMER_URI, len(ruff.notifications), 0.5) or {}
        )

        result["versions"] = {
            "ruff": subprocess.check_output([str(RUFF), "--version"], text=True).strip(),
            "type_server": {
                "ty": subprocess.check_output([str(TY), "--version"], text=True).strip(),
                "pyrefly": subprocess.check_output([str(PYREFLY), "--version"], text=True).strip(),
                "pyright": "pyright " + subprocess.check_output([str(PYRIGHT.parent.parent / ".bin" / "pyright"), "--version"], text=True).strip(),
            }[kind],
        }
    finally:
        result["rss"] = sampler.finish()
        server.shutdown()
        ruff.shutdown()
    return result

def main():
    # A single fresh process pair per provider; this is an exploratory smoke, not a benchmark suite.
    results = [run_pair(kind) for kind in ("ty", "pyrefly", "pyright")]
    output = {
        "workspace": {
            "project": "encode/httpx",
            "tag": "0.28.1",
            "archive_sha256": "61fe412dd34b6d95197feb9dbfb6a6e2c749197b67287b2f75925ec257bb41ae",
            "interpreter": str(INTERPRETER),
            "python": subprocess.check_output([str(INTERPRETER), "--version"], text=True).strip(),
            "platform": platform.platform(),
            "machine": platform.machine(),
        },
        "method": {
            "pairs": "Ruff LSP plus each type-server LSP running concurrently over the same workspace",
            "changed_buffer": "provider_probe/provider.py changed in-memory from returning httpx.Client to returning int; consumer.py remained open and unchanged",
            "hover_position": "provider_probe/consumer.py line 3, within build_value call",
            "warm_hover_repetitions": 8,
            "rss_measurement": "unavailable; macOS sandbox denied process inspection",
            "caveat": "one cold process pair per provider on one machine; timings and RSS are exploratory observations, not statistically robust benchmark claims",
        },
        "results": results,
    }
    target = Path("/Volumes/Data/tmp/prettiest-python-provider-comparison-20261125/results.json")
    target.write_text(json.dumps(output, indent=2) + "\n")
    print(json.dumps(output, indent=2))

if __name__ == "__main__":
    main()
