# JSON LSP range fixtures

These fixed outputs cover UTF-16 range expansion after an emoji, malformed
input, an empty selection, and cancelled or superseded requests.
`npm-lockfile.edits.txt` uses the existing 437,638-byte npm CLI v12.2.2
[fixture](../../../format/testdata/json-fixtures/npm-cli-lock/input.json.txt).
Its selection spans the final `os` array at zero-based lines 6016 to 6018.
The expected edit compacts that array to `["darwin"]`.

`large-nested.edits.txt` covers a selection after an emoji near the end of
an 8.57 MB generated nested object. The test also removes the root closing
brace and expects an empty edit list for the same selection.

```sh
CGO_ENABLED=0 go test ./internal/lsp/... -count=1
CGO_ENABLED=0 go test ./internal/lsp -run '^$' -bench '^BenchmarkJSONRangeFixtures$' -benchmem -benchtime=250ms -count=3
```

The benchmark checks the edit against its static fixture before timing.
It times the server's range worker, including position mapping. Document
setup, cache preparation, JSON-RPC transport and editor work are outside
the timed loop. Cold runs parse and validate the snapshot. Cached runs
reuse its validated tree.
