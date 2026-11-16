# M03-T01: Compile the TypeScript grammar

- Status: proposed.
- Priority: P1.
- Dependencies: M00-T02, M01-T01; also subject to the milestone gates.
- Implementation approval: pending.
- User acceptance: pending.
- Automated test phase: pending user acceptance of the approved batch.

## Outcome

The Go grammar compiler accepts the selected TypeScript definition with an explicit compatibility report.

## Scope

Follow the [upstream-port implementation principles](../../../AGENTS.md#implementation-principles); record behavioral differences separately from Go representation changes.

Implement required lexical and parse precedence, associativity, declared conflicts, dynamic precedence, fields, aliases, hidden/inline rules, extras, keyword handling, and grammar regex behavior. Resolve any additional constructs found during the pinned-grammar audit. Use the upstream Tree-sitter implementation as the starting point. TSX is deferred and excluded from this milestone's coverage.

## User verification

User runs the development compiler on the pinned grammar twice and compares generated-output digests. Inspect its feature report and generated symbol, field, alias, lexical-mode and external-symbol metadata. Every construct in the pinned input is either supported or explicitly blocks this task; no silent grammar rewriting is used to claim compatibility. This task verifies grammar compilation, not TypeScript runtime trees; representative tree inspection belongs to M03-T02 after scanner/runtime support exists.

## Evidence and completion

No implementation, build/static-check results, user acceptance, or automated test results exist yet.

Before requesting acceptance, record exact manual commands/editor steps, expected results, the identifiable source snapshot, build/static-check evidence, and known limitations here. After explicit batch acceptance, add and run focused unit and functional tests for meaningful accepted behavior and failure cases; record results here.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
