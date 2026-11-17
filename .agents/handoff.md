# Current handoff
Updated: 2026-11-17.

## Current outcome and phase

M07-T11 struct-tag alignment is implemented, independently source-reviewed and
manually checked and packaged; delivery is ready for user verification. User explicitly
approved the AST-before-native-print approach. Enhanced Go user acceptance and
focused Go tests remain pending. No automated tests run or changed in this batch.

User also requested golangci-lint and tsgo integration investigation, clarified
as product checks for users' projects, investigate first. The source assessment
is complete at docs/research/2026-11-17-lint-typecheck-integration.md.
No tools installed/executed/integrated. D18 now requires language-neutral CLI
operations corresponding to LSP capabilities. The earlier lint/typecheck command
proposal is superseded by one diagnostics capability with different providers.
The user subsequently approved lint as its public CLI name (D18).
Optional companions for saved explicit roots remain proposed.
Single-binary exceptions, versions/config/discovery/diagnostic/process contracts
need agreement. Unsaved LSP and autofixes are deferred proposals.

## Tag source and evidence

Baseline e774e1f; production changes only internal/format/go.go and go_tags.go.
Collect struct nodes in existing guarded walk; cache physical field/tag/comment
endpoints before mutations; align eligible ordered unique raw ASCII entries;
preflight rebuilt tags <=128 MiB before allocation. No added Go parse or output
rewrite pass. Standard printer continues handling surrounding file.
Eligibility and boundaries are conservative and documented in M07-T11.
Native parser/formatter noninterruptibility and intermediate-memory caveats stay.

Whole-module Go1.27.1 build/vet, gofmt, diff checks passed. Independent source/doc
review closed key grammar, inline/multiline stability, named fields and CR-safe
comment endpoint findings. Root controlled manual CLI/LSP examples passed:
requested columns, repeated-output equality, check/write/check, boundaries/
escapes/nesting/punctuation/zero gaps/inline structs/grouped imports, malformed
identity with physical //line diagnostics, unsaved edit/shutdown0.
Preview bin/prettiest-go-tags SHA
a0722b900d3817fbca74a2822576dbc6adc7badcf9008b4c1f48adabbc9d423d.
JSON generated table e328ffbe3497262a4161589df39bcd0922df803abaef48b8988fe9efe53eec1d unchanged.
Task: docs/milestones/07-language-support/M07-T11-go-tag-alignment.md.
Guide: docs/verification/go-tags-2026-11-17.md.

## Next actions

1. Await enhanced Go acceptance using docs/verification/go-tags-2026-11-17.md
   before adding/running focused Go tests.
2. Product-tool investigation and D18 capability-oriented contract are delivered;
   do not implement diagnostics/provider integration without a bounded source plan. Cache/build-info writes need
   explicit policy; noEmit alone does not establish a zero-write process.
3. Other M07 languages remain proposed and require grammar/reference preflight.

## Retained accepted and candidate work

Accepted overnight source6c616f0 protected by a4fd87c (17 tests in5files);
full go test ./... passed BEFORE Go source changes. Scoped M02 accepted/protected;
unfinished M03/M04/M06 parent work remains open.
Earlier Go source f443e41 / clean package185863c remains preserved at
dist/go-format-2026-11-17/prettiest-darwin-arm64. Original accepted overnight
package remains at dist/overnight-2026-11-17/prettiest-darwin-arm64.
Do not overwrite/remove retained packages/checkpoints/worktrees.

## Working rules

Only root edits .agents. Project-workflow/delegated-implementation/research read.
Protected/env/credential paths remain offlimits. Keep tracking local.
Source phase build/static/manual only. All worker/reviewer assignments done.
Go cache /Volumes/Data/cache/prettiest-go-build; tmp /Volumes/Data/tmp/prettiest-go.
GOENV/GOWORK off, GOTOOLCHAIN local, CGO0.
Branch overnight/2026-11-17; accepted master48d93b9 unchanged.
No push/external messages/install authorized.

## Final tag artifact

Source54528135ae9490e0e1b95a7a09bd68fdcf39e7ed; clean package38c4c3b1b4517df23b31854841c16d5a9712061f.
Path dist/go-tags-2026-11-17/prettiest-darwin-arm64/. Binary matches manually
verified preview SHAa0722b900d3817fbca74a2822576dbc6adc7badcf9008b4c1f48adabbc9d423d.
Archive7f16f7747c4cb7eb2b93b8a248d9f44c2af0aad95e748b94c27ddc87cddbcd46.
Source106filesSHAf935db87080516938ffbe9e425a9adbb2584fbe2f746f1d7bc56d851f601477b.
Root checksum/byte comparison and independent static package review passed
(20outer/18payloadchecksums, source/toolchain/guide/helper/archive identity).
Earlier accepted and Go candidate binary hashes rechecked unchanged.

## CLI direction update

D18 records the user requirement: capability-oriented language-neutral CLI.
Contracts/research/roadmap now map proposed lint FILE/workspace to LSP
document/workspace diagnostics. The public name is lint; diagnostics remains
the internal/LSP capability name. Languages/context select providers. Current
LSP pushes syntax diagnostics; no pull diagnostics/CLI diagnostics/capabilities
command is implemented. Inspect remains a project-specific tool. D19 now
removes check from the target, while existing binaries still implement it.
No source or artifacts changed in this documentation-only update.

CLI inventory is recorded for review in contracts.md#cli-surface-for-review.
Existing format/check/inspect/lsp flags verified against source. Proposed lint
uses saved FILE... or --workspace DIR, --language ID and --json; capabilities
uses optional --language ID/--json. No new command implementation. Flag/output/
exit details remain proposals; user requested overview, not source execution.

## Agreed CLI operation policy — D19

User explicitly selected report-only defaults with meaningful exits; source
changes require format --write or lint --fix. Format without write returns1
for would-change, write returns0 on success; lint returns1 for findings; fix
returns1 if findings remain afterward. Usage/operational errors2; malformed
formatting preserves input with2. No separate check command/flag in target.
D18/D19 contracts/research/roadmap reconciled; M06-T03 tracks migration.
This turn records the design, not source edits, lint tool installation or fix
execution. Format output/batch/stdin and provider/fix contracts still need a
bounded source plan. Existing check-based guides describe retained artifacts.
