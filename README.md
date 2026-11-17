# Prettiest

A formatter and fault-tolerant parsing engine being built in Go, following Prettier and Tree-sitter with languages built into a single binary.

## Features

**Implemented:**

- Build-time JSON grammar compilation into Go tables.
- CLI syntax-tree inspection with fields, byte spans and retained source.
- Recovered JSON trees with ERROR/MISSING markers and diagnostics.
- JSON formatting with built-in Prettier-style defaults.
- Stdin/stdout, formatting checks, safe writes and built-in exclusions.
- Malformed formatting preserves the input with diagnostics.
- JSON LSP over stdio: unsaved buffers, formatting, diagnostics and UTF-16 synchronization.
- Conservative JSON subtree reuse and parser-work inspection.
- Go CLI/LSP formatting using Go's printer, with struct-tag alignment (candidate).

**Planned:**

- TypeScript support and broader incremental parsing.
- TOML, YAML, Swift, Markdown with fenced code, JSX, HTML and CSS.
- Go syntax-tree inspection and incremental parsing.
- VS Code integration later.

## Quickstart

Requires Go 1.27.1. The initial target is macOS arm64.

```sh
go build -o bin/prettiest ./cmd/prettiest
printf '%s\n' '{"a":1,"b":[2,3]}' | ./bin/prettiest format --language json
./bin/prettiest format file.json
./bin/prettiest format --write file.json
```

Put flags before operands. `--stdin-filepath name.json` selects JSON for stdin;
`format file.json` writes to stdout. Multiple files or a directory report files
needing formatting on stderr. Without `--write`, format exits 1 if changes are
needed, including for stdin; otherwise it exits 0. Successful `--write` exits 0.
Invalid input or operational errors exit 2. Invalid files are never rewritten.
Use `inspect file.json` for a syntax tree. No configuration files are read.
See the [roadmap](docs/roadmap.md) and [B03 verification steps](docs/milestones/01-json-cli/M01-T03-formatting-cli.md).

For the Go candidate, use `format file.go` or `format --language go` on stdin.
The [current CLI verification guide](docs/verification/cli-contract-2026-11-17.md)
covers the new exits and removal of `check`. Lint/fix and capability-discovery
commands remain planned.

The [positional tag-column guide](docs/verification/go-tag-columns-2026-11-17.md)
covers alignment across differing tag keys and row lengths.
Use `./bin/prettiest` for verified candidates; the
[tag whitespace guide](docs/verification/go-tag-whitespace-2026-11-17.md)
covers removal of trailing separator spaces.

The [Go tag guide](docs/verification/go-tags-2026-11-17.md) and
[original Go guide](docs/verification/go-format-2026-11-17.md) describe retained
candidates using their earlier CLI contract.

The [overnight verification guide](docs/verification/overnight-2026-11-17.md)
covers the new candidate slices. The [delivery record](docs/verification/delivery-2026-11-17.md)
links the local package, measurements and current limits.
