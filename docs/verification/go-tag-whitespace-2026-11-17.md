# Go tag whitespace correction — 2026-11-17

R3 removes existing separator spaces after the opening backtick as well as
after the last complete entry before the closing backtick. It preserves spaces
inside quoted values and standalone rows' internal gaps. Multi-row positional
columns, ragged/repeated-key behavior and CLI/LSP sharing remain. Empty or
whitespace-only tags remain untouched. Acceptance/protection status is recorded
in [M07-T11](../milestones/07-language-support/M07-T11-go-tag-alignment.md).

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
Explicit write removes boundary gaps and returns 0; the second write should
report unchanged. The first entry starts immediately after the opening backtick
and the last ends immediately before the closing backtick. A value such as
`usage:"  keep two spaces  "` retains its quoted spaces at both ends.

## Disposable singleton example

```sh
tag_space_dir="$(mktemp -d)"
printf '%s\n' 'package example' 'type S struct {' \
  'A string `    first:"  keep  "   second:"x"      `' \
  '}' > "$tag_space_dir/example.go"
./bin/prettiest format "$tag_space_dir/example.go"
echo "$?"
```

Expect `first:"  keep  "   second:"x"` immediately inside the backticks: two
spaces at each end of the first quoted value and three spaces between entries
remain. Read-only formatting returns 1. Use --write and format again
to verify stable output/exit 0.

Existing raw ASCII/simple-field eligibility and malformed-input preservation
still apply. This is not a global trim of literal contents. Build/static/source
review and manual checks precede user acceptance; automated tests follow it.
