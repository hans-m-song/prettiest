# M03-T03: Format TypeScript through every entry point

- Status: authorized, not implemented; blocked by TypeScript compilation and runtime support.
- Priority: P1.
- Dependencies: M03-T02, M02-T01, M02-T03; also subject to the milestone gates.
- Implementation approval: user authorized unsupervised M03 work on 2026-11-17, bounded to 04:00 Brisbane.
- User acceptance: pending.
- Automated test phase: pending user acceptance of the approved batch.

## Outcome

CLI and LSP over stdio format the declared TypeScript syntax scope consistently.

## Scope

Follow the [upstream-port implementation principles](../../../AGENTS.md#implementation-principles); record behavioral differences separately from Go representation changes.

Implement language layout rules, comment attachment, precedence-safe output, and our formatting options, starting from Prettier defaults under Q01 and incorporating separately accepted style changes. TSX is deferred to separate coverage and must be identified as unsupported initially. Embedded-language formatting is not implied by this task. Do not describe parser-only support as formatter support.

## User verification

User verifies representative TypeScript projects and damaged files through CLI and generic LSP-stdio entry points. Deferred VS Code integration is not required. Formatting follows Q01/Q03, preserves program structure, and is stable across repeated runs. Remaining syntax and output differences are listed.

## Evidence and completion

No implementation, build/static-check results, user acceptance, or automated test results exist yet.

Before requesting acceptance, record exact manual commands/editor steps, expected results, the identifiable source snapshot, build/static-check evidence, and known limitations here. After explicit batch acceptance, add and run focused unit and functional tests for meaningful accepted behavior and failure cases; record results here.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
