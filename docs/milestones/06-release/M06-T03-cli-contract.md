# M06-T03: Deliver the agreed CLI operation contract

- Priority: P1.
- Status: format-only migration complete, accepted and protected on 2026-11-17.
  The task remains partial: lint/fix/capability-discovery source is unapproved.
- Dependencies: existing shared format/file-selection/write engine (M01/M02).
  Does not require unfinished TypeScript or incremental parser work to plan the
  format-only migration. Lint/provider/fix delivery has separate prerequisites.
- Outcome: predictable report-only operations, explicit source modifications,
  language-neutral commands and useful CI exit status.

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

The user explicitly requested implementation of the agreed contract. This batch
delivers the format-only migration below; it does not install/integrate optional
tools, implement lint/fixes or establish source acceptance. Preserved binaries
still expose their earlier format/check interface.
Preserve their historical guides and artifacts as evidence for those versions.

## Proposed source slices and remaining design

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
