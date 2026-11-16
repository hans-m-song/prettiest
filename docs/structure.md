# Proposed module structure

Design proposal — 2026-11-16. These describe responsibilities, not source directories already created. M00-T02 must settle interfaces before implementation.

The concrete M00 proposal is in [parser design](milestones/00-contracts/parser-design.md); proposed first-source ownership/paths are in [B01–B03](milestones/00-contracts/first-source-batches.md). Both await user acceptance.

| Module | Responsibility | Key interface constraint |
| --- | --- | --- |
| Grammar model/compiler | Translate Tree-sitter's existing implementation into Go; decode grammar JSON and construct lexer/parser tables and node metadata | Deterministic generation; unsupported constructs fail explicitly |
| Lexer/parser runtime | Contextual tokenization, parsing, ambiguity handling, error recovery | Useful partial results with explicit errors/limits; retains original source |
| Syntax trees and edits | Node/field/span access, snapshots, edit mapping and eventual subtree reuse | Byte spans and editor positions remain distinct; incremental results match fresh parsing |
| Built-in languages | Generated tables, Go scanners, language-specific formatting rules and any built-in queries | Registered at build time |
| Layout renderer | Render language-produced documents using resolved formatting options | Shared across languages and entry points |
| Formatting defaults and input policy | Share built-in formatting values and built-in exclusion checks across CLI/LSP | No initial config discovery, style overrides or custom glob engine; identical input uses identical defaults |
| CLI | File/stdin handling, check/write modes, inspection and diagnostics | Explicit exit semantics; safe writes |
| LSP server | Document synchronization, request lifecycle, diagnostics and text edits | Operates on versioned unsaved buffers; handles cancellation and position encoding |
| VS Code extension (deferred) | Server launch, editor settings, commands and user feedback | Calls the server; contains no formatter implementation |

## Documentation layout

```text
docs/
  overview.md
  structure.md
  roadmap.md
  open-questions.md
  milestones/
    00-contracts/
      README.md
      M00-T01-compatibility-contracts.md
      M00-T02-parser-design.md
    ... one folder per indexed milestone, one Markdown file per task
.agents/
  log.md
  handoff.md
```

The roadmap links to milestone READMEs; each README links to its tasks. Task filenames include stable IDs. Keep mutable task status and acceptance evidence in the task file. Agent records contain durable decisions/current handoff, not a parallel task tracker.
