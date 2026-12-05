# M07-T02: Format TOML

- Status: first assignment-spacing candidate implemented on 29 November 2026; awaiting acceptance.
- Outcome: format a declared TOML syntax scope through CLI and LSP with diagnostics and conservative malformed-input behavior.
- Dependencies: shared compiler/runtime preflight; pin a TOML grammar and formatter reference with notices before source approval.

## Scope

Compile the selected grammar into the binary and implement required scanner/runtime behavior and a Go printer. Preserve source distinctions and ordering required by TOML semantics; unsupported syntax must be explicit. Define how comments, multiline strings, tables, arrays of tables, and key ordering are represented before claiming support. Establish the style baseline from a pinned compatible formatter reference; do not assume Prettier provides one.

No plugin loading, runtime grammar evaluation, configuration discovery, type-aware behavior, or partial formatting of malformed input. Malformed documents preserve their full original content and produce no writes or LSP edits.

## Manual verification and status

Verify representative valid files, comments, multiline values, tables, and malformed inputs through CLI and LSP. Record exact cases, pinned references, build/static checks, and limitations before requesting acceptance. The first slice uses the native Go go-toml/v2 v2.4.3 decoder to reject malformed syntax and duplicate definitions, followed by the pinned expression parser to locate source key spans. The formatter normalizes whitespace around the assignment operator in document-level and table entries. It preserves quoted and dotted keys, comments, table order, literals and original line endings. Array and inline-table contents retain their original layout. This source-preserving policy is narrower than full TOML formatting. Manual CLI checks covered quoted dotted keys, a multiline string, CRLF and a duplicate-key diagnostic.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
