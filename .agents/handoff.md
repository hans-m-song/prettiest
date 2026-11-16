# Current handoff

Updated: 2026-11-17.

## Current phase

M01 is accepted/protected at48d93b9. User first authorized M02, then explicitly requested unsupervised implementation of M02,M03,M04,M06 until04:00Australia/Brisbane2026-11-17 (=2026-11-16 18:00UTC). We may progress source across slices without waiting for manual acceptance; every candidate remains unaccepted. Existing no-automated-tests gate remains: an async question asks whether to waive that gate, unanswered so far. No new tests were added/modified/run. Build/vet, source review, controlled manual sessions and M06 performance measurements (no correctness assertions) are permitted. Current branch overnight/2026-11-17 preserves accepted master48d93b9. Stop newfeaturework03:45, preserve/commit/stash by04:00 with runnable artifacts and simple per-slice guide. Do not publish/push/install globally.

Canonical decisions live in docs/decisions.md. The latest D07 supersedes native-file recommendations: use built-in defaults adjusted in source, no initial config discovery/merging, style overrides or custom glob engine. M02-T03 is now shared-defaults.md with its ID preserved. D08 combines tolerant parsing with unchanged invalid-input formatting; partial formatting is deferred. Q09 selects RFC8259 diagnostics. Queries/public API guarantees are deferred outside release gates; initial platform is macOS arm64; performance is measured before numerical goals.

## Records

- [Roadmap](../docs/roadmap.md): milestone index and batch gates.
- [Tasks](../docs/milestones/): authoritative per-task scope, status and acceptance criteria.
- [Overview](../docs/overview.md): discussion direction and primary references.
- [Structure](../docs/structure.md): proposed module responsibilities.
- [Decision register](../docs/open-questions.md): selected answers to former open questions and remaining evidence work.
- [Canonical decisions](../docs/decisions.md): authoritative agreed direction and limits.
- [Independent review](../docs/reviews/2026-11-16-roadmap-review.md): R01/R02 findings, dispositions and readiness limits.
- [M00 packet](../docs/milestones/00-contracts/README.md): contracts, parser design, pins, source-batch proposal and new review evidence.
- [Root AGENTS.md](../AGENTS.md): implementation principles and working gates; core source tasks link to this guidance.
- [Final re-review](../docs/reviews/2026-11-16-final-plan-review.md): fresh audit complete, P2 correction independently verified, final snapshots and readiness limits recorded.

## Evidence and limits

M00 is accepted and complete; f18df11 preserves its accepted documentation baseline (historical four-artifact acceptance-record digest df468974). B01 status updates do not replace that historical design acceptance.

B01 source snapshot: B01-0ef91f70, full SHA256 0ef91f704c0da941515c3c4233691490c833d9c939c56609f8b124e06252ef75; method and exact verification steps live in M01-T01. Pinned JSON grammar and Unicode16 classes are local, with notices/provenance. Generated table digest e5122af7bf34cd51f885c9fc042d82987f733842d9ea55c68507132e86a37d2c matches two independent generations. Standalone binaries exist in ignored bin/. Whole-module build/vet, gofmt, tracked diff check and local Markdown path/whitespace checks passed. Manual CLI observations cover nested file/stdin input, duplicate members/fields, exponent-plus, Unicode byte spans, scalar/comments, malformed rejection, unsupported grammar diagnostics, execution away from grammar files and Ctrl-C waiting for stdin. Independent adversarial source review findings were fixed and re-reviewed; see docs/reviews/2026-11-16-b01-source-review.md.

Post-acceptance protection snapshot B01-protected-cf08816f: SHA256 cf08816f068992e3d180eca217fdcdeb697f33e989a43c3b13df6743955ff2f3 over the same source paths now including three test files (29 files total). Original 26-file implementation digest remains unchanged when excluding *_test.go. Eight focused tests protect generation/unsupported features, source/tree/span/immutability, Unicode/extras, CLI stdin/file/text/JSON and malformed rejection. go test ./..., go vet ./... and gofmt checks pass. No production code/output changed during protection.

At the B02 checkpoint, no upstream binary comparison or performance measurements had occurred. B01 was valid-input inspection with explicit scope deltas: canonical LR1, narrow deterministic repeat grouping, global contextual DFA and full-source root/containing-node extras. B02 added accepted/protected recovery. B03 completion/baseline below supersedes those historical evidence limits.

B02 identity: SHA256 c26ea80c436390bd82b67318b69103304fa5c3a3d73738b70243b974e6d40bf6 over35source/provenance files using the task's path+NUL+contents+NUL method. Generated v2 table digest e328ffbe3497262a4161589df39bcd0922df803abaef48b8988fe9efe53eec1d matches two fresh generations. Ordinary parse/lex data is unchanged after version/recovery-metadata normalization. Graph recovery, source-preserving ERROR/MISSING views, diagnostics/status2, complete/statistics JSON and invalidUTF8 base64 fallback are implemented. Independent runtime/tree and compiler review findings were fixed and closed. Whole-module build/vet, gofmt and diff whitespace checks passed; manual examples cover validnested/Unicode, missing brackets, missing/extra separators, nested damage, unfinished strings/comments, malformed UTF8 and depth exhaustion. Exact commands/observed ranges/limits live in M01-T02; review record is docs/reviews/2026-11-16-b02-source-review.md.

B02 protection snapshot: SHA256 6702c4ef599cb68a321b46e7714de3027b59854370e6f6c380524c27e5a42b95 over37files. Added nine focused tests in internal/parse/recovery_test.go, internal/generate/recovery_test.go and cmd/prettiest/main_test.go; updated old malformed-CLI expectation after acceptance. go test ./..., targeted parser checks, go vet ./..., gofmt and diff checks pass. Production/provenance hashes remain unchanged from acceptance; only tests/docs changed during protection. A narrower-than-accepted unfinished-string test expectation was corrected; no production defect was found. Tests do not establish mid-parse cancellation or full upstream equivalence.

## Next action

B03 implementation checklist:

- [x] Shared work budget, parser work metadata, RFC8259 validator and fixed-policy engine.
- [x] Document renderer and pinned width data; assigned build/static checks passed.
- [x] File helpers implemented; assigned build/static checks passed.
- [x] Finish JSON printer and integrate CLI.
- [x] Independent adversarial source review, corrections, whole-module build/static checks.
- [x] Controlled CLI walkthrough, task evidence and identifiable candidate for user verification.
- [x] User acceptance of B03-16548355 (2026-11-17).
- [x] Focused protection and initial performance baseline.
- [x] Accepted/protected B03 scope finalized for local check-in; Git history supplies its identity.

B03 candidate: 64-file source/provenance SHA256 16548355982adc10c958061127131e7853040a0b145192c934d0c2ae22bf0ff4, based on bef237b. Binary bin/prettiest SHA256 489f52f891056cdb41214ab555651d2c61880504b002095966cb8ad3188ec1dd. Exact snapshot method, reproducible manual verification, observed examples and limits live in M01-T03; per-file manifest and controlled fixtures are in /Volumes/Data/tmp/prettiest-b03/. No existing test file changed.

Main integrated engine/validator/CLI with completed printer, renderer/width and file helpers. Both independent source reviewers closed the substantiated findings; record docs/reviews/2026-11-16-b03-source-review.md. Whole-module build/vet, standalone build, gofmt, tracked/source whitespace and local Markdown links passed. Manual observations cover normal layout, lexical number/string preservation, Unicode width, invalid identity output/status2, no invalid writes, check/write/idempotence/mode, exclusions including relative cwd, force, symlink refusal, mixed batches, failed temp creation, Ctrl-C waiting on stdin and existing depth limit. Source review and manual observations are not user acceptance or broad equivalence evidence.

B03 protection snapshot:69files, SHA2565ac0dd500851cc929a7cd4290ca0fe01b0e2c1038df059e9c141e8549ee9ad60, using the accepted path+NUL+contents+NUL method. Added26focused tests across4newfiles plus1benchmark file. go test ./..., go vet ./..., go build ./..., standalone build, gofmt and whitespace checks passed. All64accepted files remain hash-identical; no production changes. Initial test expectations/fixture mistakes were corrected to accepted behavior. Workers finished; only main edits session records.

Initial baseline is in docs/milestones/01-json-cli/baseline-2026-11-17.md and .json with reproduction scripts. On Apple M4/24GiB/macOS27.0.1, Go1.27.1 and Node24.19.0, released Prettier3.10.1 was integrity-pinned in scratch, without npm install or config. Four output fixtures match byte-for-byte. Fresh CLI walltime/RSS favored Prettiest (tiny3.33ms/5.80MiB vs45.61ms/62.36MiB); warm larger-fixture engine calls were slower than Prettier (records16.82ms vs8.98ms). Record allocation volume46MB/op is a future profiling target. No broad conformance/speedup or edit-latency claim; no tuning performed. Released artifact gitHead differs from design sourcepin, explicitly recorded. Mac time -l required approved metric access outside sandbox.

Overnight checklist/current frontier:
- [x] B04/M02 LSP implementation, build/vet, independent source review and manual stdio workflows.
- [x] M03 frontend: exact pinned TS grammar/scanner references, extended IR, complete -check report229rules/10externals/13strict blocker groups. Runtime TypeScript remains unsupported.
- [x] M03 compiler: opt-in CompileExtended/-extended staticinteger PREC/LEFT/RIGHT with private per-step metadata; source-reviewed. Strict JSON tables remain byte-identical e328ffbe…ec1d.
- [x] M04 partial: actual JSONsuffix object/array/string parser-work reuse, clone/remap, recovery fallback, CLI --previous/--incremental/--summary and LSP FormatSnapshot cacheintegration. Source/integrationreviewclosed.
- [x] M06 packager source/preliminaryartifact; four reviewfindings fixed/closed.
- [ ] M06 JSON/LSP performance measurement tool/report and final package source/guide freeze.
- [ ] Candidate checkpoint(s), final source/artifact hashes, simple per-slice guide complete.
- [ ] Deadline04:00 cutoff; preserve unfinished source and report exact incomplete milestones.

Main owns allintegration/docs/sessionrecords. Worker m06_measure owns scripts/measure-candidate.py (performance-only, no testgoldens). Other workers finished, source reviewed. Packaging script scripts/package-candidate.py now mainowned; forceGo config/defaults to avoid unmanifested overlays/workspaces/persisted settings, rejectsymlinks/nonregular source, retainreplacedpackagebackup, /dist ignored.

M04 API parse.Reparse(ctx,language,previous,*Result,newSource) actually signature previous *Result then source string. Previousnilcapturesmetadata; ordinary Parse/Recover stillfresh. JSONFormat2 pointer-identical immutabletables only; visibleobject/array/string nonroot caches; entirecandidate-to-EOF suffix identical, LR entry/skippedmatch. Realgraphpush skipsdescendantlex/reductions; clonedstorage notsharing. Newrecovery/namedextras abortfresh withcumulative32mwork. Descendantcachecoarsens onreusedroots, unchangedtextfreshparses. LSP boundsownedparsecaches32MiBsource/250knodes plusoneactiveold snapshot, generations checkedbeforepublish, clearonclose/quarantine/reopen.

M04 controlled evidence:49bytecase2subtrees33bytes reused,lexer39vs133,dispatch23vs66. Multiline25bytecase1subtree18bytes,lexer17vs78,dispatch14vs45. Fresh/reused source/root/nodes/complete/diagnostics hash53c2c3f50ef59b5bf5c286c106f64c58afb996cbaac788d057f300f8a771d6ee. Comma/comment fallbacks0reuse. CLI fixture/dumps in /Volumes/Data/tmp/prettiest-m04/. No broad automatedequivalence or oldsnapshot runtimeproof; immutablecopies source-reviewed.

M02 manualclient docs/verification/lsp-session.py now usesbasicInteractiveConsole (no automatic Python historyhook). Session provedinitialize UTF16capabilities, fixedpolicy/taboptionsignored, unsavedJSON output, sequentialemoji edits, CRLF endpoint3:0, malformedunicodeescape diagnostic5:6(no sessiondeath), quarantine/fullresync, exclusions, close/reopenv1, clientcancel-32800, stale[] then latestoutput, shutdownnull/exit0. Source reviewclosed P1diagnosticbyteendpoint andP2metadataretention; mappingbudget128MiB/256diags. Singleowner/oneformatterworker withboundedreader/writer.

Taskfiles own detailedstates. Masterguide docs/verification/overnight-2026-11-17.md currentlyM02/M03steps; M04/M06sections mustbefinalized. README labelscandidatefeatures. M03/M04/M06 remain incomplete overall; no fake reducedTSgrammar, externalruntime or tokenformatter. QueryDSL/VSCode/config remain deferred. Next: finishcandidatecheckpoint and package/measurement; continue genuine M03prerequisites only with bounded review and clear partialstates untilfeaturefreeze.

Source cache/temp roots: /Volumes/Data/cache/prettiest-go-build and /Volumes/Data/tmp/prettiest-go; CGO_ENABLED=0 for standalone builds. Use direct CommandLineTools Git for state checks. B02 manual fixtures, generated repeats and per-file source hashes are in /Volumes/Data/tmp/prettiest-b02/. Pinned upstream B02 reference sources are in /Volumes/Data/tmp/prettiest-b02-upstream/; these are reference files, not application dependencies. Earlier unaccepted draft checkpoints in /Volumes/Data/tmp/ are superseded by the graph candidate. Runtime source pin remains3fb7be49145acfb07e33b61ed5689e2b6771b2e9.

Only the main agent updates this handoff and log.

## Latest checkpoint update

06a3325 and its checksum-verified standalone package now exist; paths and SHA are in log. Alias source slice and measurement driver independently reviewed; no substantiated findings remain. Root is committing this next candidate, then executor resumes compiler-only named/symbol precedence. Preserve strict JSON tables. Full TS remains incomplete. Measurement run must target an immutable packaged binary. No automated-test gate waiver received.
