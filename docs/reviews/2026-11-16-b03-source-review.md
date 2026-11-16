# B03 independent source review — 2026-11-16

Scope: uncommitted M01-T03 candidate based on accepted/protected B02 commit
`bef237bb37e711ba71f4050b552ef2cbc04bded4`. At review time, implementation was
authorized and user acceptance/protection were pending. Independent
review is source evidence, not user acceptance or measured upstream equivalence.

## Coverage

- Independent layout/width reviewer inspected `internal/doc`, `internal/width`,
  retained width sources/notices, and then `internal/jsonfmt/print.go` against
  the pinned Prettier printer, builders, width utility and JSON printing helpers.
  It traced group/fits/fill/break propagation, emoji VM alternative ordering,
  surrogate cursors, ranges and dependency provenance. Recorded input hashes and
  seven Git blob identities matched. No actionable renderer/width defect was
  substantiated. The Unicode17 host-category freeze is an explicit policy choice.
- Independent safety reviewer inspected `internal/files`, validator, formatter
  entry point, shared work budget, CLI integration and additive parser metadata.
  No additional RFC8259 validity or atomic-replacement defect was substantiated.
  The known last-check/rename race remains a documented limitation.
- Main reviewed the returned source and integrated CLI/engine/validator modules.
  Reviewers used source/static inspection; no automated tests or harnesses were
  run. Main's controlled CLI observations are in the task's verification record.

## Findings and corrections

| Finding | Correction | Disposition |
| --- | --- | --- |
| Collection child-count check rejected every nonempty object/array (main finding) | Require zero children inside empty delimiters or `2*n-1` for members/elements | Source correction independently verified |
| Numeric fill put commas in whitespace and undercounted the next number's comma | Put nonfinal commas in content; keep whitespace as line/blank-line documents | Source correction independently verified; 38-digit boundary manually observed |
| Non-numeric array had duplicate closing softlines | Keep one closing softline outside indentation | Source correction independently verified |
| Number normalization erased the last fractional zero | Retain at least one fractional digit, following pinned textual normalization | Source correction independently verified; negative-zero/fraction examples manually observed |
| Whole-gap newline counting invented blank lines across a separator comma | Use pinned member-end versus post-comma blank-line semantics | Source correction independently verified, including ordinary comma-before-blank-line preservation; final rebuilt binary manually observed |
| Relative paths lost excluded working-directory ancestors | Resolve lexical absolute context before segment checks, without following symlinks | Safety reviewer closed after source recheck; relative CLI examples manually observed |
| Check/progress reports ignored output errors | Return status2 on required report failure | Safety reviewer closed after source recheck |

The symlink refusal was also tightened during integration: both the snapshot and
current path are checked before unchanged-content no-op, so `--write` refuses
an already formatted symlink. Numeric/gap scans poll cancellation while running.

## Evidence limits

Build/static checks and manual observations do not establish broad conformance,
speedups, race freedom or user acceptance. No upstream Prettier executable was
used for differential comparison in this phase. Future focused protection and
the initial performance baseline follow explicit B03 acceptance. Detailed source
mapping/data generation lives in [width provenance](../../third_party/width/README.md).

Both independent reviewers closed their substantiated findings after correction
inspection. The printer reviewed had SHA256
`d8ca3af91fee2697336084b5fd8a6b3c0e30f408717b367b8de323d9c219538d`.
The final candidate snapshot and check results are recorded in
[M01-T03](../milestones/01-json-cli/M01-T03-formatting-cli.md).
The user subsequently accepted B03-16548355 on 2026-11-17; focused protection
and the initial baseline are now complete without production changes.
