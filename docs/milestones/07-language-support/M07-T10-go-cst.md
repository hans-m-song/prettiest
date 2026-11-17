# M07-T10: Add Go grammar/CST support

- Status: proposed; separate from Go formatting and not a dependency of M07-T01.
- Outcome: compile a pinned Go grammar and expose useful syntax trees through existing inspection/runtime facilities.
- Dependencies: M00 compiler/runtime; pin the grammar, scanner behavior, and notices before source approval.

## Scope

Translate the selected Tree-sitter Go grammar into the project's own Go parser/runtime. Retain M00's implementation direction: do not embed Tree-sitter's runtime or claim its ABI/API compatibility. Record grammar provenance, explicit unsupported constructs, recovery behavior, and Go-specific lexical/scanner requirements. A Go CST does not replace T01's use of the standard library formatter, and T01 does not establish this task's parser coverage.

No full formatter is included here. Preserve the established malformed-input formatting policy and fixed built-in language policy. Do not introduce dynamic grammar loading or a Go grammar authoring frontend.

## Manual verification and status

Verify representative declarations, expressions, comments, imports, malformed recovery, and tree inspection against the pinned grammar reference. Record exact cases, pins, build/static checks, and known differences before acceptance. No implementation or acceptance evidence exists; tests follow only after acceptance.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
