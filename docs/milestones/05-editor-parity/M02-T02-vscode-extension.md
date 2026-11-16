# M02-T02: Connect VS Code to the built-in formatter

- Status: deferred by user until VS Code delivery is prioritized.
- Priority: P2.
- Dependencies: M02-T01, M06-T02; also subject to the milestone gates.
- Implementation approval: pending.
- User acceptance: pending.
- Automated test phase: pending user acceptance of the approved batch.

Task ID M02-T02 is preserved from the original plan; delivery now belongs to deferred M05.

## Outcome

A thin local VS Code extension launches the server and participates in normal formatting workflows.

## Scope

Provide activation for supported languages, binary discovery/version reporting, formatter registration through the LSP client, settings, output logging, restart/error handling, and default-formatter setup instructions. The extension contains no independent formatting rules.

## User verification

User installs a local development package and verifies Format Document and format-on-save on disk-backed and untitled JSON documents. Server launch failures are understandable and recoverable.

## Evidence and completion

No implementation, build/static-check results, user acceptance, or automated test results exist yet.

Before requesting acceptance, record exact manual commands/editor steps, expected results, the identifiable source snapshot, build/static-check evidence, and known limitations here. After explicit batch acceptance, add and run focused unit and functional tests for meaningful accepted behavior and failure cases; record results here.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
