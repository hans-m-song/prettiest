#!/usr/bin/env python3
"""Compare scoped editor results from Prettiest and an upstream LSP on identical buffers."""
import argparse
import json
from pathlib import Path
import runpy
import subprocess
import tempfile

Client = runpy.run_path(str(Path(__file__).with_name("benchmark-go-document-symbols.py")))["Client"]

GO = """package fixture
// Rate is measured in Hz.
const Rate = 7
type Engine struct{ Speed int }
func (e *Engine) Start() {}
func probe(e Engine){ _ = Rate; _ = e.Speed }
"""
PYTHON = '''def size(count: int) -> int:
    """Compute the result."""
    result = count + 1
    return result
answer = size(7)
'''


def probe(command, folder, source_file, source, language):
    uri = source_file.as_uri()
    process = subprocess.Popen(command, cwd=folder, stdin=subprocess.PIPE, stdout=subprocess.PIPE)
    client = Client(process, 40)
    try:
        client.request("initialize", {"rootUri": folder.as_uri(), "capabilities": {},
                                      "workspaceFolders": [{"uri": folder.as_uri(), "name": "fixture"}]})
        client.notify("initialized", {})
        client.notify("textDocument/didOpen", {"textDocument": {
            "uri": uri, "languageId": language, "version": 1, "text": source}})

        def query(method, line, needle, advance=1, **extra):
            column = source.splitlines()[line].index(needle) + advance
            return client.request("textDocument/" + method, {"textDocument": {"uri": uri},
                                  "position": {"line": line, "character": column}, **extra})["result"]

        if language == "go":
            hover = query("hover", 5, "Rate")
            items = query("completion", 5, ".Speed")
            labels = sorted(item["label"] for item in (items if isinstance(items, list) else items["items"]))
            result = {"documentation": "Rate is measured in Hz." in str(hover), "members": labels}
        else:
            locations = []
            for line, name in [(2, "count"), (3, "result"), (4, "size")]:
                targets = query("definition", line, name)
                assert len(targets) == 1, targets
                target = targets[0]
                assert target.get("targetUri", target.get("uri")) == uri, target
                start = (target.get("targetSelectionRange") or target["range"])["start"]
                locations.append([start["line"], start["character"]])
            refs = query("references", 0, "size", context={"includeDeclaration": False})
            result = {"definitions": locations, "documentation": "Compute the result." in str(query("hover", 4, "size")),
                      "references": sorted([r["range"]["start"]["line"], r["range"]["start"]["character"]] for r in refs)}
        client.request("shutdown", {})
        client.notify("exit", {})
        process.wait(timeout=8)
        return result
    finally:
        if process.poll() is None:
            process.kill()
            process.wait()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--prettiest", required=True, type=Path)
    parser.add_argument("--gopls", type=Path)
    parser.add_argument("--pyright-langserver", type=Path)
    args = parser.parse_args()
    if not args.gopls and not args.pyright_langserver:
        parser.error("provide --gopls or --pyright-langserver")
    with tempfile.TemporaryDirectory() as scratch:
        for lang, upstream, filename, source, expected in [
                ("go", args.gopls, "probe.go", GO, {"documentation": True, "members": ["Speed", "Start"]}),
                ("python", args.pyright_langserver, "probe.py", PYTHON,
                 {"definitions": [[0, 9], [2, 4], [0, 4]], "documentation": True, "references": [[4, 9]]})]:
            if not upstream:
                continue
            folder = (Path(scratch) / lang).resolve()
            folder.mkdir()
            if lang == "go":
                (folder / "go.mod").write_text("module example.test/fixture\n\ngo 1.27\n")
            path = folder / filename
            path.write_text(source)
            candidates = ([str(args.prettiest.resolve()), "lsp"], [str(upstream.resolve()), "serve" if lang == "go" else "--stdio"])
            for command in candidates:
                actual = probe(command, folder, path, source, lang)
                if actual != expected:
                    raise SystemExit(f"{command[0]} {lang}: {actual!r} != {expected!r}")
            print(lang, json.dumps(expected, ensure_ascii=False))


if __name__ == "__main__":
    main()
