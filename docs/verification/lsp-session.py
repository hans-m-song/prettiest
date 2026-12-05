"""Manual LSP console: python3 lsp-session.py /absolute/path/to/prettiest.

Only explicitly entered send/request calls drive the server. This is a small
stdio client for human verification, not an automated test suite.
"""

import code
import json
import queue
import subprocess
import sys
import threading

if len(sys.argv) != 2:
    raise SystemExit("usage: python3 lsp-session.py /path/to/prettiest")

server = subprocess.Popen([sys.argv[1], "lsp"], stdin=subprocess.PIPE, stdout=subprocess.PIPE)
messages = queue.Queue(maxsize=64)


def read_messages():
    try:
        while True:
            header = {}
            while True:
                line = server.stdout.readline()
                if not line:
                    messages.put(EOFError("server output closed"))
                    return
                if line == b"\r\n":
                    break
                name, value = line.decode("ascii").split(":", 1)
                header[name.lower()] = value.strip()
            body = server.stdout.read(int(header["content-length"]))
            messages.put(json.loads(body))
    except (OSError, ValueError, KeyError, RecursionError) as error:
        messages.put(error)


threading.Thread(target=read_messages, daemon=True).start()


def send(method, params=None, request_id=None):
    value = {"jsonrpc": "2.0", "method": method}
    if params is not None:
        value["params"] = params
    if request_id is not None:
        value["id"] = request_id
    body = json.dumps(value, ensure_ascii=False).encode("utf-8")
    server.stdin.write(f"Content-Length: {len(body)}\r\n\r\n".encode("ascii") + body)
    server.stdin.flush()


def receive(timeout=5):
    value = messages.get(timeout=timeout)
    if isinstance(value, Exception):
        raise value
    print(json.dumps(value, ensure_ascii=False, indent=2))
    return value


def request(method, params=None, request_id=1):
    send(method, params, request_id)
    while True:
        value = receive()
        if value.get("id") == request_id:
            return value


def finish():
    request("shutdown", request_id="shutdown")
    send("exit")
    print("server exit status:", server.wait(timeout=5))


print("Server started. Use send(), receive(), request(), finish(); see the verification guide.")
# A basic console avoids Python's automatic interactive startup/history hook.
try:
    code.InteractiveConsole(locals=globals()).interact(banner="", exitmsg="")
finally:
    if server.poll() is None:
        server.terminate()
        try:
            server.wait(timeout=5)
        except subprocess.TimeoutExpired:
            server.kill()
            server.wait()
