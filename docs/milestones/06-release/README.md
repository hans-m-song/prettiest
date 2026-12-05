# M06: Validate performance and package a CLI/LSP release

Package and validate the standalone CLI/LSP binary. VS Code extension delivery is deferred and does not gate this release.

- Priority: P1.
- Proposed order: 6.
- Milestone dependencies: M04.
- Status: JSON candidate packaging, CLI/LSP measurements and profile-guided allocation tuning are implemented and source-reviewed. This is not a completed broader release while TypeScript and full M04 remain unfinished; acceptance/publishing are separate.
- Completion: all included tasks user accepted, focused protection tests completed, and any deferrals explicitly reconciled.

## Tasks

- [M06-T01: Measure and tune representative workloads](M06-T01-performance.md)
- [M06-T02: Package and review the release candidate](M06-T02-packaging-and-review.md)
- [M06-T03: Deliver the agreed CLI operation contract](M06-T03-cli-contract.md)
- [M06-T04 · Format large inputs and selected ranges](M06-T04-large-input.md) (range accepted, large JSON candidate ready)

The proposed large-input work has its own per-slice dependencies. Its
research and independent CLI slices can proceed before M04 is complete.

Apply the [batch gates](../../roadmap.md#ordering-and-gates). Task files own detailed status and evidence.

[Back to roadmap](../../roadmap.md)
