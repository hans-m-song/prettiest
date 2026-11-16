# Final plan re-review — 2026-11-16

Status: **documentation finalized; fresh independent adversarial review complete; correction independently verified**.

This finalization covers documentation. M00 artifact acceptance, source approval, implemented behavior and measured performance remain separate.

## Final scope

- Preserve Tree-sitter/Prettier algorithms and scoped behavior in idiomatic Go.
- Build languages into the binary; JSON first, TypeScript next, TSX deferred.
- CLI first, then LSP over stdio; VS Code later.
- Share built-in formatting defaults and adjust them in source. Configuration files, discovery/merging, style overrides and custom ignore patterns are deferred.
- Preserve language/input selection, built-in exclusions, safe writes and malformed-input diagnostics.
- Recover malformed trees; formatting returns original stdout bytes/status 2 and makes no writes/LSP edits. Partial formatting is deferred.
- General queries/public API guarantees do not gate the release. Initial platform is macOS arm64; performance goals follow measured baselines.

## Independent review method and snapshots

A fresh reviewer agent received no inherited conversation and read all 35 current plan files, including root AGENTS.md, canonical decisions, overview/structure/roadmap, the decision register, M00 artifacts, milestone READMEs and all 18 task files. Historical reviews/logs were explicitly excluded as current requirements. The reviewer used read-only inspection and pinned-primary-source spot checks.

The current-plan digest covers AGENTS.md and all Markdown under docs/ except docs/reviews/ and docs/milestones/00-contracts/review.md. Sort relative paths; hash each path + NUL + contents + NUL.

| Snapshot | SHA-256 |
| --- | --- |
| Reviewed initial defaults-only plan, 35 files | `ea02ed3aa15874732813d4fdf75c79c2a0e3bef8304e137fa4b91f283275d838` |
| Corrected final plan, 35 files | `f3e06ac94a4c3be1a161dd8c683e9a6b4222f41b7c32395837a3754fcf4af728` |
| Four-artifact M00 packet | `20d178c30f316fc0e00376e73c7325385830cd1e6e3fb2229a852bf3bf316202` |

The M00 digest uses the four filenames and hashing method in its [README](../milestones/00-contracts/README.md). The workspace is not a Git repository; these are document snapshots, not commits.

## Finding and disposition

**P2 — TypeScript compiler acceptance crossed its compile-only boundary.**

Original [M03-T01 verification](../milestones/03-typescript/M03-T01-grammar-coverage.md#user-verification) required declaration/expression/type tree inspection, while scanner, contextual lexing and ambiguity handling belonged to dependent [M03-T02](../milestones/03-typescript/M03-T02-scanner-and-recovery.md). That could require runtime work outside T01 or rely on an unspecified restricted subset before accepting the compiler task. The finding did not establish that every possible T01 example was impossible.

Correction:

- T01 verifies repeatable generation, feature coverage and symbol/field/alias/lexical-mode/external-symbol metadata.
- T02 owns representative declaration/expression/type tree inspection after compiler acceptance.
- Task IDs, outcomes and source/test gates are preserved.

The same reviewer performed targeted verification of the correction, matched the final plan and M00 hashes, and confirmed the P2 finding resolved.

## Review conclusion

No other substantive defect was substantiated. Defaults-only scope, invalid-input preservation, deferred release capabilities, Unicode coordinates, logical limits and source-approval boundaries were consistent.

Primary spot checks confirmed the pinned [JSON grammar's permissiveness and exponent-sign omission](https://github.com/tree-sitter/tree-sitter-json/blob/ee35a6ebefcef0c5c416c0d1ccec7370cfca5a24/grammar.js), [TypeScript scanner lookahead](https://github.com/tree-sitter/tree-sitter-typescript/blob/f975a621f4e7f532fe322e13c4f79495e0a7b2e7/common/scanner.h), and [Prettier textual number normalization](https://github.com/prettier/prettier/blob/deda65fd47c285b974e2a4397f26a33cfc1746b8/src/utilities/print-number.js).

No source edits, builds or product tests were performed by the reviewer. The main agent changed documentation only.

## Validation and remaining evidence

Final static documentation checks passed: 40 Markdown files, 18 task records and 35 reviewed plan files; zero errors in local paths/headings, task IDs/references/uniqueness, cycles, deferred-dependency isolation and both snapshot digests. This provides document consistency evidence, not parser/formatter correctness.

The finalized packet is ready for user artifact review. Remaining technical evidence belongs to implementation: grammar-table correctness, recovery quality, Unicode/scanner behavior, incremental equivalence, resource-limit effectiveness and actual performance. B01 source work still requires approval; each source batch is implemented and manually accepted before focused automated protection.

## Subsequent user acceptance and documentation check-in

On 2026-11-16, after the M00 walkthrough and open-question resolution, the user accepted the documentation baseline ("Okay, sounds good") and requested a short README and check-in. M00 and both documentation tasks are now complete. The reviewed design snapshot remains 20d178c3; administrative acceptance-status updates have a separate current digest recorded in the M00 README. The root README describes planned versus implemented features and does not claim an available build. B01 source approval and implementation evidence remain pending.
