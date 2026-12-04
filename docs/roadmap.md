# Roadmap

**Current delivery order · 4 December 2026.** Complete Markdown → TOML → JSON → Python → TypeScript, one language at a time. [Protocol slices and language closeout criteria](milestones/08-language-intelligence/protocol-roadmap.md)

## Current milestone boundaries · 3 December 2026

| State | Milestones |
| --- | --- |
| Complete as originally scoped | M00 contracts, M01 JSON CLI, M02 JSON over stdio |
| Closed at verified slices | M03 TypeScript CLI inspection, M04 JSON syntax reuse, M05 scoped Terraform editor workflows through 0.0.22, M07 Go formatting and tag alignment |
| Active sprint | [M08 cross-language LSP coverage](milestones/08-language-intelligence/README.md), with per-language capability and upstream benchmark gates |
| Open | M06 performance and release qualification. Verify the advertised scope and target platforms for each release |
| Follow-up | [M09 outstanding formatter, incremental-syntax and editor work](milestones/09-follow-ups/README.md), mapped to original task IDs |

Closing a baseline recognizes delivered and verified behavior. Outstanding features, preview acceptance, and cross-platform checks retain their status in M08 or M09. The earlier plans and verification records below preserve the original milestones and dependencies.

## Prior roadmap and evidence

<details><summary>Original plans and dependencies, superseded by the current milestone boundaries above</summary>

Design baseline — 2026-11-16; delivery updated 2026-11-17. M00 and M01 are complete. The JSON CLI is accepted/protected with its initial performance baseline recorded. M02 is accepted/protected; implemented portions of M03, M04 and M06 are accepted/protected. M07 tracks requested language expansion; scoped Go formatting and tag alignment are accepted/protected. This roadmap documents the delivery sequence; it does not itself authorize source implementation or establish user acceptance.

All project planning and tracking are local Markdown. This file is the milestone index; each task file owns its detailed scope, dependencies, status, and acceptance evidence. No external tracker is used.

See [canonical decisions](decisions.md), [project overview](overview.md), [proposed module structure](structure.md), and [open questions](open-questions.md).

[Independent adversarial review, 2026-11-16](reviews/2026-11-16-roadmap-review.md) records findings, planning corrections, remaining scope decisions, and readiness limits.

Current state: [M00](milestones/00-contracts/README.md) and [M01](milestones/01-json-cli/README.md) are complete. [B01–B03](milestones/00-contracts/first-source-batches.md) are accepted/protected. The user authorized an unsupervised M02/M03/M04/M06 implementation run until04:00Brisbane on2026-11-17. Candidate progress and incomplete coverage live in the task files and [verification guide](verification/overnight-2026-11-17.md). Source authorization does not claim user acceptance or complete release coverage.

## Milestone index

Priority: **P0** establishes the first useful JSON product; **P1** completes the proposed broader CLI/LSP release; **P2** covers deferred editor/query work. Priority describes importance; dependencies determine executable order. IDs stay stable when names or ordering change.

| Order | Milestone | Description | Priority | Depends on |
| --- | --- | --- | --- | --- |
| 1 | [M00: Agree compatibility and architecture](milestones/00-contracts/README.md) | Completed: accepted contracts and architecture; first source batch prepared for separate approval. | P0 | None |
| 2 | [M01: Deliver the JSON CLI](milestones/01-json-cli/README.md) | Compile a built-in JSON grammar and format or inspect files through our Go engine. | P0 | M00 |
| 3 | [M02: Deliver JSON over LSP stdio](milestones/02-json-editor/README.md) | Expose the JSON engine to generic LSP clients over stdio, including unsaved documents. | P0 | M01 |
| 4 | [M03: Deliver TypeScript parsing and formatting](milestones/03-typescript/README.md) | Prove the engine beyond JSON using a pinned TypeScript syntax target. | P1 | M02 |
| 5 | [M04: Deliver incremental syntax functionality](milestones/04-incremental-syntax/README.md) | Reuse unaffected syntax after edits; general query support is deferred. | P1 | M03 |
| 6 | [M06: Validate performance and package a CLI/LSP release](milestones/06-release/README.md) | Package and validate the standalone binary without requiring a VS Code extension. | P1 | M04 |
| Parallel after M02 | [M07: Expand built-in language support](milestones/07-language-support/README.md) | Go, TOML, CSS, HTML, Markdown/code blocks, YAML, JSX and Swift; parser capabilities remain explicit. | P1 | M02 and per-language grammar prerequisites |
| 7 (deferred) | [M05: Deliver VS Code integration and parity](milestones/05-editor-parity/README.md) | Add the extension and close gaps against the prettier-vscode baseline after CLI/LSP delivery. | P2 | M06 |

The new [M07 language-expansion plan](milestones/07-language-support/README.md) starts with Go formatting after M02, alongside remaining shared-parser work. Its other requested languages are tracked individually; technical prerequisites govern their order.

## Ordering and gates

```text
M00 → M01 (CLI) → M02 (LSP stdio) → M03 → M04 → M06
M06 → M05 (deferred VS Code integration)
```

Delivery priority is CLI first, then LSP over stdio. VS Code integration is deferred until after the CLI/LSP release and does not gate it. Milestone and task IDs remain stable despite the reordered delivery. Normally dependent work waits for acceptance. The explicit overnight authorization permits source work across M02/M03/M04/M06 while acceptance is pending; it does not waive the automated-test gate or technical dependencies.

For each approved batch:

1. Agree its outcomes, scope, and manual verification steps.
2. Implement the entire batch; run builds and static checks only.
3. Present an identifiable working-copy snapshot and let the user verify every task.
4. After explicit batch acceptance, add and run focused unit and functional tests.
5. Record the accepted version, evidence, and remaining limits before advancing.

M00 is documentation/inspection only: its acceptance concerns contracts and design artifacts. Source builds and behavioral tests are not applicable there. The implementation/test gates above apply to source batches starting with M01.

Automated tests are not added, modified, or run during implementation. Build/static-check success is not user acceptance. Planning examples are acceptance scenarios, not tests already created or executed. Broader integration/fuzz coverage needs a scope decision after acceptance.

Task states: proposed → approved → implementing → awaiting acceptance → accepted → protecting → complete. A material behavior change reopens acceptance for the affected scope. Explicitly record deferrals and their impact on dependencies.

## Completion conditions

The first usable JSON product is the M01 CLI, after acceptance and focused tests. M02 adds LSP over stdio. The proposed broader CLI/LSP release additionally requires TypeScript, incremental functionality, performance evidence, and binary packaging. VS Code extension delivery and prettier-vscode workflow parity are deferred to M05 and are not release prerequisites.

No date or speedup is promised before the compiler/recovery design and an accepted working slice establish a baseline. Fault-tolerant parsing, source retention, formatter correctness, and responsiveness are distinct acceptance dimensions.

## Deferred candidates

- Python: next candidate for validating indentation-sensitive scanning and recovery.
- Swift: later candidate for whitespace-sensitive operators and broader grammar coverage.
- TSX: separate coverage after initial TypeScript support; excluded from M03.
- Configuration files, style overrides and custom exclusion patterns: deferred; initial CLI/LSP share built-in defaults and exclusions.
- Direct execution of Tree-sitter grammar.js, a Go grammar builder, and EBNF import: optional authoring frontends, not required for JSON grammar input.
- General query-language/public Go API compatibility: deferred under Q06; M04-T02 is outside M04 completion and the CLI/LSP packaging gate. Full Tree-sitter API/ABI compatibility is not promised.
- Partial formatting inside malformed documents: deferred; initial formatting preserves invalid input and reports diagnostics.
- Linux, Windows and Intel macOS release artifacts: deferred; the first release targets macOS arm64.
- Browser-only VS Code integration: requires an explicit runtime/distribution decision.

These are explicit deferrals/candidates, not additional approved milestones. Add milestone folders and task files when their scope is agreed.

## Product tooling investigation

The user requested an investigation into golangci-lint and native TypeScript
checks for users' projects. The [source-backed assessment](research/2026-11-17-lint-typecheck-integration.md)
proposes a shared diagnostics capability for saved projects before unsaved-buffer LSP work.
Companion tools, configuration policy and product implementation are not yet
approved; they are outside the current formatting milestones.

D18 requires capability-oriented CLI operations shared across languages. The
tooling proposal now exposes the diagnostics capability as one public `lint`
operation, with Go lint and native TypeScript type checking as providers. New flag/output contracts, implementation and LSP
pull diagnostics remain proposed; see the [CLI contract](milestones/00-contracts/contracts.md#capability-oriented-direction--d18-2026-11-17).

D19 is agreed: no source modifications without `format --write` or `lint --fix`;
report-only format returns 1 for would-change and lint returns 1 for findings.
The target has no separate check command or flag. The format-only candidate
implements that migration; retained older binaries use their earlier interface.
[M06-T03](milestones/06-release/M06-T03-cli-contract.md) owns its pending acceptance.
Lint/fix/provider and capability-discovery implementation remain separate work.

</details>
