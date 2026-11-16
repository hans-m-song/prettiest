# Decisions and lessons

## 2026-11-16 — Initial planning

- User prefers Go and an implementation of Tree-sitter-style functionality in this project, rather than embedding Tree-sitter.
- Tree-sitter JSON grammar definitions or function-based authoring are acceptable; grammar.json first is a proposal.
- Grammars, scanners and formatting rules are built into the binary. No plugin system or dynamic grammar support.
- CLI and LSP entry points are required. The editor reference is prettier/prettier-vscode, not general language intelligence.
- User requested local Markdown planning: milestone index with descriptions, priorities, ordering and dependencies; a folder per milestone and a Markdown file per task.
- JSON first; TypeScript is the proposed second language. Python/Swift remain candidates.
- Source implementation and user acceptance have not occurred. Recommendations and unresolved contracts are in docs/open-questions.md.
- Local planning source of truth: docs/roadmap.md and the linked task files. Keep mutable task evidence there.

## 2026-11-16 — Delivery priorities revised

- User set delivery order: CLI first, then stdio (the previously discussed LSP over stdio); VS Code can be deferred.
- M01 is independently usable. M02 has no custom VS Code extension prerequisite. M02-T02 moved into deferred M05 with its ID preserved.
- M05 is P2 after M06. The CLI/LSP release no longer depends on VS Code parity or packaging. TypeScript formatting depends on CLI/LSP, not the extension.
- Initial project configuration and ignores belong to CLI delivery; M02 reuses them for LSP.

## 2026-11-16 — Formatting, grammar and configuration decisions

- User selected Prettier defaults as the starting formatting style, with adjustments as the project evolves. Exact ongoing output compatibility is not required.
- Start from Tree-sitter's existing grammars and implementation for the Go translation. Necessary changes are allowed; broad divergence is not expected.
- Start fresh with native configuration. Prettier configuration compatibility is not required.
- TSX is deferred to separate coverage, outside initial TypeScript support.
- Q01, Q02, Q04 and Q05 are resolved in docs/open-questions.md. Q03 (formatting malformed input) remains the immediate product-policy question; native config details and upstream revision selection belong to M00.

## 2026-11-16 — Canonical decisions and independent adversarial review

- User directed malformed-input handling to follow Tree-sitter. D08 records that recovery reference while distinguishing the formatter emission contract: Tree-sitter itself does not format. Whole-file rejection is not an agreed default.
- docs/decisions.md is the authoritative decision record; docs/open-questions.md retains unresolved design contracts and stable Q-ID cross-references.
- At the user's request, two independent read-only reviewer agents audited technical feasibility and delivery consistency. Results and dispositions are in docs/reviews/2026-11-16-roadmap-review.md.
- Review corrections: M00 is docs-only with no source-build/behavioral-test requirement; initial JSON performance baseline belongs to M01's post-acceptance phase; incremental acceptance covers ranges/flags/diagnostics/output and snapshot preservation.
- New Q09 records that Tree-sitter JSON grammar acceptance does not establish a JSON standards-validity contract. M00 must define dialect diagnostics/emission separately from recovery.
- Q06 query scope remains unresolved and currently affects the broader release dependency graph. No functionality or dependency was silently deferred.
- Review verdict: ready to continue M00 planning; not yet ready or approved for source implementation. No builds, product tests or implementation acceptance occurred.
- Both original reviewers verified the targeted corrections and found no remaining correction defects. Final static documentation checks passed for 33 Markdown files and 18 task records. This does not establish full design completion or implementation acceptance.

## 2026-11-16 — M00 authorized and underway

- User authorized continuing M00. This permits the design/inspection batch, not source implementation or acceptance of its artifacts.
- Pinned reference proposals: Tree-sitter v0.27.2, JSON v0.24.8, TypeScript v0.23.2, Prettier 3.10.1, and a deferred prettier-vscode commit; immutable SHAs are recorded in the M00 source artifact.
- Separate read-only compiler and runtime investigations support M00-T02; main agent owns document integration. A targeted read-only reviewer checks the product contract.
- contracts.md proposes native configuration, JSON validity diagnostics, recovered-region formatting and CLI/LSP behavior. These proposals await user acceptance.

## 2026-11-16 — M00 ready for acceptance

- Both M00 task files are awaiting user acceptance. The complete review packet is in docs/milestones/00-contracts/README.md; artifact snapshot M00-2026-11-16-56a075dd identifies four design/source-batch artifacts.
- Read-only investigations supplied pinned compiler/runtime maps, JSON/TypeScript feature counts, scanner state/reuse findings and notice provenance. Existing JSON v0.24.8 needs a documented positive-exponent-sign correction; strict validity diagnostics remain separate from tolerant recovery.
- Product proposal: native .prettiest.json; RFC8259 JSON validity diagnostics; source-preserving recovered-region whitespace formatting without synthetic repairs; explicit CLI/LSP/config/exclusion behavior. These concrete design choices are proposed, not user-accepted decisions.
- Independent product review found config precedence and excluded stdout ambiguities; both were corrected and reverified. Independent technical review and source-batch gate review found no remaining P1/P2 defect; a minor external/inline-list wording issue was corrected.
- Proposed M01 source batches: B01 grammar-to-valid-tree inspection; B02 tolerant recovery; B03 formatting/config/file workflows. Each requires its own approval/acceptance/protection gate; none is approved by M00 design execution.
- Static documentation checks passed for 38 Markdown files and 18 task records, including local headings/links, references, dependency graph, deferred VS Code isolation and artifact digest. No source, builds, product tests, upstream binary execution or parser performance evidence were produced.

## 2026-11-16 — Implementation principles preserved

- User requested durable instructions for following Prettier and Tree-sitter behavior in idiomatic Go. Created root AGENTS.md using the writing-for-agents skill; no existing root instruction file was overwritten.
- Root instructions own the implementation principles; nine core design/compiler/parser/formatter/performance tasks link to them. D13 records that source of truth.
- Preserve scoped upstream algorithms while adapting representations/lifecycles to Go; record provenance and behavioral deltas, establish correctness before optimization, and measure performance rather than assume a Go speedup.
- Partial malformed-document formatting is explicitly a project extension requiring separate scope/approval. The existing M00 protected-region proposal was neither accepted nor removed; Q03 records that distinction.
- Source approval and M00 acceptance remain pending. This change adds guidance and links only.

## 2026-11-16 — Open choices resolved by delegation

- User directed remaining questions to follow recommendations or Tree-sitter/Prettier behavior. Q01–Q09 are recorded as selected policies in docs/open-questions.md; D14 records delegation without granting source approval or artifact acceptance.
- Adopted simpler malformed-formatting policy: retain tolerant parsing/diagnostics, return original bytes on stdout with status 2, perform no writes/LSP edits. Partial formatting is explicitly deferred; protected-region ownership/stability machinery was removed from the initial contract.
- Native .prettiest.json and RFC8259 diagnostics are selected. General queries/public API guarantees are deferred: M04-T02 is P2, excluded from M04 completion, and removed from M06-T02 dependencies.
- Initial release target is macOS arm64, confirmed by local uname returning Darwin/arm64. Other platforms/editor distribution are deferred. Performance policy is measurement-first; numerical speed goals remain evidence-derived rather than an invented promise.
- Independent targeted review found no actionable contradictions in the revised policies/dependencies. Current M00 artifact snapshot is M00-2026-11-16-f7e93d44; historical review snapshots remain recorded as history.
- No source implementation, builds or product tests occurred. M00 artifact acceptance and separate B01 source approval remain pending.

## 2026-11-16 — Defaults-only simplification and final re-review

- User removed the need for an initial .prettiest.json and requested documentation finalization plus a fresh independent adversarial subagent review.
- Reconciled D07/Q04, product contract, architecture, B03 and core tasks: shared built-in defaults adjusted in source; no initial config file/discovery/merging, style override flags/client settings, config watchers or custom ignore globs. Input selection, built-in exclusions and safe writes remain in scope.
- M02-T03 retains its task ID but now lives at M02-T03-shared-defaults.md; local references were updated. Deferred editor tasks no longer assume a config schema/create-config command exists.
- Snapshot M00-2026-11-16-20d178c3 identifies the revised four artifacts. A fresh reviewer has no inherited conversation and is auditing 35 current plan files against explicit latest requirements. Full-plan baseline digest is recorded in the pending review artifact when results are integrated.
- Documentation only; no source, builds or product tests. Historical reviews/logs retain superseded native-config proposals as history.

## 2026-11-16 — Final documentation and adversarial re-review complete

- Fresh reviewer inspected all 35 current plan files/18 tasks without inherited conversation and matched supplied snapshot hashes. No source edits/builds/product tests.
- One P2 finding: M03-T01 verification relied on runtime trees before M03-T02 scanner/runtime support. Corrected T01 to verify generation/feature reports/metadata and assigned tree inspection to T02. Reviewer independently verified the correction and final hashes; no other substantive defect was substantiated.
- Final record: docs/reviews/2026-11-16-final-plan-review.md. Current-plan SHA256 f3e06ac94a4c3be1a161dd8c683e9a6b4222f41b7c32395837a3754fcf4af728; M00 four-artifact snapshot 20d178c30f316fc0e00376e73c7325385830cd1e6e3fb2229a852bf3bf316202.
- Documentation finalized for user review. Full M00 artifact acceptance and separate B01 source approval remain pending; review consistency is not implementation or performance evidence.

## 2026-11-16 — M00 accepted; README and documentation check-in

- User accepted M00 after the walkthrough/open-question resolution and requested README preparation and check-in. Latest steering: keep README to a short description, basic implemented/planned features and quickstart.
- M00-T01/M00-T02 and milestone M00 are complete; documentation-only tests/builds are inapplicable. Reviewed design snapshot 20d178c3 remains the acceptance reference; acceptance-status updates have a separate digest in the M00 README.
- Added concise root README with honest pre-implementation status and links instead of fictitious build/install instructions.
- A Git repository now exists with initial commit 57a6055; its tracked LICENSE is preserved. Use /Library/Developer/CommandLineTools/usr/bin/git directly because /usr/bin/git's xcrun wrapper cannot create its default temporary cache in this sandbox.
- Check-in scope is README.md, AGENTS.md, docs/ and .agents/ only. No source work, tests or remote publishing authorized by this documentation commit.
- Documentation checks passed for 41 Markdown files and 18 task records; current accepted-record digest is e8826af09b13e16d6c1a9faa50c3c33082c87c00c9dd21563f5e5bf456c31fb0. Git staging requires sandbox escalation for .git/index.lock; no automatic-review rejection has occurred.
- Normalized trailing blank lines for the documentation commit. Current accepted-record digest after acceptance-status/EOF updates is df468974f1127f4e1f721d749f0c3921c516f5bfc34413caf0c6eb9164baa180; the accepted design/behavior scope is unchanged. Git HEAD supplies this checkpoint's local commit identity.

## 2026-11-16 — B01 implementation authorized

- User requested beginning the first milestone. Main agent stated execution starts with M01-T01/B01: build-time JSON grammar compilation and valid-input CLI tree inspection. B02 recovery and B03 formatting remain gated follow-ups.
- Clean baseline was f18df11. Installed toolchain is Go 1.27.1 on darwin/arm64; module is local/internal `prettiest` with no external Go dependencies. Source builds use explicit writable cache/temp directories and CGO_ENABLED=0.
- Added frozen internal table interface, pinned JSON grammar with positive-exponent-sign delta, source provenance and upstream MIT notices. The pre-existing project LICENSE is preserved.
- Compiler worker owns internal/grammar and internal/generate; runtime worker owns internal/parse and internal/syntax. Main owns table seam, CLI/generator commands, language registry, provenance/docs and integration. Workers must preserve shared work and add/run no automated tests before user acceptance.
- No claims of recovery, formatting, incremental support, exact Tree-sitter state layout or performance follow from this B01 implementation.

## 2026-11-16 — B01 candidate ready for user verification

- Implemented the compiler-to-tree CLI path with pinned grammar input, local artifact manifest, MIT/Apache notices, generated Go tables, contextual lexer, deterministic valid-input parser and protected source/tree snapshot accessors. Root README now has honest candidate features and working quickstart.
- Source identity B01-0ef91f70: SHA256 0ef91f704c0da941515c3c4233691490c833d9c939c56609f8b124e06252ef75 over 26 source/provenance files using the task-record method. Baseline f18df11, changes uncommitted. Task M01-T01 owns exact commands, evidence and limitations.
- Generator output is deterministic across two fresh outputs and the checked-in artifact: e5122af7bf34cd51f885c9fc042d82987f733842d9ea55c68507132e86a37d2c. Dimensions: 26 symbols, 27 productions, 90 parser states, 51 lexer states. No state-count/ABI parity is claimed.
- Whole-module Go build/vet, gofmt and tracked diff whitespace check passed with explicit writable caches and CGO_ENABLED=0. Static Markdown path/whitespace check passed across 42 files. No automated tests added/modified/run.
- Manual CLI demonstrations retained duplicate keys, key/value fields, nested punctuation and 1e+2; Unicode spans use byte columns; scalar/comment trees and execution away from grammar inputs worked. Malformed and unsupported-feature errors were explicit; Ctrl-C while waiting for stdin exited. These observations are narrower than automated conformance or performance evidence.
- Independent read-only review found and verified corrections for snapshot mutation, provenance completeness, stdin/stdout cancellation, NFA preallocation, nested precedence rejection and comment-only cancellation accounting. Main also corrected start-symbol/state confusion, irrelevant DFA-path scans and repeated hidden-fragment copying. Final source review reported no outstanding substantiated defects; source review is not user acceptance.
- B01 awaits explicit user acceptance; focused protection tests are the next gated phase. B02/B03 remain later gated batches. M01 is not complete and no speedup is established.

## 2026-11-16 — B01 output verified; protection authorized

- User judged the inspected output correct and explicitly accepted B01 conditional on the main agent also confirming it. Fresh main-agent inspection confirmed both a members, nested b/true, key/value fields, 1e+2, punctuation and byte spans including the document's newline. Accepted implementation snapshot remains B01-0ef91f70; its source digest was rechecked unchanged.
- User declined any viewer/adapter or new inspection tooling for this intermediate slice. No viewer work will be introduced. Existing output and optional shell paging suffice.
- Entered the already agreed post-acceptance focused test phase: generator reproducibility/unsupported-feature errors, parser source/tree/span behavior and CLI output/failure boundaries. No broader editor or recovery scope is authorized by this acceptance.

## 2026-11-16 — B01 accepted behavior protected; task complete

- Added eight focused tests in cmd/grammar-gen/main_test.go, internal/parse/parser_test.go and cmd/prettiest/main_test.go. They protect reproducible/fresh generated artifacts, actionable unsupported grammar failures, nested/duplicate JSON members and fields, source/point spans, snapshot immutability, Unicode/comments and CLI stdin/file/text/JSON/error boundaries.
- go test ./... and go vet ./... pass; gofmt reports no differences. Initial nested-PREC diagnostic expectation was corrected to the existing accepted text; no production source, dependency or output changed. No new viewer/adapter or inspection tool was introduced.
- Accepted 26-file implementation digest remains 0ef91f704c0da941515c3c4233691490c833d9c939c56609f8b124e06252ef75 when excluding the three later *_test.go files. Protected 29-file snapshot digest is cf08816f068992e3d180eca217fdcdeb697f33e989a43c3b13df6743955ff2f3 using the same path+NUL+content+NUL method.
- M01-T01/B01 is complete; README/task/batch state updated. M01 remains incomplete, B02/B03 separately gated, all changes uncommitted. Upstream binary comparison and performance evidence remain absent.
