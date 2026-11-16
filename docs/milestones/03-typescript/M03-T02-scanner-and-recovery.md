# M03-T02: Parse TypeScript with Go scanners and recovery

- Status: authorized, not implemented; blocked by full grammar compilation.
- Priority: P1.
- Dependencies: M03-T01, M01-T02; also subject to the milestone gates.
- Implementation approval: user authorized unsupervised M03 work on 2026-11-17, bounded to 04:00 Brisbane.
- User acceptance: pending.
- Automated test phase: pending user acceptance of the approved batch.

## Outcome

Valid and damaged TypeScript files produce useful trees using our Go runtime.

## Scope

Follow the [upstream-port implementation principles](../../../AGENTS.md#implementation-principles); record behavioral differences separately from Go representation changes.

Translate required external scanner behavior into Go; implement contextual tokenization and ambiguity handling identified by the audit. Preserve scanner state needed for future subtree reuse. Compare representative trees with the pinned upstream reference after the approved acceptance gate permits automated checks.

## User verification

User inspects representative declaration, expression and type trees, including type arguments, operators, template literals, comments and unfinished declarations. This task owns runtime tree verification after M03-T01's compiler acceptance. Local errors do not unnecessarily hide later declarations. Expected node/field differences are documented and reviewed.

## Evidence and completion

No implementation, build/static-check results, user acceptance, or automated test results exist yet.

Before requesting acceptance, record exact manual commands/editor steps, expected results, the identifiable source snapshot, build/static-check evidence, and known limitations here. After explicit batch acceptance, add and run focused unit and functional tests for meaningful accepted behavior and failure cases; record results here.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
