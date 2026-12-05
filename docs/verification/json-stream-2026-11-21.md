# Verify large JSON object formatting

Use the cgo-free macOS arm64 candidate at `./bin/prettiest` from the
checkout. In the extracted package, the executable is `./prettiest`.

## CLI

From the checkout, compare the output for the pinned npm CLI lockfile
with the expected output from Prettier 3.10.1 in `json` mode.

```sh
fixture=internal/format/testdata/json-fixtures/npm-cli-lock
result=$(mktemp)
./bin/prettiest format --stream --language json "$fixture/input.json.txt" > "$result" || [ "$?" -eq 1 ]
cmp "$result" "$fixture/want.json.txt"
./bin/prettiest format --stream --language json < "$result" > /dev/null
```

Expect `cmp` to be silent and the final command to exit 0. The first
command exits 1 when formatting changes the output.

For a late syntax error, remove the last closing brace of a JSON object
and run the same command on the copy. Expect exit 2, a diagnostic with a
zero-based byte offset and stdout equal to the invalid input. Try a root
array to check that unsupported input reports exit 2 without emitting
formatted bytes.

## Editor

Use a JSON object with more than 1 MiB of text and a line break between the
opening brace and the first member. This command generates a local example
with a large nested `packages` object.

```sh
demo=$(mktemp -d)
python3 -c 'print("{\n\"packages\":{\n"+",\n".join("\"node_modules/package-%05d\":{\"version\":\"1.0.0\",\"items\":[1,2,3]}" % i for i in range(20000))+"\n}\n}")' > "$demo/large.json"
```

Open `large.json` in an editor connected to `./bin/prettiest lsp`. Insert an
unsaved space before the first array comma and invoke **Format Document**.
Expect the nested object to be indented and the arrays to become
`[1, 2, 3]`. Run **Format Document** again and confirm the buffer stays the
same. After removing the root closing brace, expect a diagnostic and the
buffer to stay the same on **Format Document**.

You can also drive the server over stdio with
`python3 docs/verification/lsp-session.py ./bin/prettiest`. Send
`textDocument/didOpen` with language ID `json` and the unsaved source, then
request `textDocument/formatting`. Send `initialize` and `initialized`
first. The console's `send()` and `messages.get(timeout=30)` let you
inspect the response without printing the entire edit.

## Limits

Stream mode formats one root object from a file or stdin, with staged
stdout and no in-place write. It accepts up to 256 MiB of source and
128 MiB of output. Large objects need a line break before their first
member. Members above 256 KiB must have an object value that can be split
recursively. The stream allows eight framed object levels, 256 structural
levels, and up to 4 MiB for one rendered fragment. A compact root up to
256 KiB uses the ordinary formatter. The CLI needs temporary space for
both input and output. A shape or resource limit can stop processing
before a later syntax error is reached.

For JSON snapshots at least 1 MiB, LSP tries the same bounded formatter
against the synchronized editor text. Other JSON shapes use the ordinary
formatter and its memory profile. The protocol still buffers messages and
the server keeps the document and line index. The document limit is 64 MiB
and one million lines. The bounded route stages changed output in a private
temporary file. Whole-document formatting returns one standard response
with a single replacement after trimming matching bytes at each end.
The replacement text is limited to 20 MiB. Automatic viewport scheduling
belongs to a later slice.
