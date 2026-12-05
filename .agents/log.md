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

## 2026-11-16 — B01 checked in; B02 authorized

- User requested check-in and proceeding to the next slice. Committed accepted/protected B01 as be264ff (40 files, feat: compile JSON grammar and inspect source-backed trees); checkout was clean afterward. Existing LICENSE and unrelated paths were preserved. No remote push requested or performed.
- B02/M01-T02 is now authorized: tolerant recovery trees/diagnostics, ERROR/MISSING metadata, immutable source, bounded candidate stacks and progress/cancellation, based on pinned Tree-sitter recovery. B03 formatting and all viewer work remain outside scope.
- Read pinned parser.c/stack.c/subtree and generation recovery sources. Runtime worker owns internal/parse and internal/syntax excluding tests; main owns table seam/compiler integration/CLI/docs. Explorer supplies read-only upstream recovery inventory. Phase allows only build/static checks, not adding/modifying/running automated tests, until B02 user acceptance.
- Frozen seam adds table v2 RecoveryTokens; retains strict Parse and adds Recover result with tree, diagnostics, complete flag and candidate statistics. Node flags expose Error/Missing/HasError; no source edits. Existing inspect will display damaged-input trees with stderr diagnostics/status2. Internal APIs remain unstable.

## 2026-11-16 — B02 recovery source review checkpoint

- Runtime recovery path and CLI integration exist but remain unaccepted/unverified. Compiler worker is porting pairwise lexical conflicts/coincidence/following-token inputs to generate the error token set; no token-name hardcodes or blanket Immediate filter are acceptable. Pinned JSON includes immediate escape_sequence but excludes string_content.
- Independent source review corrected source-sized loop/cancellation gaps, global transient-version accounting, first-successful missing insertion order, separate direct-visible and descendant progress counts, and ERROR extent/child/refund costs. Main owns integration; workers must not edit tests or session records.
- Material representation finding: six capped copied stack spines, or eight whole-spine alternatives, can lose paths retained by Tree-sitter's eight links per shared graph node. Main authorized replacing only the recovery stack internals with a JSON-scoped graph representation preserving recursive predecessor alternatives. Syntax/Recover/CLI seams remain frozen; no general conflicted grammar/scanner support is added. Reviewer supplies read-only source capsule to runtime owner. This is an unresolved implementation correction, not an accepted behavior deviation.
- Do not present B02 as ready before graph-stack correction, generated eligibility, builds/static/source review and manual demonstrations. No B02 automated tests have been added/modified/run; accepted B01 remains safe in be264ff.

## 2026-11-16 — B02 candidate ready for user verification

- Candidate B02-c26ea80c: SHA256 c26ea80c436390bd82b67318b69103304fa5c3a3d73738b70243b974e6d40bf6 over35source/provenance files; method in M01-T02. Accepted B01 remains committed as be264ff; B02 is uncommitted/unaccepted.
- Implemented shared graph recovery with bounded heads/recursive links, deterministic potential-reduction/missing/priorstate/skip/EOF handling, pinned costs/progress/tie selection, immutable syntax values and chosen-tree publication. Strict Parse preserves B01 behavior; Recover drives default inspection. Go adds a separate4m graph-stack-node guard.
- Generator derives RecoveryTokens from pair-NFA conflicts, separator prefixes, following tokens and parser-state coincidence; no name/digest hardcoding. Corrected draft implicit precedence, separator scope, continued conflict traversal and work accounting. Version2 eligibility has15entries includingEOF and whitespace, includesescape_sequence and excludesstring_content. Ordinary parser/lexer table data is otherwise identical to B01. Three table digests match e328ffbe3497262a4161589df39bcd0922df803abaef48b8988fe9efe53eec1d.
- Independent source reviews closed all substantiated compiler/runtime/tree findings. Corrections include graph/link semantics, paused scheduling,64iterator order/cap, equalpositive-errorcost tie choice, progress/refund metrics, MISSING stack-boundary spans, endpoint deduplication, cancellable source-sized work and failed-lexer consumed-cursor progress. Record: docs/reviews/2026-11-16-b02-source-review.md. Reviews are not equivalence or acceptance evidence.
- Whole-module build/vet, standalone builds, gofmt and diff checks passed. Manual observations: MISSING]atbyte4 before trailingLF, cost610/versions2peak2steps38; missingcomma marks2ERRORat3:4 while retaininglater3; nested extra comma retainsb3; @andunfinishedstring/commentsretainERRORsource; validnested/Unicodeunchanged; UTF8byte0xffretainedviaJSONbase64; depth1100returnsbudgeterror/no tree. No performance/upstreambinary comparison occurred.
- No automated tests added/modified/run during B02. Existing B01 malformed CLI assertion is intentionally obsolete under the new inspected-error tree contract and must be updated after B02 acceptance, alongside focused recovery/source/span/limit tests. README and task records distinguish candidate from accepted features. B03 remains separately gated; no viewer/tooling introduced.

## 2026-11-16 — B02 accepted; protection phase

- User accepted B02-c26ea80c with "Seems okay to me". The accepted source digest was rechecked before protection edits. B02 tests may now be added/updated/run under the agreed batch workflow; B03 source approval is not implied.
- Tester owns only new internal/parse/recovery_test.go for focused accepted recovery/source/span/limit behavior; main owns CLI/generator test updates and session/task records. No production changes planned. Reopen affected acceptance if a test exposes a material behavior change.

## 2026-11-16 — B02 accepted behavior protected; check-in prepared

- Added nine focused tests and updated the superseded B01 malformed-CLI assertion. Parser coverage protects zero-width missing syntax, costs, later values/fields, unfinished string/comment retention, exact invalidUTF8 source, selected-tree reachability/flags/spans, pre-cancellation and visible-depth limits. Compiler protection checks the pinned recovery set; CLI checks recovered text/JSON/status, exact byte fallback and cancellation without a successful dump.
- go test ./... passed, with targeted parser checks after the last fixture adjustment; go vet ./..., gofmt and whitespace checks passed. The only failed first expectation was too-specific unfinished-string ERROR scope; it was corrected to the already accepted partial-object shape. No production behavior changed and no production defect was found.
- Protected source snapshot B02-protected-6702c4ef: SHA256 6702c4ef599cb68a321b46e7714de3027b59854370e6f6c380524c27e5a42b95 over37files. Production/provenance files were compared to the accepted35file manifest and are unchanged; only tests/docs changed during protection.
- Main is checking in the accepted/protected B02 scope under the user's check-in workflow. B03 remains separately gated. Mid-parse cancellation, full upstream binary conformance and performance remain unproven; no new viewer/tooling or dependencies were added.

## 2026-11-16 — B03 formatting authorized

- B02 was committed as bef237b and checkout was clean. User then said "Go ahead" after the B03 description, authorizing M01-T03/B03: JSON validation/formatting, shared fixed defaults, stdin/stdout/check/safe writes, selection/exclusions and diagnostics. No config/style overrides, custom globs, viewers, LSP or new languages are included.
- Read product/formatting contracts and pinned Prettier sources at deda65fd47c285b974e2a4397f26a33cfc1746b8. Reference files are cached under /Volumes/Data/tmp/prettiest-b03-upstream/. No B03 automated tests may be added/modified/run before user acceptance.
- Main owns engine/validator/CLI integration, shared work budget and docs. Rendering, JSON document printing and file handling will be delegated with disjoint ownership and frozen interfaces. Parser Result.WorkUsed exposes existing operation count so formatting phases share the same32m request budget; this is internal metadata and does not alter inspect output.

## 2026-11-16 — B03 candidate ready for verification

- Candidate B03-16548355: 64-file source/provenance SHA256 16548355982adc10c958061127131e7853040a0b145192c934d0c2ae22bf0ff4, clean starting baseline bef237b. Task records snapshot method, binary SHA and controlled manual evidence. Uncommitted/unaccepted; no automated tests added/modified/run and existing test files unchanged.
- Implemented shared fixed-policy JSON engine, RFC8259 span validation, immutable document layout, exact pinned emoji/East Asian/narrow widths, source-backed string/textual number printing, stdin/stdout/check and guarded writes. Width explicitly freezes host-dependent Mn/Me categories to Unicode17.0 with Go/Unicode notices. No new Go modules or runtime upstream fetch needed.
- Independent source review corrected collection shape counts, comma ownership in numeric fill, closing-array softlines, minimum fractional digit and object/array separator blankline semantics. Safety review corrected relative-cwd exclusion bypass and report-output failure statuses. Both reviewers closed substantiated findings; no renderer/width or further validator/replacement defect substantiated. Review is not user acceptance or full upstream equivalence.
- Build/vet/standalone build, gofmt and whitespace/Markdown links passed. Controlled manual observations confirmed byte-identical malformed output using hashes, diagnostics/status2/no invalid writes, idempotence, mode0640, unchanged symlink refusal, independent batch continuation, relative exclusions, failed temp creation retaining original, Ctrl-C waiting for stdin and depth exhaustion. Initial baseline/differential executable comparison remain post-acceptance work.
- One final blankline demonstration initially used the older bin/prettiest; main rebuilt it from corrected source and repeated those examples before recording final results. Keep artifact version tied to source when verifying.
- Next: user verifies B03 candidate, then focused protection and initial M01 performance baseline. M01 remains incomplete; M02 is gated. No check-in of unaccepted B03 under B02 authorization.

## 2026-11-17 — B03 accepted; protection and baseline

- User accepted B03-16548355 with "lgtm". Reverified all64source/provenance files still hash to16548355982adc10c958061127131e7853040a0b145192c934d0c2ae22bf0ff4 before test edits. Focused tests and M01 initial performance baseline are now authorized under the approved workflow.
- Three testers have disjoint new test-file ownership for shared engine/width, file safety and CLI workflows. Main owns baseline, integration and records. No production changes planned; reopen affected acceptance for any behavioral correction.

## 2026-11-17 — B03 protected, baseline recorded; M01 complete

- Added26focused top-level tests across4newfiles for engine/width, file safety and CLI; added1benchmark file. Whole-module go test, build, vet, gofmt/whitespace pass. Worker checks passed. Initial test-oracle/fixture mistakes were corrected; no production defect found and all64accepted source/provenance files remain hash-identical. Protected69file SHA2565ac0dd500851cc929a7cd4290ca0fe01b0e2c1038df059e9c141e8549ee9ad60.
- Recorded reproducible early baseline plus scripts/raw samples in M01 folder. Exact Prettier3.10.1 tarball integrity verified, direct registry download only; no npm install, config or runtime dependency introduced. npm gitHead bd676aae differs from design sourcepin deda65fd; report distinguishes released benchmark artifact from source reference.
- Apple M4,24GiB,macOS27.0.1,Go1.27.1,Node24.19.0. Four output comparisons match. Fresh CLI medians range3.33–29.56ms vs45.61–75.88ms; peak RSS lower for Go. Warm larger fixtures are slower: record16.82ms vs8.98ms; numeric15.20vs6.86; Unicode1.60vs0.83. Go record allocation volume46MB/op is a future profiling target, not an optimized result. No general speedup, incremental latency or broad equivalence established.
- Hardware metadata and macOS time -l needed approved sandbox elevation; the first sandbox memory measurement failed before reporting. Final measurements ran serially with required metric access; unrelated background machine load was not controlled. No source optimization occurred.
- M01 all tasks accepted/protected and early baseline complete. Preparing the accepted B03 check-in under standing slice workflow; M02 source remains separately gated. No config/viewer/newlanguage/LSP scope added.

## 2026-11-17 — B04/M02 source authorized

- M01 was committed as48d93b9; clean checkout reverified. User "Go ahead" after M02-next authorizes its established stdio LSP scope. B04 combines M02-T01+M02-T03 against the existing shared formatter/defaults; acceptance/tests remain separately gated.
- Read project/delegation workflow and current contracts; verified official LSP3.17 source via GitHub gh-pages (webpage rendering only exposed TOC). Independent design review accepted single owner/one worker, adding transactional-change quarantine, bounded serialized output, finite input frontier, retained-snapshot accounting and exact request completion safeguards.
- Main owns integrated server/protocol/CLI/docs; bounded workers own wire and textdoc packages with frozen APIs. No tests may be added/modified/run in implementation. No document disk reads/writes, settings/config, extension, newlanguage or incremental parser scope.

## 2026-11-17 — overnight source authorization and verified partial slices

- User expanded scope to unsupervised M02,M03,M04,M06 until04:00Brisbane (=18:00UTC2026-11-16), preserving unfinished work/checkpoints and simple verification guide. Source progression across pending acceptance is authorized; user acceptance is still pending per slice. Asynctest-gate clarification unanswered, so no automatedtests added/modified/run. M06 performance measurement tooling has no correctness assertions and uses no go test.
- Candidate branch overnight/2026-11-17 created from48d93b9; accepted master untouched. Featurefreeze03:45, package/checkpoint final by04:00. No remote publication/global install.
- M02 B04 source/manual workflows complete; review fixed Unicode diagnostic endpoints splittingUTF8 and unboundedlanguageId metadata. Owner remainsresponsive withboundedserializedwriter; quarantineinvalidsync untilfullreplace; UTF16newlinesandgenerationlifetime handling. Manualbasicconsole provesnormal/damaged/Unicode/CRLF/excluded/cancel/stale/reopen/shutdown.
- M03 frontendIR/preflight and staticintegerprecedence opt-in compiler implemented/reviewed. StrictJSONtable bytes unchanged. Word:null falseblocker fixed. RemainingTS alias/named/dynamic/conflict/GLR/inline/word/scanner/regex work explicit, noTSruntime/formatter registered. Static9symbol6production11stateexample compiled extended; strict rejects.
- M04 actualJSONsuffixreuse implemented/source-reviewed, graphpushskipsdescendantwork withanchoredcloning/compactionmaps andcumulativefallbackbudget; partialnotfullTree-sitterincremental/scannerreuse. SharedFormatSnapshot+LSPcachebounded. Manualcounter reductions and multilinefreshsyntaxhash equality recorded in task. No broadautomatedequivalence run.
- M06 packagingpreparation implemented; review corrected unmanifestedGoconfig/overlay/workspaces, omittedsymlinkinputs, deletingpriorpackageadditions, andunignoreddistdirty-state changes. Prioroutputs retainedasbackup; exactsource/binary/env/license/guide/helper manifest+deterministictar. Finalartifact/measurements pendingcurrentcode/guidefreeze.

## 2026-11-17 — first overnight checkpoint ready

- Whole-module build/vet, gofmt, whitespace/local-link checks pass for currentcompletedGo slices; strictJSONgeneratedtables still e328ffbe…ec1d. No *_test.go edits and no testexecution.
- Added manualguide perCLI/LSP/compiler/reuse/package slice. Controlled M04 multiline fresh/reused syntax hashes match; parser-work counters positive. IndependentM04integrationreviewclosed no defects.
- Additional protocolencodingguard rejects unpairedwire UTF16surrogates beforeGoJSONreplacement; parseerrorends session ratherthanleavingpossiblystaledocs eligible. Source-reviewed and manualescaped-source/raw-wire cases verified.
- M06measurementdriver implemented; preliminaryruns are harness-only becausebinarywas changing. Review/finalfrozenbinary/RSS run stillpending. M06fullrelease remainsincomplete.
- Preparing a candidate sourcecheckpoint onovernightbranch so unfinishedlaterworkcanbestashedwithoutlosing usableJSONCLI/LSP/reuse source. Sourceacceptancependingforallnewslices.

## 2026-11-17 — reviewed alias and tooling checkpoint

- Committed first overnight candidate as 06a3325 on overnight/2026-11-17; master remains accepted 48d93b9. Detached checkout /Volumes/Data/tmp/prettiest-checkpoint-06a3325 produced dist/checkpoint-06a3325/prettiest-darwin-arm64. All package checksums passed; binary SHA256 2e47e46d2c7da7124728dcd237afdd6ad7524113196068d92937f22b1c00c472.
- Production-edge alias slice complete and independently source-reviewed; whole-module build/vet pass. Optional v3 metadata, immutable reduction views and budgeted v3 compaction; strict JSON generation remains e328ffbe…ec1d. Checked-in alias example generated d4fd28e0…f362c. Runtime alias behavior is not tested; hidden lexical MISSING remains restricted.
- Performance driver source review closed output overwrite, deadline and process-group cleanup findings. Final frozen-binary measurement remains next. No automated correctness tests run.
- Follow-on audit disproved original Unicode shorthand parity premise: pinned expand_tokens.rs rewrites shorthands to ASCII. Accepted JSON Unicode expansion is retained and documented as a local difference. No silent behavior change.
- Next approved bounded M03 compiler slice: named/symbol ordered syntactic precedence, compiler-only typed metadata and exact ordered comparator. No GLR/scanner/runtime expansion. Executor holds source until this checkpoint is committed. Acceptance remains pending.

## 2026-11-17 — ordered precedence, sequential reuse and profile checkpoint

- 9b1d6b5 preserved reviewed aliases and measurement tooling; checksum-verified standalone package is in dist/checkpoint-9b1d6b5/prettiest-darwin-arm64, source SHA a7664f69…150f7, binary7cac233d…1fd2c.
- Ordered named/symbol precedence implemented and independently re-reviewed. P2 symbol spelling collision fixed via declared ID; P2 order-sensitive filtering fixed via pinned completed-item total key, charged stable sorting. Root added item.rs source attribution. Strict JSON/integer/alias/named output digests preserved. Direct reversed-pair validation intentionally corrects pinned mutable-loop-variable omission.
- M04 descendant metadata now survives root reuse; CLI --previous accepts up to16 oldest-first snapshots. Independent source review closed; whole build/vet/static pass. Manual52byte chain reuses2subtrees18bytes, lexer103vs163,dispatch52vs82. Multiline/emoji62byte chain reuses2subtrees23bytes; fresh/reused syntax projection SHA572a00a081ce9d1714e4f83ba549202fe1407eadda2b8d5bb24f600499b09949. No automated test suite.
- Measurement driver timing corrected after inspecting CPython waitpid polling: blocking communicate plus independent joined deadline watchdog. Re-review closed timing boundary. Earlier9b timing run is preliminary, not finalreport.
- Added reviewed standalone performance-only profiler. Final GC after timing/CPU stop makes sampled allocs current; labels separate cumulative sampled allocations from timed TotalAlloc. Fifty fresh JSON iterations allocated2,903,952,408bytes (~58MB/op), compaction~30% flat sampled allocation. Raw profiles/summary are retained under docs/milestones/06-release/profiling-2026-11-17/before.
- Next approved M06 tuning: capacity-only compaction hint, cost-zero recovery top.count (extrasalreadyincluded), strict root nodeCount+extras, bounded by arena size and65536. No graph/diagnostic/order/work changes. Architect reviewed. Implement/review/re-measure; no benefit claimed yet.
- All overnight code remains unaccepted; no tests added/modified/run. Deadline04:00, featurefreeze03:45, preserve source/artifacts atcutoff.

## 2026-11-17 — final runtime/compiler source freeze prepared

- fe61acf preserves the reviewed pre-tuning checkpoint. Current source adds reviewed capacity-only compaction hints, exact unchanged-snapshot immutable reuse, extended indirect cycle validation, and corrected EOF Accept filtering. All substantive findings from fresh integrated compiler/LSP/delivery review are closed. StrictJSON/integer/prettyalias/named digests remain e328.../e5f9.../d4fd.../4c64...; newnegative-self example9d599...f8fadf.
- Manual unchanged50byte result: reused1/full50bytes, clone/lex/dispatch0; followingnestededit andundo keep2subtrees18bytes. A repeated RFC-invalid NBSP document stillpublished json-whitespace1:2 and[] edits twice; repair andunchangedvalidbuffer returnednormaledit, shutdownnull/exit0. Validation stillruns aftertree reuse.
- Capacity hint reduced exactprofileworkload TotalAlloc19.128% (2.904GB→2.348GB/50iterations), no walltimeclaim. Both profilebinaries reproduced byte-for-byte from clean fe61acf and retained capacity-only patch with forced Go settings. Before/afterprofiles+summaries+patch localunderM06.
- Delivery review fixed guide package/source executable paths and measurement reproduction steps. New inner PAYLOAD-SHA256SUMS precedes tar andtravelsinsideit; outer SHA256SUMS covers innerlist+payload+archive. Source correction reviewed, AST checks pass; finalartifactstaticinspection pending.
- Wholemodulebuild/vet, gofmt, whitespace and localMarkdownpaths pass. No testfilediff sinceaccepted48d93b9; no automatedtests run. Sourcefeaturework nowfrozen exceptsubstantiatedreview/packagingfixes. Nextcommitcurrentcandidate, packagefromcleanisolatedcheckout, runcorrectedfinalperformancecapture andpackage manualwalkthrough, finaltaskstatus/guide/records. Deadline04:00unchanged.

## 2026-11-17 — artifact C verified; final compiler-only slice reviewed

- Clean runtime/sourcecheckpoint7176f9aa94daa23ff8035ca26a1bf29593441665 produced dist/overnight-2026-11-17/prettiest-darwin-arm64. Binary0676c97cf13a5a95819b6c2c89d7156ad289f8fabedaef2ab5d98baa8b570a39; archive5fbc9bdf…73a36; source99files39ee63f3…cb17e. Independentstaticartifactinspection confirmedallsourcehashes/manifest/guide/helper, inner18/outer20checksums,20safearchivemembers, normalizedmetadata andGo1.27.1arm64CGO0.
- Extractedarchive outsidecheckout passedcontrolledmanualCLI stdin/check-write-check/invalidwritepreservation/explicitTSrejection andLSP UTF16emojiSequentialchange(end21), malformed[]/repair/shutdownnull0. Same-source50byte counters1snapshot0clones/lex/dispatch andnestedchain2subtrees18bytes matchedguide.
- Correctedfrozenbinarymeasurements5samplescomplete, rawreport retainedlocallyM06. CLI median40.56ms with448.58msfirstsample retained; LSP ready-format10.33/10.48ms, edit-to-latestdiag17.47ms. Independentdatareview confirmedarithmetic/identities/methodlimits; no coldstart/general speedupclaim. Profile19.1%lowerallocationseparatepairedresult.
- Remainingwindowusedforonecompiler-onlyslice: OpRepeat enabledonlyextended, pre-Simplify finite/unboundedinstructionbound arithmeticcheckedandexpandedworkcharged. Strictpathunchanged, allpreviousgenerateddigestsunchanged. Independentreviewclosednullable/empty/capture/nestedbounds againstGo1.27.1; count/nestedproduct1000compatibilitylimitexplicit. Newmanualcountedexample5symbols/1production/5parseStates/8lexStates, generatedSHA04ffca77…4cc83; strictrejects. Build/vet/gofmt/diff/localLinks pass, no testfilechanges orautomatedtests.
- Nextcommitreviewedcompiler-onlysource+deliverydocs, rebuildfinalpackagefromcleancheckpoint(--replace retainsCbackup), confirmmainbinaryidentity. Ifidenticalretainmeasureddatawithexplicitcompiler-onlysourceupdate; otherwise remeasure. Finishrecords/docs-onlycheckinbefore04:00. No furtherfeaturework.

## 2026-11-17 — final source and artifact verified

- Final reviewed source6c616f004d32334d7b3b8c0bbc4192f19c6e1a36 packaged from clean isolated checkout. Main CLI/LSP binary remains byte-identical0676c97cf13a5a95819b6c2c89d7156ad289f8fabedaef2ab5d98baa8b570a39, so prior controlled manual and timing evidence identifies the same executable.
- Final archive2d8f2e8f92cc80d79723f97529f551b7268d070ede27b2ce53ff47c6cb64319d, source99filesSHA4146aaa4d7dd4bc0c61f109106f78450a51dc9fc7fe7b01723f1689e05e5f218, manifest84145dcdc8d05ad62af4e3ad43533e21a653d45946c6d7a3ca5f3c4a6e68fce2. Independent final static inspection confirmed source/guide/helper identity, inner18/outer20 checksum coverage and20safe normalized archive members. Old7176 package retained as backup; no existing work discarded.
- Final local delivery index, full manual guide, raw timing report and profiling evidence are recorded. Independent data review confirmed every rounded statistic and retained slow first CLI sample. No general speedup, broad conformance or user acceptance claimed.
- Exact paired profiling source variant now preserved as1e07f0c0019c163b99e9a0b606e1e03510d3fc79 on local evidence/compaction-profile-2026-11-17; reproduction checkout is clean. Patch/raw profiles also retained in main docs.
- Source work finished before cutoff. No active agent work, no uncommitted implementation or stash. M02 implementation ready for user verification; M03/M04/M06 parent milestones remain incomplete. No automated tests added/modified/run for overnight candidates; acceptance/protection remains next. Final documentation-only check-in follows.

## 2026-11-17 — acceptance, focused protection and language expansion

- User explicitly accepts available6c616f0 slices while continuing real-world checks. This permits focused tests; no unfinished parent milestone is deemed complete. Added17focusedtestfunctions in5newfiles; full go test ./... passed. All99acceptedmanifestinputs hash-identical; no productionchanges.
- User requests TOML,YAML,Go,Swift,Markdownwithcodeblocks,JSX,HTML,CSS. M07localtaskfolder tracksall8 plusfences andownGoCSTseparately. UserasksGoarchitecturalfit; sourceaudit confirmsFormat result+optionalparsecache supports aclosedbackend. UserexplicitlyapprovesGo formatting first usingstdlibcanonicalgofmt, noexternalprocess; ownCSTinspection/incrementallater.
- FirstGo sourcebatch nowapproved: sharedformatresult/selection, nativeprivateGoAST, CLI+LSP, erroridentity/noedit, fixedgofmtpolicy. Selection helper languages.ResolveFormatting centralizesnames/extensions whileLookupretainsonlyownCSTtables, keepingfiles.Expandinterfaceunchanged. No plugin/generalcacheframework. Nativecallsnotpreemptible; finiteinput/AST/outputguards, physicaloffsetsfor//line, contextchecks; noorphanworkgoroutines. NewGosourcewillusebuild/vet/manual/source-reviewonly, noautomatedtests untilaccepted.

## 2026-11-17 — Go formatting candidate

- Approved M07-T01 implemented through the native Go 1.27.1 parser/formatter with a closed formatting selector. CLI and LSP share results; own CST Lookup remains JSON-only and Go snapshots return no cache.
- Independent source review closed a diagnostic amplification issue: retain at most 256 errors before conversion, check context, and map physical positions in one source scan. Native parse/formatter allocations and cancellation remain explicitly limited guarantees.
- Root build, gofmt, whitespace and controlled manual CLI/LSP sessions passed. Mixed JSON/Go check/write/check, same-toolchain gofmt comparison, malformed byte preservation, physical //line positions, unsupported IDs/inspection and unsaved LSP malformed no-edit/shutdown were observed. No automated tests run or changed for unaccepted Go.
- Guide and M07 task carry evidence and pending acceptance. Worker build/vet result, source checkpoint and separate package are next; accepted overnight artifacts are preserved.

- Freeze confirmation: whole-module go build ./... and go vet ./... passed; strict JSON table SHA e328ffbe3497262a4161589df39bcd0922df803abaef48b8988fe9efe53eec1d unchanged. No test-file diff from a4fd87c.

- Candidate source f443e41, clean package checkpoint185863c preserved. Package dist/go-format-2026-11-17/prettiest-darwin-arm64: binary26834c9da1594d0af9d0e279e1a852d82378458a25bad5146d06a666ae7dc4fc, archiveabae3d7e43fa4e3396701806c05a1b4140a5ad80d262e0be99f95b9bfb236920, source105filesSHA506b041707c085bf0b41689eae313444489bf5fb8fbd210a16d54306aff6032d. Checksums and packaged CLI/unsaved-LSP valid/malformed/shutdown smoke passed. User acceptance and Go tests pending.
- Independent static package review passed: clean source/toolchain/guide/helper identities, 20 outer and 18 payload checksums, archive paths/bytes; no material mismatch.

## 2026-11-17 — approved tag alignment and tooling investigation

- User approves private-AST tag alignment before native Go printing, avoiding an extra parse/output rewrite. M07-T11 records bounded eligible groups, unchanged key/value spellings and conservative unsupported-tag preservation. This extends canonical gofmt and changes raw tag literals; no universal semantic-equivalence claim.
- User asks to look into golangci-lint and tsgo. Primary-source investigation delegated; purpose product integration versus development checks is being clarified. No tooling source/install/runtime integration is yet approved.
- New tag source phase uses build/static/manual/source review only; Go tests await acceptance of the augmented batch.

- Tooling scope clarified: product checks for users projects, investigate first. Pinned source assessment saved in docs/research/2026-11-17-lint-typecheck-integration.md. Recommend separate read-only saved-project CLI commands using optional companions before unsaved LSP work; strict built-in direction/config/versions/process ownership still require decisions. golangci snapshot175a49c GPLv3, current TypeScript6867202 has internal Go compiler packages and process APIs; no tools installed/executed/integrated.
- Tag eligibility refined by AST shape rather than original single-line source layout to avoid second-format drift when gofmt expands inline structs/collapses simple types. Original physical endpoints must be cached before tag literal Value changes.

## 2026-11-17 — tag candidate freeze and product-tool report

- M07-T11 source+docs review closed all substantiated findings. Names are single named fields, tag keys match conventional printableASCII grammar including zero gaps; unsupported source-aware type layouts are excluded. Trailing comments use original physical source end scans, avoiding CR-normalized AST Comment.End drift. Raw values/escapes retained, aggregate replacements preflight128MiB, source cached before mutations.
- Whole-module Go1.27.1 build/vet, gofmt/diff checks pass. No test-file changes/runs. Root controlled manual CLI examples show requested tag columns and stable second output; boundaries/escapes/nested/inline/punctuation/zero-gap/groupedimports/multiline type/CRcomment examples checked. Check1->write->check0. Malformed //line input preserved with physical bytes53:54. Unsaved LSP aligned-edit and shutdownnull0 observed. Preview SHAa0722b900d3817fbca74a2822576dbc6adc7badcf9008b4c1f48adabbc9d423d.
- Tooling report written from delegated primary-source investigation. Product saved-project checks via optional companions proposed; not implemented/approved. Golangci licenseGPLv3 vs projectApache2.0 and TypeScript internal Go packages make direct embedding a deliberate larger decision. Current native TypeScript has process API/LSP source, stability/unsaved integration unverified. Source pins in report. No installs/tools execution.
- Next source checkpoint, separate tag package, checksum/identity proof, final delivery. User acceptance of enhancedGo and postacceptance protection remain pending.

- Final M07-T11 artifact: production5452813, clean package38c4c3b; dist/go-tags-2026-11-17/prettiest-darwin-arm64. Binarya0722b900d3817fbca74a2822576dbc6adc7badcf9008b4c1f48adabbc9d423d identical to manually checked preview; archive7f16f7747c4cb7eb2b93b8a248d9f44c2af0aad95e748b94c27ddc87cddbcd46; source106filesf935db87080516938ffbe9e425a9adbb2584fbe2f746f1d7bc56d851f601477b. Root + independent static artifact checks passed, all20outer/18payload hashes and archive bytes/paths. Earlier package binaries unchanged.
- Tool research clarified that proposed read-only means no source autofixes, not proven zero writes: TypeScript incremental can write buildinfo with noEmit, so cache/output policy must be defined and verified in any approved integration slice. User Go acceptance and lint/typecheck source approval remain pending.

## 2026-11-17 — capability-oriented CLI contract

- User requires CLI standardized by LSP capabilities, without language-specific subcommands. D18 records direction; contracts/research/roadmap replace separate lint/typecheck command proposal with one diagnostics capability and providers selected by language/context. Proposed file/workspace mapping follows LSP3.17 textDocument/diagnostic and workspace/diagnostic; formatting remains textDocument/formatting.
- CLI and LSP should share implementations without spawning LSP for ordinary CLI work. Provider attribution via source/code, supported-only capability reporting; check keeps formatting-only convenience, inspect remains project extension. Exact new syntax/output/exit/providers/process policies still require scoped approval. Current LSP push diagnostics do not imply pull implementation.
- Documentation-only change. Source/artifacts unchanged; no builds/tests applicable. Git whitespace/local-link checks used.

## 2026-11-17 — public lint naming and CLI inventory

- User approves lint as the developer-facing name; diagnostics remains the shared/LSP capability. Updated D18, contracts, research examples and roadmap so no public diagnostics/typecheck command is proposed.
- Verified current subcommands/flags against cmd/prettiest/main.go and format.go. Recorded full review inventory for format/check/inspect/lsp plus proposed lint/capabilities, saved-file versus workspace modes, flag placement and proposed lint exits. New flags/output/exit/provider contracts remain source-plan proposals. No source/artifact changes or tests/builds; documentation checks only.

## 2026-11-17 — agreed report-only exits and explicit modifications

- User approves D19: format without write reports would-change with1, explicit --write permits formatting writes and returns0 on success. Lint reports findings with1, explicit --fix permits supported fixes and returns1 when findings remain. Usage/operational failure2, malformed formatting unchanged with2. Separate check command/flag redundant in target; previous default-write and check-wrapper alternatives not selected.
- Canonical decisions/contracts/research/roadmap updated. New M06-T03 tracks future CLI migration, separating agreed behavior from concrete stdout/batch/stdin/provider/fix design and source authorization. Existing binaries/artifacts/README quickstart retain previous interface; no source, tests or binaries changed.
- Only documentation whitespace/relative-link checks apply. EnhancedGo acceptance and toolintegration approval remain pending.

## 2026-11-17 — authorized CLI source migration

- User explicitly requests implementation of agreed D19. Format-only batch authorized: retain singlefile/stdin stdout and invalid identity, changed1; multiplepaths/sole-directory report onstderr emptystdout, changed1; explicitwrite success0, invalid/operational2 highest. Remove check routing/help; no alias/flag. No style/parse/safety/LSP/toolintegration changes.
- Delegated two CLI files to executor, independent read-only reviewer; root docs/manual/artifact. No automated tests in source phase. Existing check/exit test expectations intentionally await acceptance-phase migration. Lint/fix/capabilities/provider details remain outside current approved source batch.

- CLI source freeze: two command files plus necessary dependent measurement-driver status compatibility. Driver accepts0/1 only, records acceptedcodes, still rejects2/signals and requiresRSS. Independent reviewer closed all source/help/driver checks. WholemoduleGo1.27.1 build/vet, gofmt/diff, PythonAST pass. No tests or measurements run; old test expectations need acceptance-phase update.
- Finalpreview682c11539138f0fab8f2b669f7dd7df09251ef178b2394f0d6687246f16e7568. Controlled manual directory JSON/Go1(stdout0bytes, no-writebytecmp), explicitwrite0->unchangeddir0; changedstdin1/unchangedfile0; malformedstdout/writeidentity2; mixedinvalidthenchanged2; removedcheck/flag2; excludedstdin0/force1. Source/JSONtable unchanged outside scopedCLI/driver edits. Next freezecommit, separatepackage and exactbinary/checksum proof.

- CLI clean checkpoint924f361cff7a6386cdcdf78c6896bd81177a0716 packaged separately in dist/cli-contract-2026-11-17/prettiest-darwin-arm64. Binary682c11539138f0fab8f2b669f7dd7df09251ef178b2394f0d6687246f16e7568 identical to finalmanualpreview; archive3abbae64329793706e1b8088a4bbcd01cfede08732e75c1b97cb89c42276d617; source106files96e272b5f1c33b93d14d468fc18b0d21d70c78aac1dd11fbaa67e85885f7ba21. Root20checksums passed, olderpackagebinaryhashes unchanged. Independent staticartifact review pending; useracceptance/testmigration next.
- Independent finalartifact review passed: clean924f361,106sourcehashes/aggregate, Go1.27.1darwinarm64CGO0, guide/helper bytes,20outer/18payloadchecksums,19matchingarchivefiles/nolinks. No mismatches. Candidate ready for user verification; no automatedtests before acceptance.

## 2026-11-17 — positional tag-column correction

- User reports old CLI package unchanged for real example. Recreation from visible screenshot repeated unchanged twice; manual expected-column diff fails. Exact cause: keySignature grouping splits different order/names into singletons and width assumed identical keys. User explicitly clarifies ordinal columns regardless of key. No user watchdog file read/written; reproduction in own tmpfixtures.
- Authorized R1 changed only go_tags.go: positional groups, fullentry widths, perrow end counts for ragged tags, no key uniqueness restriction. Key order/raw values/escapes retained; existing eligibility/boundary/cancellation/preallocation guards remain. D17/task/guide updated; no extra parse/CLI change.
- WholemoduleGo1.27.1build/vet/gofmt/diff + independent source review pass. Root manual screenshotdiff now0, readonly1, writeformatted0->unchanged0/repeatedbytes0. Ragged/repeated/differinglengthkeys/escapes and boundaries observed; malformedwriteidentity2. UnsavedLSP alignededit->apply->[]/shutdown0. No automated tests or testfile edits; acceptance/regression protection pending.
- Preview444b81b8a25dd2d03fc8ab7e0957e15bd12b538d45163ed1f4574fd5acf226bc, sourcehelpercd4c9629cc3352c5b8dfa4ca1f2923496326cd50fdaff0e782cd126b4c207bfb. Next frozencommit+newpackage go-tag-columns-2026-11-17; retain older packages and clearly directuser to updatedbinary.

- R1 clean sourceb40b117e5da1ff14d04e9f214c19c29979b89bcb packaged separately in dist/go-tag-columns-2026-11-17/prettiest-darwin-arm64. Binary444b81b8a25dd2d03fc8ab7e0957e15bd12b538d45163ed1f4574fd5acf226bc equals manually exercised preview; root20checksums pass. Archive6d28b9ee3b3f35300933693c12e6a1da302f82a9d23b7c34dc3a022f9cad031a, source106files56a7af5332887eda0bfd77d73c478763eea3a2a08db548453ab3072802eb1726. Oldcli-contractbinary unchanged; newpath must be communicated. Independent staticartifact review finishing.
- R1 independent static artifact review passed:106sourcefiles/aggregate,20outer/18payloadchecksums,19safe matchingarchivefiles, guide/helper, binary/archive and Go1.27.1darwinarm64CGO0trimpath metadata allmatch. No mismatches. Candidate ready for userverification; automatedtests pendingacceptance.

## 2026-11-17 — terminal tag spaces and verified bin delivery

- User reports trailing gap and requests future verified builds in ./bin. Recreated visible rawtag Directorylastentry+gap against shippedR1: unchanged, expecteddiff fails. Cause walk rejects terminal separator spaces, excluding the tag. R2 accepts/removes ONLY finalASCIIseparatorgap, preserving quotedvalues and singleton internal gaps inclzero. Singletonrewrites included in aggregatepreflight. No key reorder/type/CLI/default changes. No real watchdog file accessed.
- Workergo_tags-only helperSHA2b3bb2dafcc6e6036e61239fdceb743eca9f5e187b19f69745a2078ce3818625; source review clean. WholemoduleGo1.27.1build/vet/gofmt/diff pass. Manual screenshotdiff0, readonly1, write0/secondunchanged0/repeatedbytes0; singletonquoted2spaces/internal3spaces/zero-gap exactexpected0. UnsavedLSP trimsfinalgap, apply->[]/shutdown0. No automatedtests/testfileedits.
- D20 recorded: all future verifiedbuilds inbin, current bin/prettiest after verification; preservepriorbinary. Root3line packagerdefault dist->bin + AST/help/staticreview pass. Unrelated .DS_Store remainsuntracked; source will be committed and packaged fromcleanisolatedworktree, outputsrootbin. Preview4656ae184620b9106ba74f347c0e17a09a1a1c3d3bc8c617fc62f2d35e244242; artifact/promotion/useracceptance next.

- R2 clean source3e5b364b064b93c0801c093b748cef688023fa5d built from retained /Volumes/Data/tmp/prettiest-r2-delivery-3e5b364, outputrootbin/prettiest-darwin-arm64. Binary4656ae184620b9106ba74f347c0e17a09a1a1c3d3bc8c617fc62f2d35e244242 matchesmanualpreview; archive56b04b19171450e8be8847404746aa26ad8a6a2aa70f1788cbe41d88f38304e1; source106files63468683e0e7c17ef117687692a21d71a500a5ea82e6b02ea211e93f1afd18b6. Root+independentartifactchecks pass106source/20outer/18payload/19archivefiles+metadata/guide/helper/notices.
- Promoted identical reviewedpackagebytes atomically to bin/prettiest after preserving/byteverifying oldbinary bin/archive/prettiest-before-r2-43e617f57fedc1c6bd5c34d4d79fe949ac9cb565805319f2b4bf4bca81dfbf87. PromotedCLI screenshotexpectedcmp0. No processes restarted. Useracceptance/regressiontests pending. Allverifiedoutputsunderbin; unrelatedroot.DS_Store leftuntracked untouched.

## 2026-11-17 — leading tag separator correction

- User reports corresponding frontgap. Manual visibleexample (prefix1/2/4spaces) onpromotedR2 reproduces unchanged +expecteddiff1. Source only go_tags.go: skipASCIIprefix beforevalidatedentries, rejectallspace/invalid, markleading-onlychanged forpreflight; rebuildingalreadyomitsgap. No literalTrimSpace/valuechange or extra pass. ExistingR2suffix/singletongaps/ordinalgroups/ctx/preflight preserved.
- Independentreview passedhelper05a31d303572ef16d05717904da28033e9cc1a08017cb514f5e643f5c11372dd. WholemoduleGo1.27.1build/vet/gofmt/diff pass; no automatedtests/testfileedits. Rootmanualscreenshotcmp0/readonly1/writeformatted0->unchanged0; combinedgaps/quotedbothendspaces/singleton3spaces/zerogaps exactexpected0/secondbytes0; whitespaceonly+malformed unchanged. UnsavedLSP edit->apply->[]/shutdown0.
- Preview8266aca738b2507f23bcb96667fb234b7f69a044045727a6749631c722a55bc0. Nextcleanisolatedcommitbuild tobin witholdpackagebackup, independentartifactverification, archiveoldbin/prettiest thenatomicpromotion. Unrelated .DS_Store untouched/untracked. Useracceptance/regressionspending.

- R3 source547609ae5f951794dd599553206539125ae8ef17 cleanclone /Volumes/Data/tmp/prettiest-r3-delivery-547609a packagedrootbin with --replace retaining oldpackagebackup. Binary8266aca738b2507f23bcb96667fb234b7f69a044045727a6749631c722a55bc0; archivec6053676dafb889fbd8915eccb5aea671095a66ffcafc00aa2d7431826e812dc; source106files8f16f1f9b328561708837af71232505826ec8f12e58c4fc417f186f93ce0f520. Independentartifactreview pass106source/20outer/18payload/19archivefiles+metadata/sourcepayload.
- Preservedoldbin/prettiest asbin/archive/prettiest-before-r3-4656ae184620b9106ba74f347c0e17a09a1a1c3d3bc8c617fc62f2d35e244242 and atomicallypromotedverifiedbytes to ./bin/prettiest. PromotedCLI screenshotexpectedcmp0. No tests or processrestart. Useracceptance/regressionsnext; unrelated .DS_Store untouched.

## 2026-11-17 — current CLI/Go formatting accepted

- User says "looks good" for verified ./bin/prettiest8266aca738b2507f23bcb96667fb234b7f69a044045727a6749631c722a55bc0, source547609a / docsHEADb1bd6b1. Records accept implementednativeGo, ordinaltagcolumns/leading+trailing cleanup andformat-onlyCLI; no unfinishedparentmilestone/otherlanguage/toolintegration acceptance implied.
- Postacceptanceprotectionauthorizedbyuserworkflow: delegatedtest-onlyCLIexpectationmigration, sharedGo/TagFormatregressions andexistinginprocessLSPfunctionalpath. No externalframework/newprovider/productionedits. Initialgo test./... found5expectedoldCLIassertionfailures; allotherpackagespass. Alsofixmisleadingstderrwritertestusingremovedcheck. Rootwillintegrate/fullsuite andverifyprod/binaryunchanged beforecheckin.

- Protection complete: migrated CLI old exits/check and misleading stderr failure test; added nine new public-seam test functions (one CLI, six formatter, two existing-harness LSP). Exact tag columns, ragged/repeated keys, outer cleanup/quoted and singleton gaps, idempotence, malformed identity/physical positions, snapshot nil cache, entry cancellation/source cap and unsaved Go edit/apply paths. Root repaired test-only fixture syntax/layout after taking over formatter file; no production changes.
- Targeted CLI/formatter/LSP and final full `go test ./...` passed with Go 1.27.1 CGO0. Independent read-only review closed after binding each batch path to its exact report line. Gofmt/diff checks passed; all 91 original non-test manifest inputs and bin/prettiest8266aca7 remain hash-identical. No rebuild/promotion required.
- Recorded scoped M07-T01/T11 complete and M06-T03 format-only accepted/protected; broader tasks/milestones and all unimplemented languages/tools remain open. No new source batch active. Unrelated .DS_Store retained untouched.

## 2026-11-19 — application review and saved-project diagnostics

User authorized review, repair and implementation until 19:00 Brisbane. The batch uses the M06-T03 public lint operation, report-only companion execution on explicit saved targets and separate candidate delivery. The accepted binary and unrelated working files are retained. Pre-acceptance verification uses builds and static analysis.

## 19 November 2026 review candidate

Verified and promoted the current report-only lint and formatter/LSP candidate to `bin/prettiest`, SHA-256 `f283c3476293df519b5f3426275700ffa84aca7cc68779fd4630abb89b9c82a6`. The earlier package was rebuilt when independent verification found two provider sources had changed after packaging. The final source aggregate, package checksums and executable identity match. The previous accepted executable was archived before promotion. The candidate awaits user acceptance.

For companion integrations, validate actual input membership and provider completion before filtering file-specific findings. Native provider exit codes differ; D19 applies to the overall report. Pin Go printer configuration to the exact gofmt toolchain and preserve the public fallback after modifying tag literal positions. The [application review](../docs/reviews/2026-11-19-application-review.md) and [M06-T03](../docs/milestones/06-release/M06-T03-cli-contract.md) record the evidence and remaining scope.

## 29 November 2026 — expanded resource measurements

Benchmarked original tools and corroborated runtime stages against the linked executables. Preserve peak RSS as the primary decision metric on millisecond workloads. Record resident-buffer GPU timings separately from input upload. See [the tuning study](../docs/research/2026-11-29-performance-tuning.md) for scope, exact inputs and measured alternatives.

## 29 November 2026 — native tuning integration

Cache the bounded output edit for the same Python document generation. Keeping the parse tree alive is unnecessary for a repeated full-format request. Warm formatter heap allocations and fresh-process peak memory are distinct measures. The [integration measurements](../docs/research/2026-11-29-native-tuning-integration.md) show why both belong in a tuning decision.

## 29 November 2026 — VS Code saved-file lint

Keep whole-document formatting selectors separate from saved-file lint commands. Preserve findings from incomplete providers, reconcile duplicate live diagnostics, and carry the trusted workspace folder into companion discovery when a nested folder is opened.

## Terraform editor navigation, 29 November 2026

Terraform module navigation distinguishes the call name in the caller from the output name in a local child module. The native HCL index serves definitions, references and clickable declaration counts. Workspace trust controls disk indexing.

## Terraform F12 targets for module sources and attributes

The user approved opening main.tf, then the alphabetically first indexed Terraform file in a local child module, with VS Code handling Explorer auto-reveal. Resource and data attribute references target their owning declarations. Count one traversal per use. A local module source has its own module-call count, separate from uses of the call name.

## Client-side Terraform over Remote SSH, 30 November 2026

The user approved local execution on the Mac. Adapt the VS Code client to use SSH resource URIs and a bounded private workspace cache, preserving the native Go formatter, navigation and HCL checker. External project tools on remote workspaces are a separate scope.

The user approved definition and description hover on local module argument names. Caller arguments stay outside reference searches and counts. Resource hover uses offline AWS schema metadata and links to the public Registry.

Terraform module completion resolves inputs from the child module. Provider completion uses the existing bundled AWS schema. Resource addresses now inherit variable styling, and object values use member access scopes.

## 30 November 2026 — Project provider schema cache, VS Code 0.0.13

Candidate for user verification. The Darwin ARM64 VSIX is bin/prettiest-local-0.0.13-darwin-arm64.vsix, SHA-256 a3f14b5f17783d9ff834ded0ae6188cd2c52757fa7acaf9c255eca2891e5e1b8. It contains no provider or bundled schema. Trusted Terraform projects use cached local JSON from the workspace Terraform CLI, with automatic refresh on missing cache and changed lockfile or installed provider metadata. Auto-refresh can be disabled. Remote SSH runs the CLI in an integrated terminal on the SSH host and requires VS Code 1.98+ with working shell integration. CWD and output-boundary handling were independently reviewed against VS Code source. Release build, Go vet, JS and shell syntax, archive inspection and isolated VS Code installation passed. Interactive local/SSH behavior and automatic refresh after a real plugin upgrade await user verification. No automated behavioral tests ran before acceptance. See docs/milestones/05-editor-parity/M05-T03-extension-workflows.md.

30 November 2026 — M05-T03 schema retention. Darwin ARM64 VSIX 0.0.14 SHA-256 7b3852e8bfcfdb2c0f944311aede41df90c8a4ded1c5c5727117d368a17cd800. Project schema files share a 512 MiB budget across local and SSH projects. Inactive files expire after 30 days. Cooperating extension windows pin active files. Abandoned temporary exports expire after 24 hours. Source review, release build, syntax checks, isolated installation and installed-byte comparisons passed. Runtime cleanup and multi-window editor acceptance remain pending. Reload all windows with the new extension for cross-window protection.

30 November 2026 — M05-T03 automatic per-provider schema inference. Darwin ARM64 VSIX 0.0.17 SHA-256 344b881ac168c8051fb91b1c8878695f36f20cefd51ccb094c132cec21ef7bf1. Exact locked releases and unanimous caller selections take precedence, otherwise latest compatible available provider in the workspace folder. No root picker. Version-aware caches, background demand exports, local and SSH. Release build, Go vet, syntax checks, independent source review, isolated VS Code installation and installed-source comparisons passed. Live editor verification including Qbuild production/training callers and post-acceptance tests remain open. See M05-T03 verification steps.

30 November 2026 — Terraform editor completions use the versioned core language schema and builtin function signatures from Terraform 1.15.8. Project-specific provider configuration and resource fields continue to come from the schema cache. Local module hover uses the child declaration, with sensitive optional defaults omitted from displayed type details.

M05-T03 — The user confirmed 0.0.18 hover and autocomplete. The confirmation did not identify the editor host.

## 2 December 2026 — incremental editor syntax

The user described the VS Code extension as mostly functional and prioritized completing partial incremental syntax across languages. Keep existing language-specific parser work limits. CSS uses a memory-bounded parser and its pinned scanner supports incremental reuse. Python, TypeScript and Swift editor requests can share clean same-content trees while retaining their existing bounded fresh path for changed text. The M04 task tracks verification and deferred comparative measurements.

## 3 December 2026 — M05-T03 Terraform document symbols

Use the current open buffer for Outline and Go to Symbol in Editor. Resource and data addresses distinguish identically named declarations. This feature has no provider-schema or cross-file indexing dependency. The user prioritized it ahead of CSS selection formatting and subsequently confirmed the 0.0.22 editor feature was working.

## 3 December 2026 — language parity verification

Compare per-method semantics before interpreting latency and memory. M08 records the applicable Terraform-equivalent capabilities per language and uses real upstream editor processes. Verify both unsaved edits and equivalent results before committing. gopls loads the package on first navigation while the current Go provider resolves the open buffer only.

## 2026-12-03 — Editor parity and text utilities

Prioritize feature coverage while measured timings remain acceptable. Track upstream and resource comparisons in M08. Record language-specific formatter and lint requests in M09, with Bash first and SQL dialects evaluated separately. Case conversion is a proposal for an explicitly invoked native Go text operation shared by the CLI and extension. Keep its scope independent of semantic rename and format-on-save.

## 3 December 2026 — Remote completion readiness

Keep the language client responsive while the SSH workspace mirror synchronizes. Use an overlay-only native completion request during that interval and keep document edits and workspace trust changes able to cancel it. Message-level tracing records protocol methods and durations without serializing document or completion payloads.
