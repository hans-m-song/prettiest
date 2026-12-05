# M03-T02 · Inspect TypeScript using GoTreeSitter

- Scoped inspection accepted and protected.
- Priority: P1.
- Implementation approval: user selected GoTreeSitter on 2026-11-20.
- User verification: on 2026-11-21 the user reported the candidate worked
  so far and requested unit tests and benchmarks. Acceptance applies to the
  inspection behavior in the binary identified below.

## Scope

[D21](../../decisions.md#agreed-direction) selects GoTreeSitter v0.57.0 and
its built-in non-TSX grammar and scanner for fresh TypeScript CLI inspection.
Use `inspect file.ts` or `inspect --language typescript` on stdin with the same
tree, JSON and summary output modes as JSON inspection. Syntax errors produce
recovered trees and positional diagnostics with exit 2. TypeScript
formatting, LSP and incremental parsing remain future work.

## Verification evidence

- macOS arm64 candidate at `bin/prettiest`. Binary SHA-256
  `c1f64887fc849295a6ef8f4c1380d7d89c069acec7093fdcf137f8cac93b38aa`.
  The package under `bin/typescript-2026-11-20-subset/prettiest-darwin-arm64`
  contains the source manifest, checksums, notices and verification guide.
- Go 1.27.1 build and vet passed with `CGO_ENABLED=0` and read-only modules.
  The packager passes GoTreeSitter's TypeScript subset tags. Package checksums,
  build metadata, grammar blob and scanner registration symbols were verified.
- [Manual verification guide](../../verification/typescript-inspect-2026-11-20.md)
  covers valid and damaged inputs, file inference and the capabilities result.
- Checked the TypeScript 5.9.3 compiler parser source (539,588 bytes) in
  summary mode. The tree had 96,791 nodes and zero syntax diagnostics.
- Observed exit 2 and both declarations in a recovered JSON dump for
  `const bad: = 1;` followed by `const later = 2;`. Empty stdin produced a
  valid empty program. Incremental and snapshot flags returned usage errors.
- Compared tree, JSON and summary output and formatting against the prior
  binary on the same small JSON examples. The corresponding outputs matched
  byte for byte.
- Five fresh macOS arm64 processes with an empty `PATH` ran the compiler fixture
  in summary mode. Medians were 105 ms elapsed, 125 ms process CPU and 79.3 MiB
  peak RSS, including startup, parsing and CLI adaptation.

[TypeScript 5.9.3 compiler fixture](https://github.com/microsoft/TypeScript/blob/v5.9.3/src/compiler/parser.ts)

## Protection evidence

[Focused inspection tests](../../../cmd/prettiest/inspect_typescript_test.go)
cover exact summary output, source and tree fields, extension inference,
syntax recovery and rejection of JSON-only incremental options. The existing
JSON and new TypeScript inspection tests passed with Go 1.27.1 and cgo
disabled, both with and without the release grammar subset tags.
The accepted runtime binary retains its original checksum.

| Fresh parse and inspection index on Apple M4 | Time/op | Throughput | Bytes allocated/op | Allocs/op |
| --- | ---: | ---: | ---: | ---: |
| 142-byte TypeScript example | 57.4 µs | 2.47 MB/s | 18,911 | 57 |
| 539,588-byte TypeScript compiler parser | 98.0 ms | 5.50 MB/s | 15,361,554 | 612 |

Each column is the median of five 300 ms benchmark runs. The benchmark
measures in-process parsing, inspection indexing and release. It excludes
process startup, file reads and output rendering. Allocated bytes are
cumulative per operation. The fresh-process peak RSS for the compiler
fixture is recorded separately above.

Run with `CGO_ENABLED=0` and the same module pin as the release:

```sh
CGO_ENABLED=0 go test -mod=readonly -tags=grammar_subset,grammar_subset_typescript,grammar_subset_yaml \
  -run '^TestInspect' -count=1 ./cmd/prettiest
CGO_ENABLED=0 go test -mod=readonly -tags=grammar_subset,grammar_subset_typescript,grammar_subset_yaml \
  -run '^$' -bench '^BenchmarkInspectTypeScript' -benchmem -benchtime=300ms \
  -count=5 ./cmd/prettiest -args -typescript-benchmark-fixture /path/to/parser.ts
```

The fixture SHA-256 is
`dcddb577aa14f455193ca98c7c069217a0c523466fc777b985a7aefbd8dafc8e`.
It is now included with two smaller static fixtures. Use
`BenchmarkInspectTypeScriptShippedFixtures` to compare their sizes without a
fixture-path argument. [Provenance and format](../../../cmd/prettiest/testdata/typescript-inspect/PROVENANCE.txt)
See the [parser spike](../../research/2026-11-20-gotreesitter-purego-spike.md)
for the separate comparison with native Tree-sitter.

## Known limitation

The GoTreeSitter parser budget is set to 512 MiB. The pinned dependency runs
deferred TypeScript tree normalization without inheriting the parser’s
cancellation flag or runtime-growth checks. Cancellation can wait for that
stage, and peak process memory can exceed the parser budget. This batch
preserves dependency defaults for normalization. [Pinned finalizer source](https://github.com/odvcencio/gotreesitter/blob/v0.57.0/tree.go#L3366)

[Milestone](README.md) · [Roadmap](../../roadmap.md)
