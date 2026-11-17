# M07-T01: Format Go source

- Status: approved for implementation on 2026-11-17; acceptance pending.
- Outcome: format complete Go files through the shared CLI and LSP engine using the pinned Go toolchain formatter.
- Dependencies: accepted M02 shared entry points; this task does not depend on M07-T10.
- Source reference: Go 1.27.1, matching the available build toolchain. Pin exact source/toolchain identity before implementation.

## Scope

Use the standard library `go/format` behavior for a complete source file. Resolve formatting IDs/extensions through the closed `languages.ResolveFormatting(languageID, path)` helper; preserve the common `FormatResult` contract. Parse source with `go/parser.ParseFile` and `parser.SkipObjectResolution`, then render the private complete-file AST with canonical `go/format.Node` into a bounded writer. Use Go's native private AST and no cross-call parse cache.

Do not add a separate `gofmt` process, `goimports`, type checking, fragment formatting, Go inspection mode, or a public Go AST/CST API. Cancellation is checked at task entry and exit; the built-in formatter is not interruptible, and the task must not leave orphan goroutines. Keep existing CLI/LSP malformed-input guards: diagnostics preserve the entire original file and cause no writes or LSP edits.

The Go formatter's canonical output is the pinned toolchain's `gofmt` formatting behavior as exposed by `go/format`; it is not Prettier output or the JSON style policy. See [Go format package](https://pkg.go.dev/go/format) and [Go parser package](https://pkg.go.dev/go/parser).

## Manual verification and status

Verify complete files containing declarations, comments, imports, composite literals, and malformed syntax through CLI and LSP; repeated formatting should be stable. Confirm malformed input remains byte-for-byte intact and causes no write/edit. Record exact commands, source/toolchain identity, build/static checks, and observed limits before requesting acceptance.

Implementation is authorized; no Go candidate or acceptance evidence exists yet. After explicit acceptance, add and run focused protection tests under the project gates.

[Milestone](README.md) · [Roadmap](../../roadmap.md)

Initial Go guards: 8 MiB source, 250,000 AST nodes, depth 256, and the shared 128 MiB output cap. Standard parsing is not preemptible; AST walking/writing check cancellation. These are resource guards, not full Go specification validation. Physical source offsets govern diagnostics even with //line directives.
