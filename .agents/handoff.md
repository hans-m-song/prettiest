# Current handoff

Updated: 2026-11-16.

## Current phase

B01 (M01-T01) is accepted and protected on 2026-11-16, following accepted M00 and documentation commit f18df11. User accepted the observed output conditional on main-agent confirmation, which fresh inspection supplied. Focused generator/parser/CLI tests now pass. No viewer/adapter/tooling was requested or added. All changes remain uncommitted. B02 recovery/B03 formatting remain later gated batches. Installed Go is 1.27.1 darwin/arm64; no external Go modules are required. Preserve the pre-existing LICENSE.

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

No upstream binary comparison or performance measurements occurred. This remains valid-input inspection, with explicit scope deltas: canonical LR1, narrow deterministic repeat grouping, global contextual DFA, full-source root/containing-node extras, no recovery or formatter. M01 is not complete.

## Next action

B01 is complete. B02 recovery may be prepared for separate source approval; do not start it from B01 acceptance alone. Keep the no-viewer decision. Source cache/temp roots: /Volumes/Data/cache/prettiest-go-build and /Volumes/Data/tmp/prettiest-go; CGO_ENABLED=0 for standalone builds. Use direct CommandLineTools Git for state checks. Manual artifacts are in /Volumes/Data/tmp/prettiest-b01/; its source.sha256 predates protection tests. Current task records define both snapshot digests.

Only the main agent updates this handoff and log.
