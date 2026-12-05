# Prettiest application review, 19 November 2026

The review started at `3caf336daeb2ececf23a31162eb9a7211ae4301a`. It covers
the Go application, grammar generator, editor server, file handling, project
diagnostics, packaging and measurement scripts. The accepted 17 November
binary has SHA-256 `8266aca738b2507f23bcb96667fb234b7f69a044045727a6749631c722a55bc0`.

## Findings and changes

| Area | Finding and candidate change |
| --- | --- |
| JSON printing | Numeric-array blank-line construction could overwrite an error from constructing the layout document. The printer propagates that error immediately. [Printer](../../internal/jsonfmt/print.go) |
| CLI input | Inspection opened file operands before its cancellable read, so opening a FIFO could hold the process. It now shares the formatter's bounded regular-file reader. Format validates the language before waiting for stdin and applies Go's 8 MiB limit at read time. Excluded inputs retain pass-through behavior. [Inspect](../../cmd/prettiest/main.go) · [Format](../../cmd/prettiest/format.go) |
| Safe writes | An unchanged formatting result could report success after its source had been replaced. Both write paths now revalidate their snapshot. The content check compares 32 KiB chunks against the retained source. The last check and atomic rename are still distinct filesystem operations. [Snapshot](../../internal/files/snapshot.go) |
| JSON parser storage | The prior allocation profile identified growth of a contiguous scratch node slice. Recovering parses now allocate blocks of 256 nodes on demand and publish selected nodes through the same compaction. Strict parsing retains its contiguous allocation. The older scratch lockfile measurement was 106.45 to 78.06 MiB peak RSS. These numbers apply to that experiment. [Parser](../../internal/parse/parser.go) · [Publication](../../internal/parse/recovery.go) |
| Go printing | For grouped imports, the standard formatter could reprint and reparse the tree after Prettiest already sorted its private AST. The Go 1.27.1 build uses gofmt's complete-file printer. Changed tag literals and other toolchain versions keep the public formatter path. Static formatting output matched the accepted binary on four real files. [Go formatter task](../milestones/07-language-support/M07-T01-go-format.md) |
| LSP | Charging absolute offsets for line-relative UTF-16 conversion exhausted the diagnostic mapping allowance early in long documents with short lines. The new accounting charges the line prefix. Queued requests for the same immutable document generation can reuse completed formatting. [Jobs](../../internal/lsp/jobs.go) · [Line index](../../internal/lsp/textdoc/index.go) |
| Grammar tooling | Grammar decoding validates its context and generated-file writes handle cleanup failures. Building the pinned JSON grammar produced the checked-in Go table byte-for-byte. [Decoder](../../internal/grammar/decode.go) · [Generator](../../cmd/grammar-gen/main.go) |
| Saved-project diagnostics | The new CLI distinguishes tool failure from findings, validates whether a requested file participates in its package or project, and keeps completed providers' findings when another fails. It checks JSON with the formatter's parser and dialect validator without building layout documents. [CLI](../../cmd/prettiest/lint.go) · [Providers](../../internal/lint) |
| Packaging and measurement | Package enumeration fails on unreadable directories and checks the root license as a source input. The historical CLI baseline now accepts exit 1 for changed formatting. The measurement driver cleans up leftover child processes and closes session streams. [Packager](../../scripts/package-candidate.py) · [Driver](../../scripts/measure-candidate.py) · [CLI baseline](../milestones/01-json-cli/baseline.py) |

## Static coverage

With diagnostic caps removed, golangci-lint v2.14.0 initially reported 72
unchecked returns, 2 ineffectual assignments and 17 staticcheck findings.
The fixes distinguish writes carrying protocol or result data from advisory
logging and diagnostic output on a command already exiting with failure.
Running the product's lint command on the Go source from the starting commit
reported 92 diagnostics and exited 1. It disables golangci-lint's one-issue-per-line
filter. The extra diagnostic was staticcheck SA4006 on the same JSON printer
assignment already identified by ineffassign.

A separate opt-in scan enabled nilerr, nilnesserr, durationcheck, makezero,
bodyclose, copyloopvar, unconvert and wastedassign. Four reports remain after
review. In recovery NFA construction, two appends intentionally follow a
populated prefix whose indices are shared with the original automaton.
An invalid struct-tag value makes the field ineligible for alignment.
An invalid LSP close notification is logged and the server keeps running.
[NFA construction](../../internal/generate/recovery_tokens.go) · [Tag eligibility](../../internal/format/go_tags.go) · [Close notification](../../internal/lsp/documents.go)

ESLint 10.15.0 recommended rules with Node globals and native tsgo
7.0.0-dev.20260707.2 with strict `checkJs` checked the first-party JavaScript
benchmark driver. The repository's TypeScript grammar is JSON data. The
vendored JavaScript files are upstream references. Node syntax checks covered
those source files. Clang checked the pinned scanner C translation unit, and
Go built the width-table generator. The two grammar inputs and three scanner
source files matched their recorded SHA-256 digests.

On 19 November 2026, govulncheck v1.10.0 found zero reachable vulnerable
symbols for the macOS arm64 source build. Its broader matches included one
advisory in imported packages and 14 at module level. The build uses the
pinned Go 1.27.1 standard library. The package-level match is specific to
Windows directory junctions. [Go vulnerability analysis](https://go.dev/doc/security/vuln/) · [GO-2026-6604](https://pkg.go.dev/vuln/GO-2026-6604)

The temporary Node tool installation contained a byte-for-byte copy of
`docs/milestones/01-json-cli/baseline-node.mjs`, its project-local declarations
and a strict NodeNext/no-emit configuration. The CLI ran ESLint and tsgo on
that saved project and on individual files. The built-in JSON provider also
completed on the checked-in JSON and TypeScript grammar directories.

## Packaged verification

The macOS arm64 CLI passed the whole-module build and go vet. Uncapped default
golangci-lint completed with zero findings, including analysis of the existing
Go test sources. Ruff passed on the four Python utilities. No test binaries or
automated suites ran.

| Actual packaged CLI invocation | Observed outcome |
| --- | --- |
| Go workspace, Go saved file, JSON grammar workspace | Exit 0. All selected providers completed. |
| ESLint and tsgo on a saved Node project, including individual file selection | Exit 0. The file and workspace reports identified the selected tools. |
| Native TypeScript project outside the source directory, with the real benchmark driver and `noCheck` configured | Exit 0. The checker accepted the effective project membership and the adapter explicitly enabled checking. |
| Prior Go source at `3caf336` | Exit 1. Both providers completed. golangci-lint reported 92 diagnostics. |
| Repository JavaScript with ESLint on PATH and no project config | Exit 2. The failure identified the missing ESLint configuration. |
| Go workspace exposing only the Go companion | Exit 2. Vet completed and the report identified the missing golangci-lint executable. |
| Mixed valid JSON and an unsupported file operand | Exit 2. The first report remained complete and the second explained the unsupported target. |

The [M06-T03 candidate record](../milestones/06-release/M06-T03-cli-contract.md)
identifies the executable, source snapshot and package.

The scope did not include a new editor interoperability run or a new
performance measurement. TypeScript formatting, additional grammar support and
project checking of unsaved editor text remain separate work. Candidate use and
manual verification are in the [lint guide](../verification/lint-2026-11-19.md).
