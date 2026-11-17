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
./bin/prettiest check file.json
./bin/prettiest format --write file.json
```

Put flags before operands. `--stdin-filepath name.json` selects JSON for stdin;
`format file.json` writes to stdout. Use `inspect file.json` for a syntax tree.
Check exits 1 for formatting differences; invalid input or an operational error
exits 2. Invalid files are never rewritten. No configuration files are read.
See the [roadmap](docs/roadmap.md) and [B03 verification steps](docs/milestones/01-json-cli/M01-T03-formatting-cli.md).

For the Go candidate, use `format file.go` or `format --language go` on stdin.
See the [Go tag-alignment verification guide](docs/verification/go-tags-2026-11-17.md)
or the [original Go candidate](docs/verification/go-format-2026-11-17.md).

The [overnight verification guide](docs/verification/overnight-2026-11-17.md)
covers the new candidate slices. The [delivery record](docs/verification/delivery-2026-11-17.md)
links the local package, measurements and current limits.
