# Current handoff
Updated: 2026-11-17.

## Active batch: M06-T03 format CLI migration

User explicitly requested implementation after agreeing D19. Candidate source/artifact complete, awaiting user acceptance. No automated
tests may be added/changed/run until acceptance.
Baseline a219688; branch overnight/2026-11-17. Existing work inspected clean.
Executor finished cmd/prettiest/format.go and main.go; root adapted dependent
performance driver and owns docs/manual/artifact/session records. Independent
source and artifact reviews closed with no mismatches.

Concrete output plan announced: ONE explicit file or stdin preserves formatted
stdout (malformed original bytes), but valid changed output exits1. Multiple
operands or a sole directory use read-only deterministic files.Expand reporting
to stderr, empty stdout. --write alone permits guarded writes and success0.
Invalid/operational2 dominates1 across batches. Remove check routing/help/alias;
no --check/newoutput/config flags. Preserve stdin/exclusions/force/language/safety.
Lint/fix/capabilities/provider/tool installation remain outside this batch.
Root also adapted the dependent performance driver to accept D19 status0/1
while rejecting2/signals; static AST/review passed, no measurement run.

Task docs/milestones/06-release/M06-T03-cli-contract.md.
Guide docs/verification/cli-contract-2026-11-17.md.
Source924f361 committed and separate package produced at
dist/cli-contract-2026-11-17. Independent source review, whole-module build/vet,
manual examples and root checksums/exactpreviewbytecomparison passed.
Independent artifact review verified106sourcehashes,20outer/18payloadchecksums,
19safe matchingarchivefiles, Go1.27.1darwinarm64CGO0 and guide/helper.
Next: user acceptance, then oldCLI expectation migration/focused tests.
Old test expectations require acceptance-phase migration; do not run them now.
No need to re-ask approval for the authorized bounded format implementation.

## Previous pending candidate

M07-T11 Go tag alignment is implemented/source-reviewed/manually checked and
packaged, not yet user accepted/protected. Source5452813 clean package38c4c3b.
Artifact dist/go-tags-2026-11-17/prettiest-darwin-arm64.
Binarya0722b900d3817fbca74a2822576dbc6adc7badcf9008b4c1f48adabbc9d423d.
Archive7f16f7747c4cb7eb2b93b8a248d9f44c2af0aad95e748b94c27ddc87cddbcd46.
Source106filesSHAf935db87080516938ffbe9e425a9adbb2584fbe2f746f1d7bc56d851f601477b.
Previous native-Go package dist/go-format-2026-11-17 and accepted overnight
package dist/overnight-2026-11-17 remain preserved. Do not overwrite them.
Accepted6c616f0 protected by a4fd87c:17tests/5files and full go test passed
BEFORE new Go/tag/CLI source. Broader M03/M04/M06 remain unfinished.

## Product tooling and other work

D18: language-neutral capabilities with developer-friendly public lint name.
D19: no source changes without format --write/lint --fix; report-only exit1
for would-change/findings. Current source migration covers format only.
Tool investigation complete at docs/research/2026-11-17-lint-typecheck-integration.md.
Optional companion distribution/config/project/provider/fix contracts unresolved.
No tools installed/executed/integrated. Native TypeScript internal packages and
GPLv3 golangci embedding tradeoffs documented. NoEmit not a zero-write guarantee.
Other M07 languages need grammar/reference preflight and bounded source plans.

## Working rules

Only root edits .agents. Skills project-workflow/delegated-implementation read.
Protected/env/credentials remain offlimits. Keep tracking local; no external
messages/push/install. Cache /Volumes/Data/cache/prettiest-go-build and tmp
/Volumes/Data/tmp/prettiest-go; GOENV/GOWORKoff, GOTOOLCHAINlocal, CGO0.
Accepted master48d93b9 unchanged. Preserve retained worktrees/checkpoints.

## CLI freeze evidence

Finalpreview bin/prettiest-cli SHA682c11539138f0fab8f2b669f7dd7df09251ef178b2394f0d6687246f16e7568.
Read-only JSON/Go directory:1, stdout0bytes, sourcecomparisonunchanged; explicit
write0 then read-only0. Changed stdin1/unchangedfile0. Malformed identity2 and
mixedinvalidthenchanged2; check/--checkrejected2. Excludedstdinidentity0/force1.
Global/format help explain output/exits. No automatedtests or testfile edits.
Wholemodulebuild/vet/gofmt/diff and driverAST pass. Source review closed incl
lateformathelp and performance-driver status adaptation. JSON table unchanged.

## CLI artifact

Clean source924f361cff7a6386cdcdf78c6896bd81177a0716.
Path dist/cli-contract-2026-11-17/prettiest-darwin-arm64/.
Binary682c11539138f0fab8f2b669f7dd7df09251ef178b2394f0d6687246f16e7568
exactly matches manually exercised preview.
Archive3abbae64329793706e1b8088a4bbcd01cfede08732e75c1b97cb89c42276d617.
Source106files96e272b5f1c33b93d14d468fc18b0d21d70c78aac1dd11fbaa67e85885f7ba21.
Root20checksums passed; oldovernight/nativeGo/tag binaries rehashed unchanged.
