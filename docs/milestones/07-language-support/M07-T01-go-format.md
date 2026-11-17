# M07-T01: Format Go source

- Status: implemented candidate on 2026-11-17; user acceptance and Go protection tests pending.
- Outcome: format complete Go files through the shared CLI and LSP engine using the pinned Go toolchain formatter.
- Dependencies: accepted M02 shared entry points; this task does not depend on M07-T10.
- Source reference: Go 1.27.1, matching `go.mod` and the candidate build toolchain; standard-library `src/go/{parser,scanner,ast,format,printer}`. No translated native parser or printer source is introduced.

## Scope

Use the standard library `go/format` behavior for a complete source file. Resolve formatting IDs/extensions through the closed `languages.ResolveFormatting(languageID, path)` helper; preserve the common `FormatResult` contract. Parse source with `go/parser.ParseFile` and `parser.SkipObjectResolution`, then render the private complete-file AST with canonical `go/format.Node` into a bounded writer. Use Go's native private AST and no cross-call parse cache.

Do not add a separate `gofmt` process, `goimports`, type checking, fragment formatting, Go inspection mode, or a public Go AST/CST API. Cancellation is checked at task entry and exit; the built-in formatter is not interruptible, and the task must not leave orphan goroutines. Keep existing CLI/LSP malformed-input guards: diagnostics preserve the entire original file and cause no writes or LSP edits.

The Go formatter's canonical output is the pinned toolchain's `gofmt` formatting behavior as exposed by `go/format`; it is not Prettier output or the JSON style policy. See [Go format package](https://pkg.go.dev/go/format) and [Go parser package](https://pkg.go.dev/go/parser).

## Manual verification and status

Verify complete files containing declarations, comments, imports, composite literals, and malformed syntax through CLI and LSP; repeated formatting should be stable. Confirm malformed input remains byte-for-byte intact and causes no write/edit. Record exact commands, source/toolchain identity, build/static checks, and observed limits before requesting acceptance.

Implementation is authorized; candidate verification is complete for the examples below. Use the
[manual guide](../../verification/go-format-2026-11-17.md). After explicit
acceptance, add and run focused protection tests under the project gates.

[Milestone](README.md) · [Roadmap](../../roadmap.md)

Initial Go guards: 8 MiB source, 250,000 AST nodes, depth 256, and the shared 128 MiB output cap. Standard parsing is not preemptible; AST walking/writing check cancellation. These are resource guards, not full Go specification validation. Physical source offsets govern diagnostics even with //line directives.

The final-output cap does not constrain all standard-library intermediate
allocations. Native scanner errors can accumulate during parsing, and
`go/format.Node` buffers and reparses complete files with grouped imports.
AST guards act after parsing; no hard peak-memory or cancellation-latency bound
is claimed. Our diagnostic conversion retains at most 256 errors and checks
cancellation. These limits preserve canonical formatting rather than replacing
the standard printer with an approximation.

## Candidate evidence — 2026-11-17

- Accepted baseline plus protection: `a4fd87c`. No accepted JSON parser/printer
  source changed; shared selection/dispatch now recognizes Go.
- Independent source review found and closed diagnostic conversion amplification:
  cap before allocation/mapping, cancellation checks, single physical-position
  scan. Review closed with no remaining substantiated findings.
- Whole-module build/vet, gofmt and whitespace checks passed. No Go automated
  tests were added, changed or run in this source phase.
- Controlled CLI walkthrough: complete comments/imports/declaration example;
  Go and JSON directory check exited 1, write succeeded, subsequent check exited
  0. Same-toolchain `gofmt -d` produced no diff.
- Malformed `//line imaginary.go:900` example reported physical row 2, byte column
  13, bytes 53:54; write exited 2 and a byte comparison confirmed preservation.
  Go inspection and an explicit unsupported formatter ID were rejected.
- Controlled unsaved-buffer LSP session: request 2 returned a whole-document
  canonical Go edit; malformed version 2 published physical syntax diagnostics
  and request 3 returned `[]`; shutdown returned `null` and exit 0.
- These examples establish candidate behavior only. Broad Go corpus, stress,
  speed and editor acceptance remain unverified; no performance claim is made.
