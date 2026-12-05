# M03-T03: Format TypeScript through every entry point

- Status: partial native Go formatter candidate. The current implementation formats horizontal spacing in single-variable declarations with an optional type annotation and a scalar literal initializer. A manual stdio session confirmed CLI/LSP parity for a typed scalar declaration. Broader syntax printing, layout behavior, and user acceptance remain open.
- Priority: P1.
- Dependencies: M03-T02, M02-T01, M02-T03; also subject to the milestone gates.
- Implementation approval: user authorized unsupervised M03 work on 2026-11-17, bounded to 04:00 Brisbane.
- User acceptance: pending.
- Automated tests: the user authorized the scoped upstream comparison suite on 29 November 2026.

## Outcome

CLI and LSP over stdio format the declared TypeScript syntax scope consistently.

## Scope

Follow the [upstream-port implementation principles](../../../AGENTS.md#implementation-principles); record behavioral differences separately from Go representation changes.

Implement language layout rules, comment attachment, precedence-safe output, and our formatting options, starting from Prettier defaults under Q01 and incorporating separately accepted style changes. TSX is deferred to separate coverage and must be identified as unsupported initially. Embedded-language formatting is not implied by this task. Do not describe parser-only support as formatter support.

## User verification

User verifies representative TypeScript projects and damaged files through CLI and generic LSP-stdio entry points. Deferred VS Code integration is not required. Formatting follows Q01/Q03, preserves program structure, and is stable across repeated runs. Remaining syntax and output differences are listed.

## Evidence and completion

The formatter implementation is in `internal/format/typescript.go` and shares the strict parser wrapper in `internal/typescript`. It preserves input when the parser reports ERROR/MISSING nodes and emits a diagnostic at the first recovery node. Unsupported declaration shapes are left unchanged. `go build ./internal/format ./internal/typescript`, `go vet ./internal/format ./internal/typescript`, and `git diff --check` passed. No tests were added or run.

This is an initial behavior slice, not the task outcome. Record CLI and LSP integration, source comparison against the pinned Prettier formatter, representative manual checks, and remaining syntax coverage before requesting user verification. User acceptance and focused regression tests remain pending.

Before requesting acceptance, record exact manual commands/editor steps, expected results, the identifiable source snapshot, build/static-check evidence, and known limitations here. After explicit batch acceptance, add and run focused unit and functional tests for meaningful accepted behavior and failure cases; record results here.

[Milestone](README.md) · [Roadmap](../../roadmap.md)

Manual CLI and stdio LSP checks on 29 November 2026 both returned `const n: number = 1;` for `const n:number=1;`. Editor verification used an unsaved buffer. Broader TypeScript printing and acceptance remain open.

The 29 November upstream fixture suite also covers inferred scalar declarations and UTF-16 range edits after an astral character. The 539,588-byte TypeScript compiler parser source still produces a different result from Prettier.
