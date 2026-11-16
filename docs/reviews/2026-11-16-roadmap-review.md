# Independent adversarial roadmap review

Date: 2026-11-16. Phase: planning, before source implementation.

Historical snapshot review: subsequent user delegation resolved Q03/Q09 and deferred Q06 query/API compatibility outside the CLI/LSP release gate. The original findings below are retained as an audit record; current policies and dependencies are in [canonical decisions](../decisions.md) and the [M00 packet](../milestones/00-contracts/README.md).

The later defaults-only instruction also supersedes native-config assumptions in this historical review. Current finalization and re-review are recorded in [final plan review](2026-11-16-final-plan-review.md).

## Scope and independence

The main agent canonicalized the user's decisions in [decisions.md](../decisions.md), then dispatched two separate read-only reviewer agents with independent assignments. R01 reviewed technical feasibility and verification; R02 reviewed delivery scope, dependencies and acceptance gates. They were not given each other's findings. The main agent reconciled their returns and owns the dispositions below.

R01 inspected the core plan, contracts, JSON, TypeScript, incremental and release tasks, and adjacent JSON LSP/configuration tasks. R02 inspected the core plan, all seven milestone READMEs and all 18 task files. Neither reviewer changed files, ran builds or ran automated tests. The workspace has no Git history or implementation.

Reviewed document snapshot: 30 files under docs/, SHA-256 `0d51e7faedd8eed3b22ebfd1d3b4abb891a3dbedb25bf92ff2f27f73d2ccdfb9`, calculated over sorted relative paths and contents before the review corrections. This identifies the reviewed contents; it is not a Git commit. Linked documents now contain the corrections; the original evidence wording is retained below.

## R01 — Technical review

| Finding | Severity | Evidence and consequence | Reviewer recommendation |
| --- | --- | --- | --- |
| R01-1: Grammar acceptance is not JSON validity | P1 | [M01-T01](../milestones/01-json-cli/M01-T01-grammar-compilation.md) selected Tree-sitter JSON; [M00-T01](../milestones/00-contracts/M00-T01-compatibility-contracts.md) and [M01-T03](../milestones/01-json-cli/M01-T03-formatting-cli.md) did not define a distinct dialect/validation contract. The upstream grammar accepts comments and zero/multiple root values; those need not create error nodes. | Define JSON validity, diagnostics and emission for accepted extensions in M00. Preserve tolerant parsing; infer neither whole-file rejection nor JSONC support. |
| R01-2: Incremental oracle omits source coordinates | P2 | [M04-T01](../milestones/04-incremental-syntax/M04-T01-incremental-parsing.md) originally required fresh/incremental parses to “agree structurally.” Identical shapes with stale spans could satisfy that wording while formatting, diagnostics and queries use the wrong text. | Compare node kinds, fields, named/anonymous status, byte/point spans, ERROR/MISSING metadata, source/diagnostics and formatting results. Include sequential edits, undo and old-snapshot preservation. |
| R01-3: Planning-only M00 requires behavioral tests | P2 | [M00 README](../milestones/00-contracts/README.md) required “focused protection tests completed”; both tasks used the source-build/unit/functional-test completion template despite M00 being a documentation/inspection batch. | Complete M00 through accepted contracts/design artifacts; source builds and behavioral tests are inapplicable. |

R01 verdict: suitable for M00 planning, not source implementation. The Go translation has no feasibility or performance evidence yet. M00 still needs pinned sources, a compiler/runtime/scanner translation map, staged grammar coverage, precise tree/resource-limit interfaces, and concrete formatter emission examples for recovered syntax. The reviewer found no additional substantiated performance-methodology defect beyond work already assigned to Q07.

Primary technical evidence:

- [Tree-sitter JSON grammar](https://raw.githubusercontent.com/tree-sitter/tree-sitter-json/master/grammar.js): comments are extras; document is a repetition of values. The main agent independently verified this during review.
- [RFC 8259 section 2](https://www.rfc-editor.org/rfc/rfc8259.html#section-2): the standards-validity reference for comparison, not a user-approved choice of rejection policy.
- [Tree-sitter editing contract](https://tree-sitter.github.io/tree-sitter/using-parsers/3-advanced-parsing.html): edits require coordinate/range adjustment.
- [ERROR and MISSING metadata](https://tree-sitter.github.io/tree-sitter/using-parsers/queries/1-syntax.html): recovery metadata does not define formatted source emission.

## R02 — Delivery review

| Finding | Severity | Evidence and consequence | Reviewer recommendation |
| --- | --- | --- | --- |
| R02-1: Planning-only M00 requires behavioral tests | P2 | Same independently identified defect as R01-3. Applying the original template would expand M00 into source work or prevent completion. | Mark source builds/tests inapplicable and complete through accepted planning artifacts. |
| R02-2: Early baseline has no eligible owner | P2 | Q07 and [M06-T01](../milestones/06-release/M06-T01-performance.md) called for capture after M01 acceptance, but M06 could not start before later TypeScript/incremental tasks. | Assign initial baseline capture to M01's post-acceptance phase; leave tuning/release comparison in M06. |

R02 additionally noted an unresolved scope gate: Q06's query task M04-T02 is a prerequisite of M06-T02 packaging. The plan permits explicit deferral, but the dependency must be reconciled before treating the broader release scope as settled. The reviewer did not substantiate dependency cycles, a CLI/LSP release dependency on VS Code, or premature implementation-acceptance claims.

R02 verdict: continue M00 planning after the two drafting corrections. Source work remains unapproved, and design contracts/user acceptance remain pending.

## Main-agent dispositions

| Finding | Disposition | Remaining evidence/decision |
| --- | --- | --- |
| R01-1 | Added Q09 and explicit JSON dialect/validation work to M00-T01 and M01-T03. | M00 must select and demonstrate the actual contract. Adding a task is not resolution of the dialect choice. |
| R01-2 | Strengthened M04-T01 acceptance criteria. | Implementation must later demonstrate coordinate, snapshot and output correctness; no such checks have run. |
| R01-3 / R02-1 | Corrected M00 completion and both task templates; clarified the roadmap's source-batch gates. | User acceptance of M00 artifacts and separate source-batch approval remain required. |
| R02-2 | Assigned the early baseline to M01-T03's post-acceptance phase and removed the scheduling contradiction from M06-T01. | Measurement protocol and actual results remain future work. |
| Query scope gate | Retained Q06 as an explicit scope decision; no query functionality or dependency was silently removed. | Agree a bounded query surface or explicitly defer it and update release dependencies. |

## Next actions

Both original reviewers subsequently performed read-only targeted verification of the main-agent corrections. R01 confirmed accurate findings/dispositions, Q09 coverage, strengthened incremental criteria and planning-only M00 gates. R02 confirmed corrected gates and baseline ownership, and that Q06 remains explicitly unresolved. Neither found a remaining defect in these corrections. This was targeted correction verification, not a new full-plan audit or acceptance of unresolved designs.

Final static documentation checks passed for 33 Markdown files and 18 task records: local links, task references/uniqueness, dependency cycles and absence of CLI/LSP dependencies on deferred VS Code work. These checks provide documentation evidence only.

1. Continue M00: pin sources and defaults, define the native config, JSON dialect/diagnostics, recovered-error emission examples, and the Go translation map.
2. Present the concrete contracts and bounded first source batch for approval.
3. Before M04/release scope is finalized, resolve or explicitly defer Q06. Set performance targets and release platforms at their recorded gates.

This review improves the planning documents. It does not prove the Go port feasible, establish performance, approve implementation, or substitute for user acceptance.
