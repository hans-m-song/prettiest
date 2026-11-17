# Current handoff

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
