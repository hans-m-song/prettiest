# M05: Deliver VS Code integration and parity

**Reconciled status, 3 December 2026.** Closed for the verified Terraform editor baseline through 0.0.22, including current-file Outline. Later feature-specific SSH checks and the remaining Terraform and formatter workflows continue in M09. [Follow-up register](../09-follow-ups/README.md)

## Original scope and evidence

Deferred until after CLI/LSP delivery: add the VS Code extension and close gaps against a pinned prettier-vscode baseline for supported languages.

- Priority: P2.
- Proposed order: 7 (deferred).
- Milestone dependencies: M06.
- Plan status: deferred by user; resume only when VS Code delivery is prioritized.
- Completion: all included tasks user accepted, focused protection tests completed, and any deferrals explicitly reconciled.

## Tasks

- [M02-T02: Connect VS Code to the built-in formatter](M02-T02-vscode-extension.md) — moved here with its stable ID preserved.
- [M05-T01: Format selected syntax safely](M05-T01-selection-formatting.md)
- [M05-T02: Review deferred settings and exclusion workflows](M05-T02-configuration-and-ignore-parity.md)
- [M05-T03: Complete VS Code commands and parity review](M05-T03-extension-workflows.md)

Apply the [batch gates](../../roadmap.md#ordering-and-gates). Task files own detailed status and evidence.

[Back to roadmap](../../roadmap.md)
