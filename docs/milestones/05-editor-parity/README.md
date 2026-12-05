# M05: Deliver VS Code integration and parity

**Reconciled status, 3 December 2026.** Closed for the verified Terraform editor baseline through 0.0.22, including current-file Outline. Later feature-specific SSH checks and the remaining Terraform and formatter workflows continue in M09. [Follow-up register](../09-follow-ups/README.md)

## Original scope and evidence

The local VS Code extension is functional; continue closing gaps against the pinned prettier-vscode baseline for supported languages.

- Priority: P2.
- Proposed order: 7 for the full parity review. Extension delivery is active.
- The final parity review follows M06. Local editor integration is already usable.
- Plan status: active. The user reported Terraform member completion working in 0.0.19. Version 0.0.20 is a preview candidate for provider type-label completion; editor verification is pending. Broader language and workflow parity remains open.
- Completion: all included tasks user accepted, focused protection tests completed, and any deferrals explicitly reconciled.

## Tasks

- [M02-T02: Connect VS Code to the built-in formatter](M02-T02-vscode-extension.md) — moved here with its stable ID preserved.
- [M05-T01: Format selected syntax safely](M05-T01-selection-formatting.md)
- [M05-T02: Review deferred settings and exclusion workflows](M05-T02-configuration-and-ignore-parity.md)
- [M05-T03: Complete VS Code commands and parity review](M05-T03-extension-workflows.md)

## Current focus

The user confirmed Terraform Outline and Go to Symbol in Editor working in 0.0.22. Remote SSH verification of this feature remains open. Provider type-label completion also awaits editor verification. CSS selection formatting is lower priority. See [M05-T03](M05-T03-extension-workflows.md) for acceptance steps.

Apply the [batch gates](../../roadmap.md#ordering-and-gates). Task files own detailed status and evidence.

[Back to roadmap](../../roadmap.md)
