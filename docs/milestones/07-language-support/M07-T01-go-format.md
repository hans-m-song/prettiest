# M07-T01: Format Go source

- Status: complete for the scoped native formatter; accepted and protected on 2026-11-17.
- Outcome: format complete Go files through the shared CLI and LSP engine using the pinned Go toolchain formatter.
- Dependencies: accepted M02 shared entry points; this task does not depend on M07-T10.
- Source reference: Go 1.27.1, matching `go.mod` and the candidate build toolchain; standard-library `src/go/{parser,scanner,ast,format,printer}`. No translated native parser or printer source is introduced.

## Candidate optimization, 19 November 2026

The review candidate uses the pinned gofmt complete-file printer on its privately
owned, import-sorted AST. It retains the accepted `go/format.Node` path if a tag
literal was rewritten or the binary was built with a different Go version.
This removes the redundant intermediate print, parse and import sort for
ordinary files with grouped imports. Both paths use the existing bounded
output writer. The numerical-literal normalization mode is private to gofmt
and go/format, so a new Go version deliberately takes the public fallback.
[Pinned gofmt configuration](https://github.com/golang/go/blob/go1.27.1/src/cmd/gofmt/gofmt.go#L48-L59) · [Printer selection](../../../internal/format/go.go)

Static formatting checks against the accepted binary produced identical output
on Go's printer, HTTP server and AST sources and the new Go diagnostics adapter.
User verification of the candidate and its grouped-import behavior is pending.

## Accepted scope, 17 November 2026

Use the standard library `go/format` behavior for a complete source file. Resolve formatting IDs/extensions through the closed `languages.ResolveFormatting(languageID, path)` helper; preserve the common `FormatResult` contract. Parse source with `go/parser.ParseFile` and `parser.SkipObjectResolution`, then render the private complete-file AST with canonical `go/format.Node` into a bounded writer. Use Go's native private AST and no cross-call parse cache.

Do not add a separate `gofmt` process, `goimports`, type checking, fragment formatting, Go inspection mode, or a public Go AST/CST API. Cancellation is checked at task entry and exit; the built-in formatter is not interruptible, and the task must not leave orphan goroutines. Keep existing CLI/LSP malformed-input guards: diagnostics preserve the entire original file and cause no writes or LSP edits.

The Go formatter's canonical output is the pinned toolchain's `gofmt` formatting behavior as exposed by `go/format`; it is not Prettier output or the JSON style policy. See [Go format package](https://pkg.go.dev/go/format) and [Go parser package](https://pkg.go.dev/go/parser).

## Manual verification and status

Verify complete files containing declarations, comments, imports, composite literals, and malformed syntax through CLI and LSP; repeated formatting should be stable. Confirm malformed input remains byte-for-byte intact and causes no write/edit. Record exact commands, source/toolchain identity, build/static checks, and observed limits before requesting acceptance.

The original candidate examples and artifact are retained below. Use the
[manual guide](../../verification/go-format-2026-11-17.md) for that version;
current acceptance and protection are recorded at the end of this task.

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

## Preserved artifact

- Production source checkpoint: `f443e41e7ba3f25789adae8e0c46b4e8ac1e6ab0`.
- Packaged from clean documentation checkpoint:
  `185863ccacfb1c8931886e3a691a4699a3134cfd`.
- Package: `dist/go-format-2026-11-17/prettiest-darwin-arm64/`.
- Binary SHA-256:
  `26834c9da1594d0af9d0e279e1a852d82378458a25bad5146d06a666ae7dc4fc`.
- Archive SHA-256:
  `abae3d7e43fa4e3396701806c05a1b4140a5ad80d262e0be99f95b9bfb236920`.
- Manifest source: 105 files, aggregate SHA-256
  `506b041707c085bf0b41689eae313444489bf5fb8fbd210a16d54306aff6032d`.
- Package checksums passed. Packaged executable separately passed CLI Go smoke
  and a controlled unsaved LSP valid-edit/malformed-no-edit/shutdown session.
- Independent static package review confirmed source/toolchain/guide/helper
  identity, all 20 outer and 18 payload checksums, and safe matching archive
  paths/bytes; no material mismatches found.
- Previous accepted overnight package is preserved. This artifact is a candidate,
  not an accepted release.

## Acceptance and focused protection — 2026-11-17

The user accepted the combined current CLI/Go/tag batch with "looks good".
Accepted runtime source is `547609ae5f951794dd599553206539125ae8ef17`; the
[acceptance record](../../verification/acceptance-2026-11-17.md) identifies the
unchanged `bin/prettiest` executable and the limits of that acceptance.

Six new shared-formatter tests cover complete-file printing/imports/comments,
positional tags and whitespace, ineligible tags/group boundaries, idempotence,
malformed-byte preservation and physical diagnostic positions, nil Go snapshot
cache, entry cancellation and the source-size guard. Two new existing-harness
LSP tests cover an unsaved Go edit, replacement/reformatting stability, explicit
language selection and malformed physical UTF-16 diagnostics with no edits.
CLI protection also exercises Go alongside JSON in report-only batches.

Targeted formatter, CLI and LSP package tests and full `go test ./...` passed
with Go 1.27.1, CGO disabled. These additions change no production behavior;
all 91 original non-test manifest inputs and the accepted executable remain
hash-identical. Go CST/incremental parsing, broad corpus/editor validation and
performance claims remain outside this task.
