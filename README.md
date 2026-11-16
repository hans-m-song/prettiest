# Prettiest

A formatter and fault-tolerant parsing engine being built in Go, following Prettier and Tree-sitter with languages built into a single binary.

## Features

**Implemented:**

- Build-time JSON grammar compilation into Go tables.
- CLI syntax-tree inspection with fields, byte spans and retained source.

**Planned:**

- JSON formatting through the CLI, followed by LSP over stdio.
- Built-in formatting defaults, starting from Prettier's defaults.
- Fault-tolerant syntax trees and diagnostics; malformed formatting preserves the input.
- TypeScript support and incremental parsing.
- File checking and safe writes; VS Code integration later.

## Quickstart

Requires Go 1.27.1. The initial target is macOS arm64.

```sh
go build -o bin/prettiest ./cmd/prettiest
printf '%s\n' '{"a":[1e+2,{"b":true}],"a":null}' | ./bin/prettiest inspect --language json
```

Use `inspect file.json` for a file or add `--json` before the filename for a
source-backed JSON dump. Formatting and malformed-input recovery are not available
yet. See the [roadmap](docs/roadmap.md) and [B01 verification steps](docs/milestones/01-json-cli/M01-T01-grammar-compilation.md).
