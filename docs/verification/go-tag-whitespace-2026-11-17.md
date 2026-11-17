# Go tag whitespace correction — 2026-11-17

R2 removes existing separator spaces after the last complete tag entry, before
the closing backtick. It preserves spaces inside quoted values and standalone
rows' internal gaps. Multi-row positional columns, ragged/repeated-key behavior
and CLI/LSP sharing remain as in R1. User acceptance remains pending.

The current verified candidate is `./bin/prettiest`. Its package/manifest,
checksum lists and archive are under `./bin/prettiest-darwin-arm64/`.
Historical dist packages retain their earlier behavior.

## Verify your file

From the repository root:

```sh
./bin/prettiest format ../watchdog/main.go
echo "$?"
./bin/prettiest format --write ../watchdog/main.go
echo "$?"
./bin/prettiest format --write ../watchdog/main.go
```

The first command previews the output and returns 1 if changes are needed.
Explicit write removes the gap and returns 0; the second write should report
unchanged. A final entry such as `default:"."` ends immediately before the closing
backtick. A value such as `usage:"keep two spaces  "` retains its quoted spaces.

## Disposable singleton example

```sh
tag_space_dir="$(mktemp -d)"
printf '%s\n' 'package example' 'type S struct {' \
  'A string `first:"keep  "   second:"x"      `' \
  '}' > "$tag_space_dir/example.go"
./bin/prettiest format "$tag_space_dir/example.go"
echo "$?"
```

Expect `first:"keep  "   second:"x"` with no separator spaces before the closing
backtick: two spaces inside the first quoted value and three spaces between
entries remain. Read-only formatting returns 1. Use --write and format again
to verify stable output/exit 0.

Existing raw ASCII/simple-field eligibility and malformed-input preservation
still apply. This is not a global trim of literal contents. Build/static/source
review and manual checks precede user acceptance; automated tests follow it.
