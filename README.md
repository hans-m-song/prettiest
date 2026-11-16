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

**Planned:**

- LSP over stdio.
- TypeScript support and incremental parsing.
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
