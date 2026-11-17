# M07-T03: Format CSS

- Status: proposed; no source approval or parser feasibility evidence.
- Outcome: format a declared CSS syntax scope through CLI and LSP.
- Dependencies: shared compiler/runtime preflight; pin CSS grammar and formatter references with notices before source approval.

## Scope

Compile the selected grammar into the binary and implement required scanner/runtime behavior and a Go printer. Define support for modern syntax, at-rules, selectors, custom properties, comments, and source-preserving values from pinned evidence. Use a pinned formatter as the initial style reference where its CSS behavior applies; record deliberate differences. Do not claim browser validation or semantic CSS equivalence from formatting alone.

Keep fixed built-in policy, no plugins/config discovery, and whole-document preservation for malformed input. Unsupported grammar constructs fail explicitly.

## Manual verification and status

Verify representative stylesheet constructs, comments, malformed input, stable repeated output, and CLI/LSP parity. Record exact commands, pins, checks, and known limits before acceptance. No implementation or acceptance evidence exists; tests follow only after acceptance.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
