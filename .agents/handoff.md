# Current handoff

## 3 December 2026 — Remote SSH completion startup

0.0.26 separates Terraform completion from SSH mirror readiness. Open-buffer requests are marked incomplete and do not read the partially populated mirror. The next completion after publication uses the workspace and available provider schemas. Use Prettiest: Show Output and the prettiest.trace.server messages setting to identify startup, indexing and request latency. The delay was reproduced using a held mirror; a live SSH session remains the user verification step.

## December 3 cross-language editor candidate

The M08 capability table records the verified, mostly same-file editor coverage across eleven additional Outline modes. The 0.0.25 darwin-arm64 VSIX was exercised in an isolated VS Code profile. Compare Go/Python with `scripts/compare-language-navigation.py` and run packaged smoke checks with `scripts/verify-vscode-navigation.cjs`. Keep cross-file imports, type/member inference, JSON Schema instance editing, Remote SSH verification and per-language upstream comparisons open. M09 records ten requested lint/format language entries and an optional Go case-conversion command. Neither backlog item is shipped. The user prioritized feature coverage over optimization and requested visible progress reports during long runs.

## 3 December 2026 — cross-language LSP sprint

M08 tracks language-specific parity and upstream measurements. M09 carries unfinished work from the closed baseline milestones. The user authorized independent unit/protocol testing, benchmarks, adversarial review and commits between verified slices. Go document symbols (354d658), same-file definitions (f52aef8, regression 78a6e89), same-file references (3f1f926) and JSON document symbols (c0a9960) are committed. An isolated VS Code window exercised those features with an untitled buffer and the built-in JSON language provider disabled. Commit 1464793 closes the npm outline size gap. All six document/response-shape comparisons matched in the final VSIX. The flat npm edit measured 74.65 ms versus 37.27 ms; large JSON RSS and edit overhead remain open. Next Go scope is package-aware definitions and references, followed by hover, completion, semantic tokens and accurate reference-count lenses. Other language rows remain open in M08. The 0.0.23 macOS ARM64 VSIX was installed and verified in an isolated VS Code profile. The full normal Go suite and vet passed. A pre-existing range-format test timed out under the race detector on both the baseline and candidate. See the M08 verification links. The existing dirty work predates this sprint.


Updated: 2026-11-17.

## Completed phase: accepted CLI and Go formatter protection

The user accepted the current verified `./bin/prettiest` with "looks good".
Accepted runtime source: `547609ae5f951794dd599553206539125ae8ef17`.
Binary SHA-256:
`8266aca738b2507f23bcb96667fb234b7f69a044045727a6749631c722a55bc0`.

- M07-T01: scoped native Go complete-file formatting accepted and protected.
- M07-T11: positional tag columns and both boundary-space corrections accepted
  and protected.
- M06-T03: format-only CLI migration accepted and protected. The whole task
  remains partial; lint/fix/capability-discovery source is not approved.

This does not complete the broader M03/M04/M06/M07 milestones, Go CST or
incremental parsing, other languages, lint providers or full LSP parity.
Task files own status; see `docs/verification/acceptance-2026-11-17.md`.

## Completed checklist and evidence

- [x] Migrated obsolete CLI expectations for changed exit 1 and removed check.
- [x] Added nine test functions: one CLI, six formatter, two LSP; existing
  in-process seams only. Exact outputs and idempotence, malformed preservation/
  physical positions, nil Go cache, cancellation/source cap, batches and writes.
- [x] Targeted CLI, formatter and LSP packages passed with Go 1.27.1, CGO disabled.
- [x] Full `go test ./...` passed after integration.
- [x] Independent read-only review closed with no remaining substantiated
  findings. Tightened each CLI path's exact report assertion.
- [x] Gofmt and diff whitespace checks passed.
- [x] All 91 original non-test manifest inputs and accepted binary hash unchanged.
  No production defects, production edits, rebuild or binary promotion.
- [x] Reconciled acceptance, scoped task status, roadmap and README.

The first baseline run had five stale CLI failures; these were test-contract
migrations, not production fixes. Root took over the new formatter test file
after fixture syntax/expected indentation needed repair. All expectations remain
hardcoded; none are generated from the formatter under test.

## Next work

No new source batch is active. Remaining language work is tracked under M07;
the proposed next language is TOML, subject to its shared compiler/runtime
preflight and a bounded approved plan. Lint/type-check integration has its own
research and unresolved provider/project/lifecycle contracts in M06-T03.
Do not start either path merely because this protection checkpoint is complete.

Future source batches use build/static checks before user verification, then
focused automated tests after explicit acceptance. A behavior-changing defect
fix reopens acceptance for its affected task.

## Preserved artifacts

Current package: `bin/prettiest-darwin-arm64/`; manifest source is clean
`547609a`, 106 files. Original artifact identities and retained R1/R2/R3 backups
are recorded in M07-T11. Do not repackage solely for test/documentation changes.
Retained clean source checkout:
`/Volumes/Data/tmp/prettiest-r3-delivery-547609a`.
All older dist packages and bin archives remain preserved.
Unrelated root `.DS_Store` remains untracked and untouched.

## Execution conventions

Branch: `overnight/2026-11-17`. Only root edits this handoff and log.
Project-workflow/delegated-implementation skills were read for this phase.
No protected/env/credential reads, external messages, pushes or installs.
Go commands use:
`env -u GOROOT GOENV=off GOWORK=off GOTOOLCHAIN=local GOFLAGS= GOEXPERIMENT= GOCACHEPROG= CGO_ENABLED=0 GOCACHE=/Volumes/Data/cache/prettiest-go-build GOTMPDIR=/Volumes/Data/tmp/prettiest-go`.
All future verified build outputs go under `./bin`; preserve previous executables
before promotion. A successful check is not new user acceptance.
