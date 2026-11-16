# M05-T01: Format selected syntax safely

- Status: deferred by user until VS Code delivery is prioritized.
- Priority: P2.
- Dependencies: M03-T03, M02-T02; also subject to the milestone gates.
- Implementation approval: pending.
- User acceptance: pending.
- Automated test phase: pending user acceptance of the approved batch.

## Outcome

Format Selection works for JSON and supported TypeScript syntax.

## Scope

Add LSP range formatting with syntax-aware expansion and documented edit scope. Work on the full document context rather than parsing an arbitrary substring as a standalone program. Formatting on save for modified ranges depends on client support.

## User verification

User selects partial expressions, object members, nested blocks, and comment-adjacent regions. Necessary expansion is predictable; surrounding content and cursor/selection behavior remain usable.

## Evidence and completion

No implementation, build/static-check results, user acceptance, or automated test results exist yet.

Before requesting acceptance, record exact manual commands/editor steps, expected results, the identifiable source snapshot, build/static-check evidence, and known limitations here. After explicit batch acceptance, add and run focused unit and functional tests for meaningful accepted behavior and failure cases; record results here.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
