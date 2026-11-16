# Prettiest

A formatter and fault-tolerant parsing engine planned in Go, following Prettier and Tree-sitter with languages built into a single binary.

## Features

**Implemented:** No executable features yet. The initial design and roadmap are complete.

**Planned:**

- JSON formatting through the CLI, followed by LSP over stdio.
- Built-in formatting defaults, starting from Prettier's defaults.
- Fault-tolerant syntax trees and diagnostics; malformed formatting preserves the input.
- TypeScript support and incremental parsing.
- File checking and safe writes; VS Code integration later.

## Quickstart

There is no build or install command yet. Start with the [roadmap](docs/roadmap.md) and [first implementation slice](docs/milestones/00-contracts/first-source-batches.md).
