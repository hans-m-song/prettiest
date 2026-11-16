# M02-T03: Share built-in defaults consistently

- Status: proposed.
- Priority: P0.
- Dependencies: M02-T01; also subject to the milestone gates.
- Implementation approval: pending.
- User acceptance: pending.
- Automated test phase: pending user acceptance of the approved batch.

## Outcome

CLI and generic LSP clients produce the same output from the shared built-in formatting policy; VS Code can reuse it later.

## Scope

Reuse M01-T03's built-in defaults and exclusion checks. No project-config discovery, settings precedence, config watchers or custom ignore patterns. Accept the protocol-required FormattingOptions fields but use the documented fixed policy instead of client style overrides. Keep file/language/exclusion context per document across multiple workspace roots.

## User verification

User formats identical JSON through CLI and LSP from different workspace directories. Output agrees even when client tab/space preferences differ. Built-in exclusions remain effective, and nearby .prettiest.json/.prettierrc files have no effect as configuration. No custom VS Code extension is required.

## Evidence and completion

No implementation, build/static-check results, user acceptance, or automated test results exist yet.

Before requesting acceptance, record exact manual commands/editor steps, expected results, the identifiable source snapshot, build/static-check evidence, and known limitations here. After explicit batch acceptance, add and run focused unit and functional tests for meaningful accepted behavior and failure cases; record results here.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
