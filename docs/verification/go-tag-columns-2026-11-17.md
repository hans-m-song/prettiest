# Positional Go tag columns — 2026-11-17

This candidate corrects the original matching-key restriction. It aligns the
first tag entry in each row with the first entry in other rows, the second with
the second, etc., regardless of their keys. Entry width includes the key, colon
and raw quoted value. It preserves each row's entry order and exact values and
escapes. Shorter rows and repeated keys work without adding entries/trailing
padding. CLI and LSP share the AST transformation before native printing.

Package: `dist/go-tag-columns-2026-11-17/prettiest-darwin-arm64/`.
Its manifest and checksums identify the candidate. Earlier packages, including
`dist/cli-contract-2026-11-17`, retain the old matching-key implementation.

## CLI walkthrough

From the repository root:

```sh
go build -o bin/prettiest-tag-columns ./cmd/prettiest
prettiest_bin="$PWD/bin/prettiest-tag-columns"
```

Or open the new package directory and set `prettiest_bin="$PWD/prettiest"`.
Create a disposable file with the screenshot's mixed key order:

```sh
tag_example_dir="$(mktemp -d)"
printf '%s\n' \
  'package example' \
  'type Args struct {' \
  'Config string `flag:"config" env:"CONFIG_FILENAME" default:"watchdog.yaml" usage:"path to config file"`' \
  'LogLevel string `flag:"log-level" default:"info" env:"LOG_LEVEL" usage:"log level"`' \
  'Directory string `flag:"dir" env:"DIRECTORY" default:"." usage:"directory to watch"`' \
  '}' > "$tag_example_dir/example.go"
"$prettiest_bin" format "$tag_example_dir/example.go"
echo "$?"
```

Expect aligned columns and exit 1:

```go
package example

type Args struct {
	Config    string `flag:"config"    env:"CONFIG_FILENAME" default:"watchdog.yaml" usage:"path to config file"`
	LogLevel  string `flag:"log-level" default:"info"        env:"LOG_LEVEL"         usage:"log level"`
	Directory string `flag:"dir"       env:"DIRECTORY"       default:"."             usage:"directory to watch"`
}
```

Notice that `default` stays before `env` on LogLevel. The operation aligns
positions, not matching key names. Then:

```sh
"$prettiest_bin" format --write "$tag_example_dir/example.go"
echo "$?"
cp "$tag_example_dir/example.go" "$tag_example_dir/once.txt"
"$prettiest_bin" format --write "$tag_example_dir/example.go"
cmp "$tag_example_dir/once.txt" "$tag_example_dir/example.go"
"$prettiest_bin" format "$tag_example_dir/example.go"
echo "$?"
```

Expect successful write/exit 0, unchanged on the second write, no cmp output,
and unchanged formatting/exit 0. There is no separate check command/flag.

## LSP walkthrough

Use the packaged `lsp-session.py`, or from the repository root:

```sh
python3 docs/verification/lsp-session.py "$prettiest_bin"
```

At the console:

```python
request("initialize", {"capabilities": {}}, request_id=1)
send("initialized", {})
uri = "file:///tmp/positional-tags.go"
text = 'package example\ntype S struct {\nA string `longkey:"a" x:"one"`\nB string `b:"longer" different:"two"`\nC string `only:"last"`\n}\n'
send("textDocument/didOpen", {"textDocument": {"uri": uri, "languageId": "go", "version": 1, "text": text}})
request("textDocument/formatting", {"textDocument": {"uri": uri}, "options": {"tabSize": 2, "insertSpaces": True}}, request_id=2)
finish()
```

Expect one whole-document edit. The second entries align despite their
different keys; row C gains no extra entry or padding before its closing
backtick. Shutdown returns null and process exit 0.

## Limits and acceptance

Printable-ASCII single-line raw tags on supported simple named-field layouts
remain the eligible slice. Blank lines, standalone comments, tagless fields,
malformed/interpreted/non-ASCII/multiline tags and unsupported type layouts
still break groups. Nested structs remain independent. Source/AST/output and
128 MiB aggregate rebuilt-tag guards, cancellation checks and native-call
limitations remain unchanged. This changes raw tag-string spacing and extends
gofmt; it does not promise universal raw-string/type-identity equivalence.

Source review, build/static checks and controlled manual verification precede
user acceptance. No automated tests are added or run until acceptance. The
M07-T11 task owns exact source/artifact identities and observed evidence.
