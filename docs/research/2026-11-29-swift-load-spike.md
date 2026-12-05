# Swift first-use grammar load spike — 2026-11-29

Status: research only. Product source and dependency files remain unchanged.
The original stream patch was benchmarked before its malformed-input error
precedence was fully checked. A corrected patch now passes the differential
loader checks and a fresh paired CLI benchmark. No Go test suite was run.

## Finding

Prettiest’s pinned GoTreeSitter v0.57.0 Swift package calls
`grammarruntime.Language("swift.bin")` on first use. The loader reads a
385,302-byte gzip blob, materializes its 16,898,621-byte gob stream, then
decodes and compacts the grammar. In the matched control, the loader harness
process took a median 93.09 ms wall time. Timing inside the harness measured
88.06 ms for the first `swift.Language()` call and below 0.001 ms for the
second, cached call. The stream candidate measured 86.59 ms on its first call.

A scratch-only loader that streams the gzip reader into Go’s gob decoder
preserved the existing gzip blob and grammar identity. In the original
measurement, first-use Swift CLI peak RSS fell from 117.34 MiB to 93.38 MiB
(20.4%), while wall time fell from 107.56 ms to 106.53 ms. The corrected patch
was later rebenchmarked in nine paired rounds. Median first-use time changed
from 102.15 ms to 99.99 ms, and peak RSS changed from 117.34 MiB to 93.39 MiB.
The corrected-patch CLI outputs matched byte-for-byte. See the [paired
measurements](evidence/native-tuning-integration/swift-validated.csv).

The streaming patch remains a research artifact. Its full validation is
persisted under [the evidence directory](evidence/2026-11-29-swift-load/README.md).

## Loader and alternatives

The pinned Swift wrapper and blob identity are in
[GoTreeSitter v0.57.0’s Swift package](https://github.com/odvcencio/gotreesitter/blob/v0.57.0/grammars/swift/swift.go#L13-L22).
Its [language loader](https://github.com/odvcencio/gotreesitter/blob/v0.57.0/load_language.go#L19-L74)
calls `ReadAllGzipWithSizeHint` before gob decoding. The embedded loader then
compacts transition tables and applies grammar repairs. The Swift runtime
profile is gated by the exact compressed blob SHA-256
[`33fd9742…b9de6b18`](https://github.com/odvcencio/gotreesitter/blob/v0.57.0/grammars/runtime/runtime_profiles.go#L624-L635).
That profile affects parser recovery and retry policy, so blob identity is
observable behavior, not only cache metadata.

The streaming loader retains the upstream gzip+gob bytes and changes how
`LoadLanguage` consumes them. It uses an `io.LimitedReader` capped at the
existing decompressed-size limit plus one byte, and a reader implementing
`io.ByteReader` so gob does not prefetch past its message into the following
trailer. The validated patch drains after a gob error so a gzip checksum or
size-limit failure keeps precedence over the decode error. It uses the existing
trailer decoder, validation, digest and metadata steps. This removes the full
decompressed gob buffer from the normal successful load path. The experimental
module copies and binaries are under
`/Volumes/Data/tmp/prettiest-swift-load-20261129/`.

The first stream patch returned immediately on gob decode failure and used a
different error prefix for an oversized stream. Those differences were found
while adding malformed-stream checks. The validated patch fixes both. Its
24-case differential run matched the pinned loader's result and error text in
every case. A valid 32,768-entry `LargeStateGotos` map produced a 293,942-byte
trailer and restored all entries. The harness also checked missing, malformed,
and extra trailer data, out-of-range entries, envelope and version-header
validation, gzip checksum and truncation errors, and size limits.
The full set of 206 pinned grammar blobs loaded and re-encoded with identical
per-blob hashes and no errors in both loaders.

I also tried embedding the uncompressed gob bytes. It remained a standalone
binary, but the executable grew by 16,633,712 bytes (15.86 MiB) and Swift peak
RSS rose to 131.34 MiB. It was slower as well. More critically, the raw blob
had a different hash, so GoTreeSitter did not attach the pinned Swift runtime
profile: malformed recovery changed from `missing actor` to a generic syntax
error, and the real-corpus syntax tree differed. This representation is
rejected as implemented; it would need a trustworthy identity/provenance
contract and profile recertification, and its measured resource tradeoff is
already worse.

## Measurements

All binaries used Go 1.27.1 on macOS ARM64, `CGO_ENABLED=0`, GoTreeSitter
v0.57.0 (`go.sum` checksum
`h1:WhRBJSZy8FgLvisB+C2eZkdjfBX52ND+B1mw/ruvEtM=`), and the same
existing tags:
`grammar_subset,grammar_subset_css,grammar_subset_go,grammar_subset_html,grammar_subset_javascript,grammar_subset_swift,grammar_subset_python,grammar_subset_typescript,grammar_subset_yaml`.
The control and candidate were rebuilt from the same dirty Prettiest source
snapshot with matching flags; the candidate used a temporary module replacement
to the v0.57.0 scratch copy. Ten randomized fresh-process samples per row were
retained after one warm-up. Wall time includes process launch; CPU is child
user+system time; peak RSS is Darwin `wait4` high-water memory. No
experiment-specific environment values were passed. The persisted raw samples
are in [measurements.csv](evidence/2026-11-29-swift-load/measurements.csv).

| Workload | Loader | Wall ms | CPU ms | Peak RSS MiB |
| --- | --- | ---: | ---: | ---: |
| Loader harness process (first `swift.Language()` call) | gzip + read-all | 93.09 | 93.68 | 108.59 |
|  | streamed gzip + gob | 92.41 | 92.87 | 84.41 |
|  | raw gob embed | 100.96 | 101.79 | 122.71 |
| Swift CLI, supported 21-byte property | gzip + read-all | 107.56 | 109.89 | 117.34 |
|  | streamed gzip + gob | 106.53 | 109.50 | 93.38 |
|  | raw gob embed | 115.75 | 116.43 | 131.34 |
| Swift CLI, 27,814-byte `swift-algorithms_Chunked.swift` corpus file | gzip + read-all | 131.00 | 132.74 | 117.83 |
|  | streamed gzip + gob | 128.39 | 130.42 | 93.73 |
|  | raw gob embed | 208.89 | 214.66 | 143.75 |
| Python CLI, small already-formatted function | gzip + read-all | 12.82 | 13.99 | 20.62 |
|  | streamed gzip + gob | 12.68 | 13.21 | 20.12 |
|  | raw gob embed | 13.08 | 14.17 | 20.10 |

The Python result shows no meaningful wall-time change; peak RSS decreased by
0.50 MiB in this small first-use case. The corpus fixture is shipped in the
pinned GoTreeSitter module’s Swift corpus. Its complete 1,200,055-byte
`inspect --json` output was byte-identical between the matched control and
stream candidate. Raw gob produced 1,216,508 bytes.

Matched executable sizes were:

| Loader | Binary size | Delta from control |
| --- | ---: | ---: |
| gzip + read-all | 23,517,682 bytes | — |
| streamed gzip + gob | 23,518,002 bytes | +320 bytes |
| raw gob embed | 40,151,394 bytes | +16,633,712 bytes |

## Output checks and limits

The matched control and stream candidate had identical stdout, stderr and exit
status for Swift already-formatted and whitespace-edited supported properties,
an unsupported but valid import, a malformed type annotation, and a rejected
triple-quoted literal. Both malformed inputs returned their original bytes and
the same positioned diagnostics. On the larger corpus fixture, the full syntax
inspection JSON matched byte-for-byte. Python formatted, whitespace-edited and
malformed format inputs also matched at the CLI.

The raw gob variant matched valid small formatter output, but not Swift recovery:
`let answer: = 42` kept its original stdout in both builds and exited 2, while
the baseline reported `missing actor` and raw gob reported `unrecognized Swift
syntax`. The real-corpus `inspect --json` result differed too. Those results
are consistent with the missing SHA-keyed runtime profile, not evidence that
the raw grammar tables themselves were altered.

The small CLI fixture exercises the entire supported Swift formatter path;
the 27.8 KB corpus case measures parsing outside that narrow formatter shape.
The 206-blob matrix establishes grammar-load and re-encode parity, not parser
parity across all 206 languages. The CLI fixtures cover only the formatter's
current supported Swift scope. The malformed cases are direct loader checks,
not a substitute for the project's deferred focused tests. No product source,
tags or module files were changed.

## Integration path

The latest tagged GoTreeSitter release on 29 November 2026 is v0.58.0, released
20 November. Its loader still calls `ReadAllGzipWithSizeHint` before gob
decoding, and the documented public API remains `LoadLanguage(data []byte)`.
There is no released streaming-loader seam to adopt. See the [v0.58.0 release
notes](https://github.com/odvcencio/gotreesitter/releases/tag/v0.58.0),
[loader source](https://github.com/odvcencio/gotreesitter/blob/v0.58.0/load_language.go),
and [package API](https://pkg.go.dev/github.com/odvcencio/gotreesitter@v0.58.0).

A pruned local fork is technically possible by retaining the parser runtime,
runtime profiles and the required grammar packages while removing unused
blobs, corpus files and tests. The pinned module occupies 59 MiB and contains
206 grammar blobs. Even a pruned copy would become a maintained source fork
without a narrow public loader hook. No fork was added to the product. A
portable integration requires a released GoTreeSitter API that streams while
preserving the original blob hash and runtime profile.

## Reproduction pointers

The control and candidate build commands, [original measured stream patch](evidence/2026-11-29-swift-load/stream-load.patch),
[validated stream patch](evidence/2026-11-29-swift-load/stream-load-validated.patch),
[raw-gob patch](evidence/2026-11-29-swift-load/raw-gob-load.patch),
[`swift.Language()` harness](evidence/2026-11-29-swift-load/load_harness.go),
[measurement driver](evidence/2026-11-29-swift-load/measure_batch.py),
[recorded CSV](evidence/2026-11-29-swift-load/measurements.csv), and
[binary hashes/sizes](evidence/2026-11-29-swift-load/binaries.sha256) are
persisted in the [evidence README](evidence/2026-11-29-swift-load/README.md).
The exact measured executables remain in
`/Volumes/Data/tmp/prettiest-swift-load-20261129/`; the stream preview is
`prettiest-stream`. The formatter task and its acceptance boundary remain in
[M07-T09](../milestones/07-language-support/M07-T09-swift.md); this spike does
not expand that scope or authorize product implementation.
