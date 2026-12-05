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

The design baseline dates to 16 November 2026. Delivery priorities were updated on 2 December 2026. M00, M01 and the scoped JSON LSP milestone M02 are complete. The JSON CLI has an accepted performance baseline. M02 and the delivered portions of M03, M04 and M06 have accepted regression coverage. M07 tracks language expansion, including the accepted Go formatting and tag alignment. The [current M06-T03 candidate](milestones/06-release/M06-T03-cli-contract.md) adds saved-project linting and capability discovery and awaits user verification.

All project planning and tracking are local Markdown. This file is the milestone index; each task file owns its detailed scope, dependencies, status, and acceptance evidence. No external tracker is used.

The [M03-T02 TypeScript inspection candidate](milestones/03-typescript/M03-T02-scanner-and-recovery.md)
was accepted for scoped inspection on 21 November 2026. Focused inspection tests
passed and the benchmark baseline is recorded.
The user approved the initial Terraform and plain YAML CLI batch on 21 November
2026, with implementation authorization through 13:00 Brisbane. The
[candidate](verification/terraform-yaml-2026-11-21.md) is ready for user verification.
See the [language slices](milestones/07-language-support/README.md) and
[large-file slices](milestones/06-release/M06-T04-large-input.md).

See [canonical decisions](decisions.md), [project overview](overview.md), [proposed module structure](structure.md), and [open questions](open-questions.md).

[Independent adversarial review, 2026-11-16](reviews/2026-11-16-roadmap-review.md) records findings, planning corrections, remaining scope decisions, and readiness limits.

Current state: [M00](milestones/00-contracts/README.md) and [M01](milestones/01-json-cli/README.md) are complete. [B01–B03](milestones/00-contracts/first-source-batches.md) are accepted/protected. The user authorized an unsupervised M02/M03/M04/M06 implementation run until04:00Brisbane on2026-11-17. Candidate progress and incomplete coverage live in the task files and [verification guide](verification/overnight-2026-11-17.md). Source authorization does not claim user acceptance or complete release coverage.

The 29 November comparison batch records [upstream formatter tests and timings](verification/upstream-benchmarks.md), [larger project comparisons and lint coverage](verification/upstream-project-comparison.md), and [Swift regressions](verification/swift-gap.md).

The [resource spikes](research/2026-11-29-resource-spikes.md) record the memory-first JSON candidate, runtime experiments and project-scale comparisons. The [expanded tuning study](research/2026-11-29-performance-tuning.md) covers worker and vector windows, binary attribution, and matched project lint measurements.

The [native tuning candidate](research/2026-11-29-native-tuning-integration.md) applies the Python formatter and editor findings and adds opt-in Go project checks. User verification is pending.

The local VS Code extension is functional and its parity work is active. The user reported Terraform member completion working in 0.0.19; 0.0.20 is a preview candidate for provider type-label completion, with editor verification pending. The user confirmed Terraform Outline and Go to Symbol in Editor in 0.0.22. CSS selection formatting is lower priority. The broader supported-language and workflow comparison remains open. See [extension candidate and verification steps](milestones/05-editor-parity/M05-T03-extension-workflows.md).

## Milestone index

Priority: **P0** establishes the first useful JSON product; **P1** completes the proposed broader CLI/LSP release; **P2** covers deferred editor/query work. Priority describes importance; dependencies determine executable order. IDs stay stable when names or ordering change.

| Order | Milestone | Description | Priority | Depends on |
| --- | --- | --- | --- | --- |
| 1 | [M00: Agree compatibility and architecture](milestones/00-contracts/README.md) | Completed: accepted contracts and architecture; first source batch prepared for separate approval. | P0 | None |
| 2 | [M01: Deliver the JSON CLI](milestones/01-json-cli/README.md) | Compile a built-in JSON grammar and format or inspect files through our Go engine. | P0 | M00 |
| 3 | [M02: Deliver JSON over LSP stdio](milestones/02-json-editor/README.md) | Expose the JSON engine to generic LSP clients over stdio, including unsaved documents. | P0 | M01 |
| 4 | [M03: Deliver TypeScript parsing and formatting](milestones/03-typescript/README.md) | Prove the engine beyond JSON using a pinned TypeScript syntax target. | P1 | M02 |
| 5 | [M04: Deliver incremental syntax functionality](milestones/04-incremental-syntax/README.md) | Establish cross-language incremental parsing and editor reuse, with fresh-parse equivalence; general query support is deferred. | P1 | M03 |
| 6 | [M06: Validate performance and package a CLI/LSP release](milestones/06-release/README.md) | Package and validate the standalone binary without requiring a VS Code extension. | P1 | M04 |
| Parallel after M02 | [M07: Expand built-in language support](milestones/07-language-support/README.md) | Go, Terraform, Markdown with fences, YAML, Swift, TOML, CSS, HTML with embedded CSS, and JSX. | P1 | M02 and per-language prerequisites |
| 7 (active) | [M05: Deliver VS Code integration and parity](milestones/05-editor-parity/README.md) | Continue the functional local extension and close gaps against the prettier-vscode baseline. | P2 | M06 |

The current order prioritizes cross-language M04 incremental syntax work before further language expansion and final comparative benchmarking, optimization and release. Python CLI, Terraform CLI, plain YAML and whole-file large JSON have candidates awaiting acceptance. Markdown host and fence formatting and the single-property Swift formatter also have scoped candidates awaiting acceptance. Markdown fence formatting starts with top-level fences and depends
on the host and each child formatter. [Templated YAML](milestones/07-language-support/M07-T13-yaml-templates.md)
has separate scope for Helmfile, general Go templates, and Ansible/Jinja.
[HTML](milestones/07-language-support/M07-T04-html.md) starts with host
formatting. Embedded CSS in style elements follows accepted standalone CSS and
HTML host slices.

The first [JSON LSP range slice](milestones/06-release/M06-T04-large-input.md#c--format-a-selected-range)
is accepted and protected. The user approved the large JSON object slice on
21 November 2026 through 16:30 Brisbane. It starts with npm lockfiles and
verifies the shared engine through the CLI and LSP. Plain YAML document
streaming depends on accepted multi-document YAML layout.
The [large JSON candidate](verification/json-stream-2026-11-21.md) is ready
for user verification.

## Ordering and gates

```text
M00 → M01 (CLI) → M02 (LSP stdio) → M03 → M04 → M06
Independent M05 editor work, including the already functional local extension, can proceed alongside remaining M06 work.
```

Delivery priority is CLI first, then LSP over stdio. The local VS Code extension is active but does not gate CLI/LSP delivery; broader prettier-vscode parity remains M05 work. Milestone and task IDs remain stable despite the reordered delivery. Normally dependent work waits for acceptance. The explicit overnight authorization permits source work across M02/M03/M04/M06 while acceptance is pending; it does not waive the automated-test gate or technical dependencies.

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

The first usable JSON product is the M01 CLI, after acceptance and focused tests. M02 adds LSP over stdio. The proposed broader CLI/LSP release additionally requires TypeScript, incremental functionality, performance evidence, and binary packaging. M05 tracks the functional VS Code extension and its remaining workflow parity independently of CLI/LSP release.

No date or speedup is promised before the compiler/recovery design and an accepted working slice establish a baseline. Fault-tolerant parsing, source retention, formatter correctness, and responsiveness are distinct acceptance dimensions.

## Current feature batch, 29 November 2026

The [feature verification record](verification/features-2026-11-29.md) lists working CLI and LSP candidates and outstanding coverage. M03, M04, M05 and M07 remain open for broader behavior and acceptance. M04's remaining priority is cross-language incremental syntax and editor reuse, with the accepted JSON path and the current [cross-language candidate](milestones/04-incremental-syntax/M04-T01-incremental-parsing.md) as its baseline. M05 is active: 0.0.19 member completion has user-reported confirmation, while 0.0.20 type-label completion remains a preview awaiting editor verification. Final M06 benchmark comparisons, targeted improvements and release follow the feature work.

## Python and release batch, 25 November 2026

The user prioritized [native Python CLI lint and formatting](milestones/07-language-support/M07-T14-python.md) and requested release automation for macOS ARM64, Linux AMD64 and Linux ARM64. This batch precedes further language expansion. The Python editor provider comparison remains research.

## Deferred candidates

- TSX: separate coverage after initial TypeScript support; excluded from M03.
- Configuration files, style overrides and custom exclusion patterns: deferred; initial CLI/LSP share built-in defaults and exclusions.
- Direct execution of Tree-sitter grammar.js, a Go grammar builder, and EBNF import: optional authoring frontends, not required for JSON grammar input.
- General query-language/public Go API compatibility: deferred under Q06; M04-T02 is outside M04 completion and the CLI/LSP packaging gate. Full Tree-sitter API/ABI compatibility is not promised.
- Partial formatting inside malformed documents: deferred; initial formatting preserves invalid input and reports diagnostics.
- Windows and Intel macOS release artifacts remain deferred.
- Browser-only VS Code integration: requires an explicit runtime/distribution decision.

These are explicit deferrals/candidates, not additional approved milestones. Add milestone folders and task files when their scope is agreed.

## Saved-project diagnostics

[M06-T03](milestones/06-release/M06-T03-cli-contract.md) tracks the report-only
`lint` and `capabilities` candidate, building on the
[provider investigation](research/2026-11-17-lint-typecheck-integration.md).
The CLI can check saved projects independently of formatting. The D19 exit
contract applies across providers. Source fixes and unsaved-buffer LSP
diagnostics require their own implementation and acceptance.

## Future editor improvements under investigation

| Improvement | First investigation |
|---|---|
| [Terraform Markdown comments](research/2026-11-24-terraform-markdown-comments.md) | Render a comment block with formatting and links in a native hover, using the current unsaved document. |
| [Python language intelligence](research/2026-11-24-python-language-intelligence.md) | [Provider comparison on HTTPX](research/2026-11-25-python-provider-comparison.md) for linting and type-aware editing. |
| [JSON Schema support](research/2026-11-24-json-schema-editor.md) | Recognize schema associations, validate JSON and offer schema-driven completion and documentation. |

These proposals have no assigned delivery milestone.

</details>
