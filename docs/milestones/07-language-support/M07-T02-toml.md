# M07-T02: Format TOML

- Status: proposed; no source approval or parser feasibility evidence.
- Outcome: format a declared TOML syntax scope through CLI and LSP with diagnostics and conservative malformed-input behavior.
- Dependencies: shared compiler/runtime preflight; pin a TOML grammar and formatter reference with notices before source approval.

## Scope

Compile the selected grammar into the binary and implement required scanner/runtime behavior and a Go printer. Preserve source distinctions and ordering required by TOML semantics; unsupported syntax must be explicit. Define how comments, multiline strings, tables, arrays of tables, and key ordering are represented before claiming support. Establish the style baseline from a pinned compatible formatter reference; do not assume Prettier provides one.

No plugin loading, runtime grammar evaluation, configuration discovery, type-aware behavior, or partial formatting of malformed input. Malformed documents preserve their full original content and produce no writes or LSP edits.

## Manual verification and status

Verify representative valid files, comments, multiline values, tables, and malformed inputs through CLI and LSP. Record exact cases, pinned references, build/static checks, and limitations before requesting acceptance. No implementation or acceptance evidence exists; tests follow only after acceptance.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
