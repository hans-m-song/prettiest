# M02-T01: Serve JSON formatting and diagnostics over LSP

- Status: proposed.
- Priority: P0.
- Dependencies: M01-T03; also subject to the milestone gates.
- Implementation approval: pending.
- User acceptance: pending.
- Automated test phase: pending user acceptance of the approved batch.

## Outcome

The binary's LSP mode formats editor buffers and reports syntax errors.

## Scope

Implement lifecycle, stdio framing, open/change/close synchronization, versioned snapshots, cancellation, document formatting, diagnostics, shared built-in formatting defaults, and position conversion. Keep protocol output separate from logs. Incremental text synchronization may initially trigger full reparsing.

## User verification

Using a generic LSP client or a manually driven stdio session, the user opens and changes unsaved JSON, requests formatting, introduces and fixes syntax errors, and closes/reopens it. Provide reproducible connection instructions without requiring a custom VS Code extension. Unicode positions are correct; stale work is discarded; the LSP output matches CLI output for identical text under the same built-in policy.

## Evidence and completion

No implementation, build/static-check results, user acceptance, or automated test results exist yet.

Before requesting acceptance, record exact manual commands/editor steps, expected results, the identifiable source snapshot, build/static-check evidence, and known limitations here. After explicit batch acceptance, add and run focused unit and functional tests for meaningful accepted behavior and failure cases; record results here.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
