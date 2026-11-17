# M06-T03: Deliver the agreed CLI operation contract

- Priority: P1.
- Status: D18/D19 behavior agreed on 2026-11-17; bounded source plan pending.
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

The agreement does not install/integrate optional tools or establish source
acceptance. Current binaries still expose the earlier format/check interface.
Preserve their historical guides and artifacts as evidence for those versions.

## Proposed source slices and remaining design

1. Plan the format-only migration: one/multiple file and directory report output,
   stdout versus stderr, stdin/pipeline behavior, help and removal of the old
   check entry point. Preserve formatting defaults, exclusions, invalid-input
   identity and safe writes. Agree a concrete output contract before editing
   the CLI; do not invent new output switches or change stdin implicitly.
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

No source, binary or tests changed when this task record was created.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
