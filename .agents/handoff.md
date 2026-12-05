# Current handoff

## 3 December 2026 — Remote SSH completion startup

0.0.26 separates Terraform completion from SSH mirror readiness. Open-buffer requests are marked incomplete and do not read the partially populated mirror. The next completion after publication uses the workspace and available provider schemas. Use Prettiest: Show Output and the prettiest.trace.server messages setting to identify startup, indexing and request latency. The delay was reproduced using a held mirror; a live SSH session remains the user verification step.

## December 3 cross-language editor candidate

The M08 capability table records the verified, mostly same-file editor coverage across eleven additional Outline modes. The 0.0.25 darwin-arm64 VSIX was exercised in an isolated VS Code profile. Compare Go/Python with `scripts/compare-language-navigation.py` and run packaged smoke checks with `scripts/verify-vscode-navigation.cjs`. Keep cross-file imports, type/member inference, JSON Schema instance editing, Remote SSH verification and per-language upstream comparisons open. M09 records ten requested lint/format language entries and an optional Go case-conversion command. Neither backlog item is shipped. The user prioritized feature coverage over optimization and requested visible progress reports during long runs.

## 3 December 2026 — cross-language LSP sprint

M08 tracks language-specific parity and upstream measurements. M09 carries unfinished work from the closed baseline milestones. The user authorized independent unit/protocol testing, benchmarks, adversarial review and commits between verified slices. Go document symbols (354d658), same-file definitions (f52aef8, regression 78a6e89), same-file references (3f1f926) and JSON document symbols (c0a9960) are committed. An isolated VS Code window exercised those features with an untitled buffer and the built-in JSON language provider disabled. Commit 1464793 closes the npm outline size gap. All six document/response-shape comparisons matched in the final VSIX. The flat npm edit measured 74.65 ms versus 37.27 ms; large JSON RSS and edit overhead remain open. Next Go scope is package-aware definitions and references, followed by hover, completion, semantic tokens and accurate reference-count lenses. Other language rows remain open in M08. The 0.0.23 macOS ARM64 VSIX was installed and verified in an isolated VS Code profile. The full normal Go suite and vet passed. A pre-existing range-format test timed out under the race detector on both the baseline and candidate. See the M08 verification links. The existing dirty work predates this sprint.


## 3 December 2026 — Terraform Outline (M05-T03)

The user approved a current-document Outline and symbol picker for native Terraform source and assigned CSS low priority. The macOS ARM64 0.0.22 preview and the verification checklist are tracked in [M05-T03](../docs/milestones/05-editor-parity/M05-T03-extension-workflows.md). The user confirmed the 0.0.22 editor feature was working. Their editor environment was unspecified. Explicit Remote SSH verification remains open.

## 2 December 2026 — M04 cross-language preview

- [x] Updated the roadmap and extension status. The extension is largely functional. Terraform provider type-label completion introduced in 0.0.20 still awaits editor verification.
- [x] Preserved parser work limits and scoped native snapshot reuse to eligible documents. CSS is the first non-JSON editor path targeting changed-tree reuse.
- [ ] Verify the preview in the editor, then add fresh/incremental differential, cache lifecycle and cancellation tests after acceptance. The current [M04 task](../docs/milestones/04-incremental-syntax/M04-T01-incremental-parsing.md) owns evidence and review steps.

Updated: 2026-11-19.

## Current candidate awaiting user verification, 19 November 2026

The user authorized the application review, fixes, continued implementation and lint tooling through 19:00 AEST. The candidate was delivered before that cutoff from the working copy based on `3caf336`. Implementation and independent artifact review are complete. No automated tests were added, edited or executed for this batch.

- [x] Reviewed CLI/files, compiler/parser/formatter, LSP, packaging and measurement. Repaired unsafe and stale file handling, error propagation, Go double printing, JSON recovery allocations, LSP request reuse and diagnostic mappings.
- [x] Implemented report-only M06-T03 saved-project linting for JSON, Go, JavaScript and TypeScript, and capability discovery. Exercised the actual four companion tools.
- [x] Passed the module build, go vet, default uncapped golangci-lint, ESLint, tsgo, Ruff and additional source/artifact checks. See [the review](../docs/reviews/2026-11-19-application-review.md) for scope and optional lint findings.
- [x] Rebuilt after two last provider edits, then independently matched all 119 source inputs, 20 outer checksums, 18 payload checksums and 19 regular archive members. Promoted those exact verified bytes to `bin/prettiest`.
- [ ] User verification of this batch. After acceptance, add focused coverage for file safety, JSON validation/caps, LSP reuse/cancellation, pinned Go printing and saved-project diagnostics.

**Current executable:** `bin/prettiest` SHA-256 `f283c3476293df519b5f3426275700ffa84aca7cc68779fd4630abb89b9c82a6`.
**Package:** `bin/review-2026-11-19/prettiest-darwin-arm64/`. The [M06-T03 record](../docs/milestones/06-release/M06-T03-cli-contract.md) owns artifact identity and the [guide](../docs/verification/lint-2026-11-19.md) owns manual checks.
**Previously accepted:** `bin/archive/prettiest-before-review-8266aca738b2507f23bcb96667fb234b7f69a044045727a6749631c722a55bc0`. Its verified checksum equals the suffix. The untracked methodology note and Finder metadata predate this batch and were preserved.
**Open:** lint fixes, external checkers on unsaved editor buffers and native TypeScript formatting. No new candidate performance benchmark or full editor acceptance run was made.

## Previously accepted phase: CLI and Go formatter protection

On 17 November 2026, the user accepted the then-current `./bin/prettiest` with "looks good".
Accepted runtime source: `547609ae5f951794dd599553206539125ae8ef17`.
Binary SHA-256:
`8266aca738b2507f23bcb96667fb234b7f69a044045727a6749631c722a55bc0`.

- M07-T01: scoped native Go complete-file formatting accepted and protected.
- M07-T11: positional tag columns and both boundary-space corrections accepted
  and protected.
- M06-T03: format-only CLI migration accepted and protected. The whole task
  was partial at this checkpoint. The 19 November candidate delivers reporting and discovery.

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

## Previous checkpoint (2026-11-17)

At the close of this previous checkpoint no new source batch was active. Remaining language work is tracked under M07;
the proposed next language is TOML, subject to its shared compiler/runtime
preflight and a bounded approved plan. Lint/type-check integration has its own
research and unresolved provider/project/lifecycle contracts in M06-T03.
Do not start either path merely because this protection checkpoint is complete.

Future source batches use build/static checks before user verification, then
focused automated tests after explicit acceptance. A behavior-changing defect
fix reopens acceptance for its affected task.

## Preserved artifacts

Previously accepted package: `bin/prettiest-darwin-arm64/`; manifest source is clean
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

## 29 November 2026 — worker, SIMD, Metal and lint performance investigation

- [x] Swept file concurrency on matched Go and Python projects, including a 265-file changed-source comparison.
- [x] Timed native Python and Terraform lint against original tools, including 317 untouched Python files and Terraform modules through 1,024 files.
- [x] Compared ten ARM64 scanner variants, profiled the complete JSON stream formatter and measured two Metal kernels on an M4.
- [x] Inspected the three benchmark executables with REA and measured native grammar, parser and lint stages.
- [ ] Production tuning remains a separate decision. All new candidate code in this investigation is research-only.

The reproducible measurements, caveats, code and binary identities are in [the tuning study](../docs/research/2026-11-29-performance-tuning.md). Three workers crossed the 2× elapsed threshold for the measured 868-file Go project using less than half of gofmt's peak resident memory. Python parsing and Swift first-use grammar loading remain the largest measured opportunities. This study did not change the product binary.

## 29 November 2026 — native tuning integration candidate

- [x] Integrated and measured Python formatter traversal and bounded editor result reuse.
- [x] Implemented opt-in ordered Go file checks with bounded parallelism.
- [ ] Swift loader integration depends on a compatible GoTreeSitter loader change.
- [ ] User verification and post-acceptance protection.

See the [candidate report](../docs/research/2026-11-29-native-tuning-integration.md) for comparison scope, reproducible measurements and remaining upstream gaps.

## 29 November 2026 — VS Code 0.0.3 saved-file lint

The approved local extension batch covers language-aware formatting, live diagnostics and an explicit saved-file lint command. The workspace folder bounds companion discovery. Current scope, verification steps and acceptance status are in [M05-T03](../docs/milestones/05-editor-parity/M05-T03-extension-workflows.md). Interactive editor acceptance and its focused tests are pending.

## Terraform editor navigation, 29 November 2026

Darwin ARM64 VSIX 0.0.5 is the local Terraform navigation candidate. The user confirmed standalone highlighting. F12 on a local, variable, module call and local child output, reference counts and unsaved edits were exercised over the installed server stdio connection. Verify clickable counts and editor navigation in VS Code. Add focused tests after acceptance.

## Terraform navigation candidate 0.0.6, 29 November 2026

- [x] Implemented module source file selection, resource/data attribute navigation, and clickable reference counts.
- [x] Release-tag build, vet, syntax checks, independent source review and isolated VSIX installation. VSIX SHA-256 ad0595bafdccc4076d10e9dd098ec388be4e5295a4da3a1e5a793685486e70b1.
- [ ] Editor acceptance for F12 and clickable counts, followed by focused regression tests. See M05-T03 for verification steps.

## 30 November 2026 — Remote SSH Terraform candidate

The Darwin ARM64 VSIX has SHA-256 `9dc60f961232bb8a49f7745558c7734de26499982617771abb323785c35a9e54`. The release build, Go vet, JavaScript syntax checks and isolated VS Code installation passed. The installed extension entry point, mirror and lint sources matched the checkout. Live Remote SSH verification remains pending. See M05-T03 for verification steps. Watcher exclusions can leave unopened files stale until a window reload.

## 30 November 2026 — Terraform hover and local module arguments

The 0.0.11 Darwin ARM64 VSIX has SHA-256 a936c5b909d866778de203675933767523c5abb097886e2776f9099cf6634096. Release build, Go vet, source checks and isolated VS Code installation passed. Editor acceptance is pending for local and Remote SSH hover, persistent address coloring and F12 on local module arguments. Module arguments are definition targets only.

## 30 November 2026 — Terraform completion 0.0.12

The Darwin ARM64 VSIX has SHA-256 38d547cb1ba236091841c0ccfff908e849b354b14241dda66703203022ab4bdb. The release build, Go vet, JavaScript syntax checks and isolated VS Code installation passed. The installed grammar and client match the checkout. Editor verification is pending locally and over Remote SSH. Ctrl+Space below a local module source is the primary acceptance check. Project-specific provider exports are a proposed future schema source.

## 30 November 2026 — Project provider schema cache, VS Code 0.0.13

Candidate for user verification. The Darwin ARM64 VSIX is bin/prettiest-local-0.0.13-darwin-arm64.vsix, SHA-256 a3f14b5f17783d9ff834ded0ae6188cd2c52757fa7acaf9c255eca2891e5e1b8. It contains no provider or bundled schema. Trusted Terraform projects use cached local JSON from the workspace Terraform CLI, with automatic refresh on missing cache and changed lockfile or installed provider metadata. Auto-refresh can be disabled. Remote SSH runs the CLI in an integrated terminal on the SSH host and requires VS Code 1.98+ with working shell integration. CWD and output-boundary handling were independently reviewed against VS Code source. Release build, Go vet, JS and shell syntax, archive inspection and isolated VS Code installation passed. Interactive local/SSH behavior and automatic refresh after a real plugin upgrade await user verification. No automated behavioral tests ran before acceptance. See docs/milestones/05-editor-parity/M05-T03-extension-workflows.md.

30 November 2026 — M05-T03 schema retention. Darwin ARM64 VSIX 0.0.14 SHA-256 7b3852e8bfcfdb2c0f944311aede41df90c8a4ded1c5c5727117d368a17cd800. Project schema files share a 512 MiB budget across local and SSH projects. Inactive files expire after 30 days. Cooperating extension windows pin active files. Abandoned temporary exports expire after 24 hours. Source review, release build, syntax checks, isolated installation and installed-byte comparisons passed. Runtime cleanup and multi-window editor acceptance remain pending. Reload all windows with the new extension for cross-window protection.

30 November 2026 — M05-T03 automatic per-provider schema inference. Darwin ARM64 VSIX 0.0.17 SHA-256 344b881ac168c8051fb91b1c8878695f36f20cefd51ccb094c132cec21ef7bf1. Exact locked releases and unanimous caller selections take precedence, otherwise latest compatible available provider in the workspace folder. No root picker. Version-aware caches, background demand exports, local and SSH. Release build, Go vet, syntax checks, independent source review, isolated VS Code installation and installed-source comparisons passed. Live editor verification including Qbuild production/training callers and post-acceptance tests remain open. See M05-T03 verification steps.

30 November 2026 — M05-T03 0.0.18 expands local module-input hover and native Terraform block, expression and type completions. The milestone document records editor verification steps for the supplied screenshots. The user confirmed the hover and autocomplete batch works. The editor environment was unspecified. See M05-T03 for regression coverage. Remote SSH verification of this batch remains open.
