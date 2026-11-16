# M01-T01: Compile JSON grammar into Go

- Status: proposed.
- Priority: P0.
- Dependencies: M00-T02; also subject to the milestone gates.
- Implementation approval: pending.
- User acceptance: pending.
- Automated test phase: pending user acceptance of the approved batch.

## Outcome

The build converts a pinned Tree-sitter JSON grammar into deterministic Go lexer/parser tables and node metadata.

## Scope

Follow the [upstream-port implementation principles](../../../AGENTS.md#implementation-principles); record behavioral differences separately from Go representation changes.

Implement the grammar constructs required by the selected JSON grammar, generator diagnostics, a built-in language registry, and a source/tree inspection command. Reject unsupported constructs with locations or rule names. Build from local pinned inputs rather than network downloads.

## User verification

Rebuild twice and inspect a nested JSON file: generated artifacts agree and the tree exposes the expected names, fields, and source spans. An unsupported grammar feature produces an actionable build error.

## Evidence and completion

No implementation, build/static-check results, user acceptance, or automated test results exist yet.

Before requesting acceptance, record exact manual commands/editor steps, expected results, the identifiable source snapshot, build/static-check evidence, and known limitations here. After explicit batch acceptance, add and run focused unit and functional tests for meaningful accepted behavior and failure cases; record results here.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
