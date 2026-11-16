# Current handoff

Updated: 2026-11-17.

## Current phase

B01 (M01-T01) is accepted/protected and committed as be264ff on 2026-11-16. B02 was accepted with "Seems okay to me", protected and committed as bef237b. User then authorized B03/M01-T03 with "Go ahead". User accepted B03-16548355 on 2026-11-17 with "lgtm". Its exact64file source digest was reverified before protection edits; focused protection and the initial baseline are complete. This checkpoint includes the accepted/protected B03 scope for local check-in under the accepted-slice workflow; Git history supplies the final identity. M01 is complete. No viewer/adapter/tooling was requested or added. Installed Go is 1.27.1 darwin/arm64; no external Go modules are required. Preserve the pre-existing LICENSE.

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

Next action: after checking in this checkpoint, verify clean Git state and report M01 complete. M02 LSP stdio is next, requiring separate source authorization. Do not start M02 from B03 acceptance alone. Built-in defaults/exclusions and no-viewer/no-config decisions remain. Unicode17 Mn/Me freeze/provenance remain in third_party/width/README.md.

Source cache/temp roots: /Volumes/Data/cache/prettiest-go-build and /Volumes/Data/tmp/prettiest-go; CGO_ENABLED=0 for standalone builds. Use direct CommandLineTools Git for state checks. B02 manual fixtures, generated repeats and per-file source hashes are in /Volumes/Data/tmp/prettiest-b02/. Pinned upstream B02 reference sources are in /Volumes/Data/tmp/prettiest-b02-upstream/; these are reference files, not application dependencies. Earlier unaccepted draft checkpoints in /Volumes/Data/tmp/ are superseded by the graph candidate. Runtime source pin remains3fb7be49145acfb07e33b61ed5689e2b6771b2e9.

Only the main agent updates this handoff and log.
