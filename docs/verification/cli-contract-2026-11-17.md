# Format CLI migration candidate — 2026-11-17

This candidate implements D19's format-only migration. `format` never changes
source files without `--write`. It returns 1 when valid formatting would change,
0 when already formatted, and 2 for invalid input or an operational failure.
`format --write` returns 0 when formatting succeeds. The separate check command
and --check flag are absent. Lint/fix/capabilities are not implemented yet.

Standalone package:
`dist/cli-contract-2026-11-17/prettiest-darwin-arm64/`.
Its `MANIFEST.json` and checksum lists identify the exact committed source and
executable. Older packages remain preserved and retain their earlier interface.

One explicit file or stdin still emits formatted content on stdout. Malformed
input emits its original bytes with diagnostics and exit 2. A directory or
multiple path operands instead report files needing formatting on stderr and
leave stdout empty. This avoids concatenating unrelated source files.

## 1. Select the executable

From the repository root:

```sh
go build -o bin/prettiest-cli ./cmd/prettiest
prettiest_bin="$PWD/bin/prettiest-cli"
```

For the separate standalone package, open its directory and use
`prettiest_bin="$PWD/prettiest"` instead. Older packages retain their old behavior.

## 2. Verify report-only directory and explicit writes

```sh
cli_example_dir="$(mktemp -d)"
printf '%s\n' '{"a":1}' > "$cli_example_dir/example.json"
printf '%s\n' 'package example' 'func Value()int{return 1}' > "$cli_example_dir/example.go"
cp "$cli_example_dir/example.json" "$cli_example_dir/original.txt"
"$prettiest_bin" format "$cli_example_dir"
echo "$?"
cmp "$cli_example_dir/original.txt" "$cli_example_dir/example.json"
"$prettiest_bin" format --write "$cli_example_dir"
echo "$?"
"$prettiest_bin" format "$cli_example_dir"
echo "$?"
```

Expect two needs-formatting messages and exit 1 initially; `cmp` prints nothing.
Writing exits 0, then the unchanged directory run exits 0 with no needs-formatting
messages. Report-only mode never rewrites either input. Inputs use JSON and Go
through their existing formatters; Go tag alignment remains included.

## 3. Verify stdout and pipeline exit status

```sh
printf '%s\n' '{"a":1}' | "$prettiest_bin" format --language json
echo "$?"
"$prettiest_bin" format "$cli_example_dir/example.json"
echo "$?"
```

Expect formatted stdout and exit 1 for the unformatted stdin, then formatted
stdout and exit 0 for the already-written file. A successful transformation
whose text changes exits 1 even in a pipeline. Under `set -e`/`pipefail`, account
for that expected status explicitly; no implicit stdin exception is introduced.

## 4. Verify invalid-input precedence and command removal

```sh
printf '%s\n' '{"bad":' > "$cli_example_dir/broken.json"
cp "$cli_example_dir/broken.json" "$cli_example_dir/broken-original.txt"
"$prettiest_bin" format --write "$cli_example_dir/broken.json"
echo "$?"
cmp "$cli_example_dir/broken-original.txt" "$cli_example_dir/broken.json"
printf '%s\n' '{"changed":1}' > "$cli_example_dir/changed.json"
"$prettiest_bin" format "$cli_example_dir/changed.json" "$cli_example_dir/broken.json"
echo "$?"
"$prettiest_bin" check "$cli_example_dir/example.json"
echo "$?"
"$prettiest_bin" --help
```

Expect syntax diagnostics and exit 2 for invalid input, byte preservation, and
exit 2 for the mixed changed/invalid batch. `check` is rejected with exit 2 and
is absent from the supported-command list/help. `--check` is also unsupported.
Use format directly in CI.

## Scope and acceptance

This changes only CLI routing/reporting/exits. Formatting rules, source limits,
safe writes, exclusions, inspection and LSP remain as previously implemented.
There are no configuration or companion-tool changes. Go/native-call limits
and tag-alignment eligibility still apply. This candidate awaits user acceptance;
source review/manual checks do not establish broad corpus or editor acceptance.
Automated tests and old expectation updates follow acceptance.
