# Go documentSymbol parity and benchmark

Measured on 3 December 2026 on Darwin arm64. This report covers the first Go
documentSymbol slice. It is evidence for one large source file, not a general
performance or language-parity claim.

The LSP route invokes Go-specific extraction and maps its byte spans into
hierarchical LSP symbols:
[go_outline.go](../../internal/lsp/go_outline.go),
[document_symbols.go](../../internal/lsp/document_symbols.go),
[navigation.go](../../internal/lsp/navigation.go), and the capability in
[handlers.go](../../internal/lsp/handlers.go).

## Compared artifacts

- Prettiest was built from the isolated Go-only source copy at
  /Volumes/Data/tmp/prettiest-sprint.8YeTwa/go, based on checkout
  b7486b7cc0f568cf91731afdbbac65ee0e69337a. The Go outline source SHA-256 is
  fda4b6161195e281f073e1a494924fd7ebcc3d871625110e5e8c8b6e7682b41a;
  the shared symbol mapper SHA-256 is
  3a9f40e38a37785cf9aecb0030be2f8d92e19c850fb2c289f2e391a136ab3d0d.
  The release-tag executable SHA-256 is
  faa923c42cd8ac396f92f94ee510714c1a0d8ac2f4a8f6f9f14353cba267fa95.
  Its build information reports Go 1.27.1, darwin/arm64, CGO disabled,
  trimpath, and the grammar tags listed in
  [the project CI configuration](../../.github/workflows/golangci-lint.yml).
- The reference was the requested executable
  /Volumes/Data/cache/go/bin/gopls, version golang.org/x/tools/gopls v0.23.0,
  SHA-256 74fb4a12b092f6051eb946f358de5d25e7efea2d314b2f5b80445478a0c0669d.
- The fixture was Go 1.27.1's
  /opt/homebrew/Cellar/go/1.27.1/libexec/src/net/http/server.go, copied
  unchanged into a temporary module containing only that one source file. It
  is 139,414 bytes and 4,292 lines, SHA-256
  8a46dd48f65aba824366170f8f335417af263fc60b7b4e04ef2a4bba4a21253d.
  The retained fixture is
  /Volumes/Data/tmp/prettiest-go-outline-_483wva9/server.go.

## Method

The reusable stdio harness is
[benchmark-go-document-symbols.py](../../scripts/benchmark-go-document-symbols.py).
It starts each server as a fresh process and sends identical LSP messages:
initialize with hierarchical document-symbol support, initialized, didOpen,
documentSymbol, ranged didChange, and documentSymbol. It runs one unmeasured
session per server to prime local caches, then five measured sessions in
alternating order. Each measured session has three warm-up symbol requests,
30 repeated symbol requests, and 30 ranged-edit/symbol cycles.

Startup is measured from server process launch through the initialize response.
The first documentSymbol response is timed separately. Repeated symbol latency
is the local stdio request/response round trip. A ranged-edit cycle starts
before the didChange notification and ends after the following symbol response.
The edit replaces the ASCII C at line 0, character 3 in the first comment with
x or y. It changes no Go declarations.

Each session also has an untimed correctness probe: a full-text didChange
appends a top-level function named PrettiestOutlineBenchmarkProbe. The next
documentSymbol response must contain that function exactly once with kind
Function. This distinguishes a changed-buffer symbol update from a comment-only
edit whose symbol set should remain stable.

The report compares hierarchy, names, kinds, full and selection ranges, detail
strings, and canonicalized complete LSP JSON separately. JSON object keys are
sorted for comparison; array order and every returned field are preserved.
Peak RSS is macOS RUSAGE_CHILDREN.ru_maxrss for the directly launched server
process. It excludes any subprocesses spawned by a language server. The full
measurement output is
/Volumes/Data/tmp/go-outline-parity-final.json.

## Results

| Measurement | Prettiest | Installed gopls |
| --- | ---: | ---: |
| Process launch to initialize response, median | 5.25 ms | 36.56 ms |
| First documentSymbol response, median | 3.96 ms | 113.72 ms |
| Repeated documentSymbol, median / p95 | 2.03 / 2.27 ms | 1.37 / 2.97 ms |
| Ranged didChange + documentSymbol, median / p95 | 2.77 / 3.01 ms | 3.79 / 6.89 ms |
| Direct-process peak RSS, median / maximum across sessions | 22.6 / 23.2 MiB | 595.5 / 607.3 MiB |

Each latency distribution contains 150 requests or cycles. The harness reports
p95 by nearest rank.

Both servers returned 385 symbols. All 385 matched on hierarchy, name, kind,
full range, and selection range. All detail strings matched for those symbols;
347 symbols had nonempty detail on each side. Canonicalized full LSP JSON was
identical. All five sessions for both servers passed the appended-function
probe. The repeated and ranged-edit responses remained stable, as expected for
the comment-only change.

## CRLF smoke comparison

The harness also ran a one-session smoke comparison against a 143,706-byte,
4,292-line CRLF copy of the same file, SHA-256
f644a71476c03c9ba2f7f48894bc7656d5b7a9ce6eb60f9dbce0c17303a230c0.
Both servers returned 385 symbols; hierarchy, name, kind, both ranges, detail,
and canonicalized full output matched. The ASCII edit and appended-function
correctness probe passed for both servers. This is a protocol/position smoke
check, not another performance sample. Raw report:
/Volumes/Data/tmp/go-outline-crlf-smoke-final.json.

## Limits and reproduction

The temporary module contains only server.go, not the rest of the standard
library net/http package. This gives both servers the same realistic source
buffer while leaving package context incomplete. gopls may spend time loading
imports and resolving a package that would normally contain sibling files.
Its helper-process memory is excluded from the RSS figures. Local caches were
retained between sessions after one unmeasured warm-up. These results describe
this workload only; they do not establish broad speed or memory characteristics.

Rebuild the candidate from the retained isolated source copy with the project
grammar tags and task caches:

Run this command from /Volumes/Data/tmp/prettiest-sprint.8YeTwa/go:

    env -u GOROOT GOENV=off GOWORK=off GOTOOLCHAIN=local GOFLAGS= GOEXPERIMENT= GOCACHEPROG= CGO_ENABLED=0 GOCACHE=/Volumes/Data/cache/prettiest-go-build GOTMPDIR=/Volumes/Data/tmp/prettiest-go GOPATH=/Volumes/Data/cache/go GOMODCACHE=/Volumes/Data/cache/go/pkg/mod GOOS=darwin GOARCH=arm64 go build -mod=readonly -trimpath -buildvcs=false -tags=grammar_subset,grammar_subset_css,grammar_subset_go,grammar_subset_html,grammar_subset_javascript,grammar_subset_swift,grammar_subset_python,grammar_subset_typescript,grammar_subset_yaml -o /Volumes/Data/tmp/prettiest-go-outline-release ./cmd/prettiest

Run the full comparison from the project checkout:

    python3 scripts/benchmark-go-document-symbols.py --prettiest /Volumes/Data/tmp/prettiest-go-outline-release --gopls /Volumes/Data/cache/go/bin/gopls --sessions 5 --iterations 30 --changed-iterations 30 --warmup-requests 3 --timeout 45 --keep-fixture --output /Volumes/Data/tmp/go-outline-parity-final.json
