# M00 artifact review

Date: 2026-11-16. Phase: authorized design/inspection; no source implementation.

The original review below concerns snapshot M00-2026-11-16-56a075dd. Subsequent user delegation resolved the policy choices and simplified malformed formatting; the revision note below distinguishes that update from the original findings.

Later defaults-only direction supersedes this record's native-configuration proposals and reviews. The current contract and task files defer configuration files/style overrides. The final re-review is recorded separately in [final plan review](../../reviews/2026-11-16-final-plan-review.md).

## Inputs and method

The main agent integrated independent read-only compiler and runtime investigations into [source pins](upstream-sources.md) and [parser design](parser-design.md). A separate delivery reviewer checked [product contracts](contracts.md); a separate technical reviewer checked the completed design against canonical decisions and pinned primary sources. The technical reviewer also performed a targeted review of [source-batch sequencing](first-source-batches.md).

All agents were read-only. None edited project files or ran builds/product tests. Main-agent document integration and static documentation checks are distinct from implementation evidence or user acceptance.

## Findings and dispositions

| Review | Finding | Disposition |
| --- | --- | --- |
| Product contract, P2 | A partial native config could either select built-in defaults or allow editor defaults for missing properties. | Resolved: finding a native config suppresses editor formatting defaults entirely; added a concrete partial-config example. Reviewer confirmed correction. |
| Product contract, P2 | Excluded explicit-file/stdin requests had undefined stdout behavior, risking an empty replacement. | Resolved: unchanged bytes/status 0 for excluded stdout input; check/write skip; LSP returns no edits and clears formatter-owned diagnostics. Invalid config remains an error. Reviewer confirmed correction. |
| Technical review, minor | Wording combined the TypeScript grammar's external and inline lists. | Corrected: jsx_text is external; JSX names are in the separate inline list. Symbol IDs and necessary shared scanner paths remain part of compilation without advertising TSX formatting. |

The technical reviewer reported no substantiated P1/P2 defect in the compiler/runtime map, staged coverage, recovered-region contract, snapshots/cancellation or proposed limits. Source checks confirmed the JSON exponent-plus omission, textual number normalization, raw double-quoted string behavior, repetition-shift handling and runtime constants. The targeted B01–B03 review reported no P1/P2 findings and confirmed separate M00 acceptance, source approval and per-batch acceptance/protection gates.

## What remains unproven

- The Go translation has not been implemented; compiler/runtime equivalence and performance are unknown.
- Example recovered trees and formatter outputs were specified outcomes, not executed observations. The original protected-region ownership/stability proposal has since been deferred; B02/B03 now demonstrate recovery plus unchanged invalid-input formatting.
- Unicode pattern/class/width translation and runtime budgets still require implementation evidence.
- JSON validity/native config/error policies have since been selected under user delegation; implementation behavior and complete M00 artifact acceptance remain pending.
- Query/API compatibility is now deferred; measurement-first performance policy and initial macOS arm64 delivery are selected. Measured performance remains unknown.

Review conclusion: ready to present both M00 tasks and the bounded first-source-batch proposal to the user. No reviewer established user acceptance or authorized source implementation.

Final static documentation checks passed for 38 Markdown files and 18 task records: local paths/headings, task references/uniqueness, dependency cycles, isolation from deferred VS Code work, and the four-artifact snapshot digest recorded in the milestone README. These checks are documentation evidence only.

## Subsequent policy resolution — 2026-11-16

The user directed open questions to follow recommendations or Tree-sitter/Prettier behavior. The main agent selected the simpler malformed-formatting path: Tree-sitter recovery remains available for trees/diagnostics, while invalid source is returned unchanged and receives no writes/LSP edits. Partial formatting is deferred. Native configuration and RFC 8259 diagnostics are selected. General queries/public API guarantees are deferred, and the M04-T02 dependency was removed from packaging. Initial release scope is macOS arm64 (local uname confirmed Darwin/arm64); other platforms and editor distribution are deferred. Performance remains measurement-first with no invented speed target.

This is user-authorized policy resolution, not full M00 acceptance, source approval, implementation correctness or measured performance. The milestone README identifies the revised artifact snapshot.

A targeted independent consistency review of the revised contracts, decisions, implementation principles and M04/M06 dependencies found no actionable contradictions. It confirmed that upstream behavior is distinguished from our identity-output wrapper, partial formatting/queries are deferred, and source approval/acceptance remain separate. No edits, builds or product tests were performed by the reviewer.

Revised-snapshot static checks passed for 39 Markdown files and 18 task records, including local links/headings, task references/uniqueness, cycles, absence of active dependencies on deferred tasks, and snapshot f7e93d44. No source implementation or product tests were run.

## Final defaults-only plan re-review

The user subsequently deferred configuration files and requested documentation finalization plus a fresh independent adversarial review. The current [final review record](../../reviews/2026-11-16-final-plan-review.md) supersedes native-config assumptions above. One P2 TypeScript acceptance-boundary issue was corrected and independently verified: compiler metadata/generation in T01, runtime tree inspection in T02. No other substantive defect was substantiated. Current M00 snapshot is 20d178c3; full current-plan snapshot is f3e06ac9. Documentation is finalized for user review; artifact acceptance and source approval remain pending.

Subsequently, the user accepted the M00 documentation baseline on 2026-11-16 and requested README preparation/check-in. M00-T01 and M00-T02 are complete. The snapshot references above identify reviewed design content before administrative acceptance updates. Source implementation remains unapproved.
