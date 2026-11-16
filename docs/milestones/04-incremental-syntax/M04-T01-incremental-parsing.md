# M04-T01: Reuse trees after document edits

- Status: proposed.
- Priority: P1.
- Dependencies: M03-T02, M02-T01; also subject to the milestone gates.
- Implementation approval: pending.
- User acceptance: pending.
- Automated test phase: pending user acceptance of the approved batch.

## Outcome

The long-running server reparses edits using reusable syntax and scanner context.

## Scope

Follow the [upstream-port implementation principles](../../../AGENTS.md#implementation-principles); record behavioral differences separately from Go representation changes.

Implement edit mapping, immutable/versioned tree snapshots, reuse eligibility, scanner-context restoration, and invalidation. Full reparsing remains a correctness fallback. Do not promise bounded local work for every edit.

## User verification

User exercises sequential edits and undo before, inside, and after nested constructs, including comment/string boundaries and Unicode. Incremental and fresh parses agree on node kinds, fields, named/anonymous status, byte and point spans, ERROR/MISSING metadata, source slices, relevant diagnostics, and formatting results. Older snapshots remain unchanged. Measurements show actual reuse for suitable edits. Show representative manual evidence before acceptance; focused automated equivalence checks follow batch acceptance.

## Evidence and completion

No implementation, build/static-check results, user acceptance, or automated test results exist yet.

Before requesting acceptance, record exact manual commands/editor steps, expected results, the identifiable source snapshot, build/static-check evidence, and known limitations here. After explicit batch acceptance, add and run focused unit and functional tests for meaningful accepted behavior and failure cases; record results here.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
