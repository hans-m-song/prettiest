# Project overview

Design baseline accepted — 2026-11-16.

## Direction established in discussion

Build a fast formatter inspired by Prettier, together with our own Tree-sitter-style parsing infrastructure. Go is the preferred implementation language; Rust or Zig should be reconsidered only for a concrete technical reason.

The authoritative agreement and its limits are in [canonical decisions](decisions.md). This overview summarizes the architecture; it does not override those decisions.

- Start with JSON; TypeScript is the proposed next language for proving broader grammar support.
- Reimplement the grammar compiler and parser runtime in this project rather than embed Tree-sitter.
- Start from Tree-sitter's existing grammars and implementation for the Go translation, making necessary changes while keeping divergence small.
- Accept Tree-sitter grammar definitions, with grammar.json selected as the first canonical input and a one-to-one representation of supported grammar constructs.
- Compile all language grammars, scanners, and formatting rules into the binary. Adding languages requires rebuilding; there is no plugin or dynamic grammar system.
- Follow Tree-sitter's malformed-input recovery for useful partial trees and incremental parsing. Formatting invalid input preserves the whole document and reports diagnostics; partial formatting is deferred.
- Deliver CLI first, then LSP over stdio.
- Defer a thin VS Code extension and prettier-vscode workflow parity until after CLI/LSP delivery.
- Keep project documentation and task tracking in local Markdown.
- Start from Prettier formatting defaults and evolve our style independently; exact ongoing output compatibility is not required.
- Start with built-in formatting defaults only; configuration files/style overrides are deferred and Prettier configuration compatibility is not required.
- Defer TSX to separate coverage beyond initial TypeScript support.

The user accepted M00's documentation/design baseline on 2026-11-16. Source-batch approval and acceptance of implemented behavior remain separate. No source implementation exists.

## Proposed architecture

```text
Build: grammar.json + Go scanners + formatting rules
          → our Go grammar compiler → generated Go tables → binary

CLI ─────────────────────┐
                         ├→ built-in defaults → our parser → syntax tree
Editor → LSP server ─────┘                                ↓
                                               language formatting rules
                                                         ↓
                                                shared layout renderer
```

When delivered later, the VS Code extension starts the server and supplies editor-specific settings and commands. Formatting logic remains in Go. Generic LSP clients use the same server.

Grammar compatibility does not establish identical syntax trees, error recovery, incremental behavior, query support, or Prettier output. Each requires a stated contract and evidence. Retain original source bytes alongside tree spans so whitespace and erroneous text remain available even when absent from ordinary syntax nodes.

## Scope of editor parity

The reference is [prettier/prettier-vscode](https://github.com/prettier/prettier-vscode), not general language intelligence. The deferred VS Code target covers document/selection formatting, save workflows, settings/configuration, exclusions, forcing, commands, and operational feedback for supported languages. It does not gate the CLI or stdio delivery.

npm module loading and Prettier plugins conflict with the agreed built-in implementation. Prettier defaults are the initial style baseline, with no initial configuration file. The [decision register](open-questions.md) resolves JSON validity, malformed-formatting behavior, initial macOS arm64 delivery and explicit deferrals under user delegation. Later VS Code workflows use the shared defaults; later configuration requires separate scope. Completion, type checking, navigation, and debugging are not part of this formatter roadmap.

## Evidence and references

Primary sources inspected during planning on 2026-11-16:

- [Tree-sitter grammar generation](https://tree-sitter.github.io/tree-sitter/cli/generate.html): grammar.json can be used without reevaluating grammar.js.
- [Tree-sitter DSL](https://tree-sitter.github.io/tree-sitter/creating-parsers/2-the-grammar-dsl.html): grammar constructs, precedence, conflicts, tree fields, and external scanner declarations.
- [TypeScript grammar repository](https://github.com/tree-sitter/tree-sitter-typescript): candidate grammar and external scanner implementation. Pin a revision in M00.
- [Prettier printer architecture](https://prettier.io/docs/technical-details): language printers produce a layout document.
- [prettier-vscode behavior](https://github.com/prettier/prettier-vscode/blob/main/README.md) and [manifest](https://github.com/prettier/prettier-vscode/blob/main/package.json): baseline editor workflows. Pin a revision in M00.
- [LSP formatting contract](https://github.com/microsoft/language-server-protocol/blob/gh-pages/_specifications/lsp/3.18/language/formatting.md): formatting returns edits for the editor to apply. Select the supported protocol version in M00.

References to moving branches describe planning evidence, not a pinned compatibility promise.

## Project records

[Canonical decisions](decisions.md) owns agreed direction. [Roadmap](roadmap.md) owns milestone order and links to task records. [Structure](structure.md) describes proposed modules. [Decision register](open-questions.md) records the resolved initial choices. Task files own implementation and acceptance state. Agent checkpoints link to those records rather than duplicate their status.
