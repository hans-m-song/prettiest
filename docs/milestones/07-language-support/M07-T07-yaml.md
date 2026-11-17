# M07-T07: Format YAML

- Status: proposed; no source approval or parser feasibility evidence.
- Outcome: format a declared YAML syntax scope through CLI and LSP.
- Dependencies: shared compiler/runtime preflight; pin YAML grammar and formatter references with notices before source approval.

## Scope

Compile the selected grammar into the binary and implement needed scanner/runtime behavior and a Go printer. Define supported YAML version/features and treatment of indentation, block scalars, tags, anchors, aliases, flow collections, and comments from pinned evidence. Preserve source structure where semantics could be changed by normalization; unsupported constructs fail explicitly. Do not advertise arbitrary YAML version or schema compatibility without evidence.

Keep fixed built-in policy, no plugins/config discovery, and whole-document preservation for malformed input.

## Manual verification and status

Verify representative block and flow forms, comments, block scalars, aliases, malformed input, stable output, and CLI/LSP parity. Record pins, exact cases, checks, and limits before acceptance. No implementation or acceptance evidence exists; tests follow only after acceptance.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
