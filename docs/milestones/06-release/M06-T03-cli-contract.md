# M06-T03: Deliver the agreed CLI operation contract

- Priority: P1.
- Status: format-only migration complete, accepted and protected on 2026-11-17.
  The 2026-11-19 batch adds report-only saved-project linting and capability discovery.
  These additions await user verification. Provider fixes remain open.
- Dependencies: existing shared format/file-selection/write engine (M01/M02).
  Does not require unfinished TypeScript or incremental parser work to plan the
  format-only migration. Lint/provider/fix delivery has separate prerequisites.
- Outcome: predictable report-only operations, explicit source modifications,
  language-neutral commands and useful CI exit status.

## Current source batch, 19 November 2026

The user authorized the review, repairs and lint implementation through 19:00 Brisbane. The candidate supplies JSON syntax diagnostics, go vet, golangci-lint v2, ESLint and the native TypeScript compiler through one saved-target CLI. The [verification guide](../../verification/lint-2026-11-19.md) owns usage and manual checks. The [application review](../../reviews/2026-11-19-application-review.md) records source findings and static coverage.

- Package directory `bin/review-2026-11-19/prettiest-darwin-arm64/`, built on macOS arm64 with Go 1.27.1 and CGO disabled.
- Executable SHA-256 `f283c3476293df519b5f3426275700ffa84aca7cc68779fd4630abb89b9c82a6`.
- Archive SHA-256 `79e202e00b61fca2f3061729dc0b92b0dd59da1b4cb1e2e6ac5ad1d3ea27d586`.
- The manifest identifies 119 source inputs from the working copy at base `3caf336`, with aggregate SHA-256 `b5544511d30f45528a226a56d14d6aff05fc2afebe81f941cc97bd6a56af298c`.
- The final static audit matched all 119 source inputs, 20 outer checksums, 18 payload checksums and 19 regular archive members. The guide, manual client and 14 license/notice files matched their repository inputs.
- The exact verified executable was promoted to `bin/prettiest`. The previously accepted binary was rehashed and retained at `bin/archive/prettiest-before-review-8266aca738b2507f23bcb96667fb234b7f69a044045727a6749631c722a55bc0`.
- Both default Go providers returned clean on the checkout, and the packaged tool reported findings on the previous source. ESLint, tsgo and built-in JSON checking also completed. The user has not yet accepted this batch.

## Runtime flags candidate, 22 November 2026

The user requested process-wide CLI tuning and separate optimization trials.
`--gc-percent` and `--memory-limit` go before the subcommand. They apply
to the standalone formatter and to `lsp`. Omitted flags preserve the Go
runtime defaults and environment. The candidate is awaiting user verification.

The verified macOS arm64 package is under
`bin/runtime-tuning-2026-11-22/prettiest-darwin-arm64`. Its binary SHA-256
is `bfa527046f6df40a245e11178eec08819eaa3d5c06349ae9b85de79d3313add7`.
Go build and vet passed. Manual checks covered flag validation, unchanged
formatting bytes, LSP startup with both flags, formatting an unsaved buffer,
and malformed, stale and cancelled requests.

[Flag verification](../../verification/runtime-tuning-2026-11-22.md)

## Agreed behavior

Use the canonical [D18/D19 CLI contract](../00-contracts/contracts.md#cli-contract).
The target public commands are format, lint, capabilities, inspect and lsp.
Do not introduce a separate check command/flag or language/tool subcommands.

- `format`: no source writes; exit 1 when formatting would change.
- `format --write`: apply valid formatting; exit 0 on success.
- `lint`: no source fixes; exit 1 for findings.
- `lint --fix`: apply supported fixes; exit 1 if findings remain afterward.
- Usage/operational failure: 2. Malformed formatting: preserve input, no write,
  exit 2. An operational failure takes precedence in a mixed run.

On 17 November 2026, the user authorized the format-only migration described
below. The historical guides and artifacts record the commands and exit
statuses available in each preserved binary.

## Source slices proposed on 17 November 2026

1. Implement the authorized format-only migration using this concrete output
   contract: one explicit file or stdin preserves formatted stdout (original
   bytes on malformed input), but valid changed output now exits 1. Multiple
   operands or a sole directory use deterministic read-only selection/reporting:
   stderr lists files needing formatting, stdout contains no concatenated file
   contents, status is 0/1/2 with 2 taking precedence. `--write` retains existing
   safe writes and 0 on success. Remove check routing/help; no alias or --check
   flag. Preserve stdin/exclusion/override/validation behavior. No new output
   flags or parser/printer/default changes. Root announced this bounded plan;
   the user's implementation instruction authorizes these routine choices.
2. Implement shared lint reporting/capability discovery only after provider,
   project/config, optional-companion, output and lifecycle contracts are agreed.
   See the [tool assessment](../../research/2026-11-17-lint-typecheck-integration.md).
3. Implement fixes separately once supported fixes, post-fix diagnostics, edit
   validation and write safety are defined. A public `--fix` decision is not
   permission to run arbitrary upstream fixes during this planning task.

## Acceptance approach

For each approved source slice, build/static-check and independently review it;
provide an exact candidate and a short manual walkthrough. Verify no-write
formatting returns 1 for changes and 0 for already-formatted input; explicit
write succeeds with 0, invalid input is preserved with 2, and batch failures
take precedence. For later lint/fix slices, verify remaining-findings semantics
and permission boundaries. Add focused automated tests after acceptance only.

No automated tests are added/changed/run during the source phase. Existing
test expectations for the old check command/exits will need migration after
the user accepts this batch. Retained candidate guides continue to describe
their original executables; a new guide owns the migrated candidate.

## Candidate evidence — 2026-11-17

- Baseline `a219688`. Source changes: CLI routing/help in `main.go`, formatting
  dispatch/reporting/exits in `format.go`, and dependent performance-driver
  acceptance of read-only format status 1 in `scripts/measure-candidate.py`.
  The driver still rejects status 2/signals and records observed status values;
  it also remains compatible with older status-0 artifacts. No measurements ran.
- Independent source review closed with no substantiated defects. A late
  format-specific help clarification and the driver adaptation were re-reviewed.
- Whole-module Go 1.27.1 build/vet, gofmt and whitespace checks passed. Python
  AST validation passed for the measurement driver. No test-file edits or
  automated tests in this batch; old expectations await acceptance-phase work.
- Controlled final-preview CLI walkthrough: JSON+Go read-only directory run
  reported both files, returned 1 and produced zero stdout bytes; JSON byte
  comparison confirmed no write. Explicit writes and subsequent unchanged
  directory run returned 0.
- Unformatted stdin emitted formatted text with status 1; an already-formatted
  single file emitted text with status 0. Malformed stdout retained original
  bytes; malformed write returned 2 with a matching original-file comparison.
- Mixed invalid-then-changed operands retained status 2. Check command and
  --check were rejected with 2. Global/format help describe the new contract.
- Excluded stdin retained original bytes with 0; --force formatted it with 1.
  Existing input selection, safe-write, parser/printer and LSP source is unchanged.
- Preview binary SHA-256:
  `682c11539138f0fab8f2b669f7dd7df09251ef178b2394f0d6687246f16e7568`.
  Strict JSON table hash remains
  `e328ffbe3497262a4161589df39bcd0922df803abaef48b8988fe9efe53eec1d`.
- [Manual verification guide](../../verification/cli-contract-2026-11-17.md).
  Broad corpus/editor acceptance, post-acceptance test migration and remaining
  lint/fix/capability discovery work are not completed by this slice.

## Preserved format-only artifact

- Clean source/package checkpoint: `924f361cff7a6386cdcdf78c6896bd81177a0716`.
- Package: `dist/cli-contract-2026-11-17/prettiest-darwin-arm64/`.
- Binary SHA-256: `682c11539138f0fab8f2b669f7dd7df09251ef178b2394f0d6687246f16e7568`.
- Archive SHA-256: `3abbae64329793706e1b8088a4bbcd01cfede08732e75c1b97cb89c42276d617`.
- 106-file source digest: `96e272b5f1c33b93d14d468fc18b0d21d70c78aac1dd11fbaa67e85885f7ba21`.
- Root checksum validation passed; packaged executable is byte-identical to
  the manually exercised final preview. Older accepted/Go/tag executables were
  rehashed and remain unchanged.
- Independent static artifact review confirmed clean source/toolchain identity,
  all 106 source hashes and aggregate, guide/helper bytes, 20 outer/18 payload
  checksums and 19 matching safe archive files with no links. No mismatches.

[Milestone](README.md) · [Roadmap](../../roadmap.md)

## Format-only acceptance and protection — 2026-11-17

The user accepted the current combined CLI/Go/tag build with "looks good";
see the [acceptance record](../../verification/acceptance-2026-11-17.md) for
the exact runtime source and executable. The historical source-phase records
above describe the checks and acceptance state at their respective versions.

Migrated CLI tests now assert changed stdout exit 1, unchanged exit 0, safe
write round trips/modes, and report-only malformed/changed status precedence.
A new two-case test checks JSON and Go directory/multiple-file reports with
empty stdout and unchanged source bytes. Removed `check`/`--check` are rejected;
the stderr-writer failure test now exercises real format reporting rather than
passing because `check` is unknown. Existing exclusion and malformed-write
protections remain in the suite.

`go test ./cmd/prettiest` and full `go test ./...` passed. No production code or
accepted binary changed. Lint providers, fixes and capability discovery remain
separate source batches; this does not complete M06-T03 or M06 as a whole.

### Terraform integration candidate, 25 November 2026

**Candidate status.** The built-in terraform-hcl provider uses HashiCorp’s native Go HCL library and is eligible for integration under the [native Go requirement](../../decisions.md#native-go-requirement-25-november-2026). User verification is pending. The terraform-validate adapter invokes the Terraform executable and remains a research reference. Its presence in the experimental binary does not qualify that adapter for release.

The experimental saved-project CLI gains a built-in Terraform diagnostics provider and an explicit workspace adapter for the installed Terraform CLI. The built-in check runs offline. The adapter runs Terraform validation on the selected module using its available dependencies. User verification is pending. [Candidate usage](../../../README.md#lint-a-saved-project)

From the checkout, use the candidate binary to try either provider on a trusted module.

```sh
./bin/terraform-lint-2026-11-25/prettiest capabilities --language terraform
./bin/terraform-lint-2026-11-25/prettiest lint ./infrastructure/main.tf
./bin/terraform-lint-2026-11-25/prettiest lint --language terraform --workspace ./infrastructure
./bin/terraform-lint-2026-11-25/prettiest lint --provider terraform-validate --json --workspace ./infrastructure
```

The default `terraform-hcl` provider reads an explicit file or the immediate configuration files of a single module. It checks HCL syntax in .tf and Terraform JSON syntax in .tf.json, checks variable and output block labels, and reports duplicate variable and output declarations within the selected scope. Override files participate in syntax checking. Explicit .tfvars inputs receive syntax checks. A .tfvars.json file uses JSON syntax by default and accepts explicit selection of terraform-hcl. The built-in check does not resolve expressions, module dependencies or provider schemas.

The optional `terraform-validate` provider runs the installed CLI on the named workspace. It performs no automatic initialization. Ranged findings retain the source path and line. The provider preserves Terraform's error or warning severity. Missing executable, invalid tool output and recognized dependency initialization failures make the report incomplete. File fixes and unsaved-buffer diagnostics remain outside this batch.

The cgo-disabled CLI build and repository-wide Go vet passed. Manual CLI checks with Terraform 1.15.8 covered a clean module, an undeclared input variable, an unavailable provider and a duplicate input variable across native and JSON configuration. The candidate is available for user verification; the prior executable remains at bin/prettiest. No automated tests were added or run.
