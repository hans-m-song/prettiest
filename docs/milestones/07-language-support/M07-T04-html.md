# M07-T04: Format HTML

- Status: proposed; no source approval or parser feasibility evidence.
- Outcome: format a declared HTML syntax scope through CLI and LSP.
- Dependencies: shared compiler/runtime preflight; pin HTML grammar and formatter references with notices before source approval.

## Scope

Compile the selected grammar into the binary and implement required scanner/runtime behavior and a Go printer. Define handling for void elements, raw-text elements, entities, comments, optional tags, and embedded content from pinned references. HTML formatting does not imply JavaScript, JSX, or CSS formatting; delegation to embedded formatters is scoped separately. Unsupported syntax fails explicitly.

Keep fixed built-in policy, no plugins/config discovery, and whole-document preservation for malformed input. Do not claim browser parsing or rendering equivalence from formatter output.

## Manual verification and status

Verify representative document structure, comments, raw-text elements, malformed input, stable output, and CLI/LSP parity. Record exact cases, pins, checks, and limits before acceptance. No implementation or acceptance evidence exists; tests follow only after acceptance.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
