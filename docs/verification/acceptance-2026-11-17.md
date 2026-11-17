# Acceptance and protection — 2026-11-17

The user accepted the available overnight slices: “For now let's consider it passed”
and requested more language support while continuing real-world verification.

Accepted source: `6c616f004d32334d7b3b8c0bbc4192f19c6e1a36`.
The delivered executable and source identities are in the delivery record.
Acceptance covers implemented M02, M03 compiler foundations, JSON M04 and M06
candidate tooling/artifact. It does not complete unfinished TypeScript,
scanner-aware incremental or broader release work.

Focused protection adds 17 test functions across five files covering LSP framing,
UTF-16 changes, lifecycle/formatting/errors/quarantine/cancel/stale behavior;
incremental fresh equivalence and immutable snapshots; precedence/aliases/cycles/
Accept and counted regex bounds. Full `go test ./...` passed before new language
source work. All 99 original manifest source inputs remain hash-identical.
No production defects or production changes occurred in this protection phase.

Broader real-world/editor/fuzz/stress coverage remains separate. The tests do not
prove complete LSP, grammar or formatting conformance.

The user separately approved Go formatting first through the standard library,
with CLI/LSP and conservative parser-error behavior; Go CST inspection and
incremental parsing remain separate. The Go source phase used build/static and
controlled manual checks only until acceptance below.

## Accepted CLI and Go tag batch

The user accepted the current verified build with "looks good" after checking
the CLI and positional tag alignment, including both boundary-space corrections.
Accepted runtime source: `547609ae5f951794dd599553206539125ae8ef17`.
The current documentation checkpoint before protection is `b1bd6b1`; it changes
no production behavior from that source.

Accepted executable: `bin/prettiest`, SHA-256
`8266aca738b2507f23bcb96667fb234b7f69a044045727a6749631c722a55bc0`.
Its source/package/build/checksum records live in M07-T11 and
`bin/prettiest-darwin-arm64/MANIFEST.json`.

This accepts the implemented Go formatting backend (M07-T01), positional tag
columns and boundary cleanup (M07-T11), and format-only CLI migration (M06-T03).
It does not approve or complete Go CST inspection, other languages, lint/fix
providers, capability discovery, broader release work or full LSP parity.

Focused protection is complete: nine new test functions across three files
(one CLI, six shared formatter, two LSP), plus migration of old CLI expectations.
They cover native complete-file Go printing, exact positional columns/ragged and
repeated keys, tag boundaries and singleton gaps, quoted-value preservation,
idempotence, malformed-byte/physical-position behavior, nil Go snapshot cache,
entry cancellation/source-size guards, report-only batches and CLI status/write
semantics. LSP tests use the existing in-process harness for unsaved text,
language-ID selection, applying an edit and physical UTF-16 diagnostics/no edits.
No external editor/process integration framework is introduced.

The initial full-suite run found five expected old CLI test failures; all other
packages passed. Those expectations were migrated. The old stderr-writer test
also passed for the wrong reason through removed `check` routing; it now covers
an actual format-reporting write failure. Final targeted CLI, formatter and LSP
package checks and full `go test ./...` passed with Go 1.27.1, CGO disabled.

All 91 original non-test manifest source inputs remain hash-identical, as does
the accepted executable above. No production defects or changes occurred in
this protection phase, and no rebuild/promotion was necessary. Broader corpus,
editor, stress and performance validation remains separate.

Independent read-only review of all three test files found no remaining
substantiated defects. Its one CLI assertion finding was resolved by requiring
each file's exact quoted needs-formatting report. The reviewer did not rerun
tests; the targeted and full-suite results above are integration evidence.
