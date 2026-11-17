# M07-T09: Format Swift

- Status: proposed; no source approval or parser feasibility evidence.
- Outcome: format a declared Swift syntax scope through CLI and LSP.
- Dependencies: shared compiler/runtime preflight; pin Swift grammar and formatter references with notices before source approval.

## Scope

Compile the selected grammar into the binary and implement needed scanner/runtime behavior and a Go printer. Define Swift language-version coverage and handling of whitespace-sensitive operators, multiline strings, generics, macros, and conditional compilation from pinned evidence. Do not claim compiler/type-checker equivalence. Where no accepted formatter reference covers a construct, establish an explicit style contract before implementation rather than inventing upstream behavior.

Keep fixed built-in policy, no plugins/config discovery, and whole-document preservation for malformed input.

## Manual verification and status

Verify representative declarations, expressions, operator spacing, multiline strings, malformed input, stable output, and CLI/LSP parity. Record pins, exact cases, checks, and limits before acceptance. No implementation or acceptance evidence exists; tests follow only after acceptance.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
