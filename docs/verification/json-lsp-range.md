# Verify JSON range formatting over LSP

Start the manual console from the checkout:

```sh
python3 docs/verification/lsp-session.py ./bin/prettiest
```

From the extracted package, run `python3 lsp-session.py ./prettiest`.

In the console, initialize and open an unsaved JSON snapshot:

```python
request("initialize", {"capabilities": {}}, "init")
send("initialized", {})
uri = "file:///tmp/prettiest-range-example.json"
source = '{\n  "sample": [1,2,3],\n  "other": [4,5]\n}\n'
send("textDocument/didOpen", {"textDocument": {"uri": uri, "languageId": "json", "version": 1, "text": source}})
opts = {"tabSize": 2, "insertSpaces": True}
selection = {"start": {"line": 1, "character": 14}, "end": {"line": 1, "character": 17}}
params = {"textDocument": {"uri": uri}, "range": selection, "options": opts}
request("textDocument/rangeFormatting", params, "range")
```

Expect `documentRangeFormattingProvider: true` on initialization. The
range request expands to the array at line 1, character 12 through
character 19 and returns a single replacement `[1, 2, 3]`. Applying that
edit leaves every byte outside the array unchanged, including the
`"other"` array. The server reads the open editor snapshot.

Apply the edit as an incremental change, then format the same region again:

```python
send("textDocument/didChange", {"textDocument": {"uri": uri, "version": 2}, "contentChanges": [{"range": {"start": {"line": 1, "character": 12}, "end": {"line": 1, "character": 19}}, "text": "[1, 2, 3]"}]})
request("textDocument/rangeFormatting", params, "again")
finish()
```

Expect an empty edit list for the second formatting request. A client
that already connects to Prettiest over stdio can use its normal
**Format Selection** command on a JSON buffer.

[Scope and large-file follow-ups](../milestones/06-release/M06-T04-large-input.md#c--format-a-selected-range)

## Large JSON in VS Code

From the checkout, install the candidate VSIX and reload the window.
It uses the existing local Prettiest extension ID.

```sh
code --install-extension ./bin/prettiest-local-range-darwin-arm64.vsix --force
```

Generate a nested object of about 8.6 MB:

```sh
python3 -c 'import json; entries = {f"p{i:05}": "x" * 97 for i in range(74500)}; entries["café🚀"] = [1,2,3]; print(json.dumps({"packages": entries}, ensure_ascii=False, indent=2).replace("[\n      1,\n      2,\n      3\n    ]", "[1,2,3]"))' > /tmp/prettiest-large-range.json
```

Open the file as JSON. Near EOF, select `[1,2,3]` after `"café🚀"` and invoke
**Format Selection With… → Prettiest**. Expect `[1, 2, 3]` and unchanged text
outside the selection. Remove the last closing brace and format the selection
again to verify that malformed input yields no edit.
