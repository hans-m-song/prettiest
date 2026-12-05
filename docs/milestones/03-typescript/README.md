# M03: Deliver TypeScript parsing and formatting

**Reconciled status, 3 December 2026.** Closed for the accepted TypeScript CLI inspection baseline, including its focused tests. Broader printing and compiler work continues in M09. [Follow-up register](../09-follow-ups/README.md)

## Original scope and evidence

Prove the engine beyond JSON using a pinned TypeScript syntax target. TSX is deferred to separate coverage and is outside this milestone's acceptance scope.

- Priority: P1.
- Proposed order: 4.
- Milestone dependencies: M02.
- Status: GoTreeSitter supplies accepted TypeScript CLI inspection under [D21](../../decisions.md#agreed-direction). Focused inspection tests and a benchmark are in place. Typed-scalar declaration formatting is a CLI and stdio LSP candidate, including selection edits. Broader TypeScript printing remains open.
- Completion: all included tasks user accepted, focused protection tests completed, and any deferrals explicitly reconciled.

## Tasks

- [M03-T01: Historical compiler work](M03-T01-grammar-coverage.md)
- [M03-T02: Inspect TypeScript using GoTreeSitter](M03-T02-scanner-and-recovery.md)
- [M03-T03: Format TypeScript through every entry point](M03-T03-formatter.md)

Apply the [batch gates](../../roadmap.md#ordering-and-gates). Task files own detailed status and evidence.

[Back to roadmap](../../roadmap.md)
