# Binary performance attribution — 29 November 2026

## Finding

On this macOS ARM64 workload, Swift first-use time is mostly Swift grammar
loading, while Python project time is mostly strict parsing. The measured
formatter binaries provide version and layout evidence, but those inventories
do not explain their speed by themselves. The numerical attribution comes from
multi-run stage clocks and Go profiling; the exact shipped Prettiest binary has
one short, startup-focused sample as corroboration. Ruff's actual CLI trace
confirms its formatter path at a high level, but neither it nor Mach-O metadata
isolates a percentage of the cross-tool gap.

## Artifact identity and upstream source

| Artifact | Observed local identity | Provenance boundary |
| --- | --- | --- |
| `bin/resource-spikes/prettiest` | SHA-256 `e8cdcbf5797620517f9e7376b44f1f93b3ef272d0e0a4a24feaa4bba8a119886`; 23,517,682 bytes; arm64 Mach-O; Go 1.27.1; source revision `3caf336daeb2ececf23a31162eb9a7211ae4301a`, marked dirty; GoTreeSitter v0.57.0 | Embedded Go metadata establishes the build's reported version, module graph and VCS fields. It does not identify changed source bytes or prove toolchain/dependency authenticity. |
| Ruff | `ruff 0.17.5`; SHA-256 `1af9b4c19c81c8cc3ead3b71ad1d38f89a18d0e5ed8e39f7611a07977b23ea01`; arm64 Mach-O | Local version agrees with the official [0.17.5 release](https://github.com/astral-sh/ruff/releases/tag/0.17.5), which identifies commit [`c91de8a012cb87efe279b762020a0d28dd75ddb5`](https://github.com/astral-sh/ruff/commit/c91de8a012cb87efe279b762020a0d28dd75ddb5). |
| Xcode `swift-format` | `swift-format --version` → `6.4.4`; Xcode 27.2, build 27B52; SHA-256 `84e1f9e87a0f893eb23d70a25cf5bc065e11f3bbc80dde8e782cf4dd2b444783`; arm64 Mach-O | Upstream [604.0.0](https://github.com/swiftlang/swift-format/releases/tag/604.0.0) / commit `15d7877` is a relevant Swift 6.4 source-family reference. That tag's [Package.swift](https://github.com/swiftlang/swift-format/blob/604.0.0/Package.swift) pins SwiftSyntax 604.0.0; upstream [version guidance](https://github.com/swiftlang/swift-format/blob/main/README.md#matching-swift-format-to-your-swift-version) documents SwiftSyntax-aligned numbering and compatibility limits. The exact Xcode binary source revision and packaging changes are not embedded or proven. |

Full REA Evidence IDs, JSON, invocation records and limitations are in the
[REA evidence index](evidence/tuning-rea/README.md). The successful REA IDs are
Prettiest `ev_1bad33a12bf955d5c07e462928c0edf8cae461112b3168fd59783e4f0605cfbe`,
Ruff `ev_7a197659f0cdbedfc8af82f2f5a96e614902f0b99a97dc9d8d6ad38dddfd27d7`,
and swift-format `ev_343680a3a1e1222ba3f3fca6abebb4801b567ccfd13fceca9cc5df7decbabd57`.
The REA Mach-O records identify architecture, deployment/SDK versions, linker
and binary layout. Ruff's record includes a 194-entry symbol table; swift-format
has an empty exports trie. These are structural facts, not hotspot evidence.

## Measured costs

### Swift: cold grammar load dominates one-file startup

Nine fresh instrumented launches processed 54 already-formatted Swift property
files each. The first file in each launch had median timings of 84.42 ms in the
grammar getter, 10.78 ms in parser construction/policy setup, 2.21 ms in strict
parse, and 0.004 ms in edit discovery. The next 53 files summed to 0.01 ms
grammar lookup, 0.24 ms setup, 0.89 ms parse and 0.034 ms edits. This directly
shows that grammar initialization is paid once per process and then amortized.
The driver and per-file timings are in [stages.csv](evidence/tuning-stages/stages.csv).

In separate uninstrumented nine-sample CLI runs on the same supported Swift
scope, the one-file medians were Prettiest 103.54 ms / 117.55 MiB and
swift-format 13.26 ms / 10.61 MiB. For 54 files, they were 107.16 ms /
117.55 MiB and 30.28 ms / 11.09 MiB. This makes the cold one-file path about
7.8× slower by wall time; with 54 files the ratio falls to about 3.5× as the
grammar load is amortized. The per-case samples and workload notes are in
[swift-cli.json](evidence/tuning-stages/swift-cli.json).

Static disassembly of the Prettiest artifact shows `formatSwift` calling
`grammarruntime.Language`, `NewParser` and `ParseStrict`. The pinned
GoTreeSitter Swift wrapper selects `swift.bin`; its v0.57.0 loader
[reads and inflates the grammar before gob decoding](https://github.com/odvcencio/gotreesitter/blob/v0.57.0/load_language.go#L19-L74).
The source call record is [linked-calls.txt](evidence/tuning-stages/linked-calls.txt).
The earlier loader study identifies a 385,302-byte compressed blob and a
16,898,621-byte expanded gob stream, consistent with the startup cost. Its
scratch streaming variant cut first-use peak RSS by 20.4% while reducing wall
time only about 1%, so the dominant observed opportunity there was temporary
memory, not a large CPU reduction. See the [loader study](2026-11-29-swift-load-spike.md).

A bounded Time Profiler run on the exact binary and 17-byte Swift fixture
exported 150 sample rows; 111 had nonempty stacks and 89 top frames resolved to
Prettiest. Repeated stack symbols included gob decode, gzip decode and grammar
table construction, matching the source and stage evidence. The time window
was about 185 ms. Symbol hits are not weighted time percentages and this tiny
startup sample cannot rank steady-state functions. The sanitized extracted
records and raw scratch hashes are in
[prettiest-swift-small-profile.json](evidence/tuning-rea/prettiest-swift-small-profile.json).

### Python: strict parsing dominates warm project work

For the nine instrumented 54-file HTTPX launches, strict parsing summed to
about 71.96 ms median per process: 1.65 ms for the first file and 70.31 ms for
the next 53. Python syntax diagnostics/edits summed to 3.34 ms, and tree
printing summed to 5.21 ms. Grammar load and setup summed to about 3.26 ms and
2.27 ms. Therefore strict parsing is the clearest measured native optimization
target on this corpus, ahead of printer changes. The same clock overhead and
instrumented build limits noted in the [stage evidence](evidence/tuning-stages/README.md)
apply.

A separate 40-pass warm CPU profile attributed 41.22% cumulative CPU to
`gotreesitter.(*Parser).parseInternal`; `runtime.madvise` accounted for 19.59%
flat and `runtime.memclrNoHeapPointers` 18.24% flat. The process-lifetime
allocation profile recorded about 177.94 MB cumulative allocation, with large
sites in generalized-parser stack scratch. Cumulative call-tree values can
overlap; allocations include initialization and warmup. See
[CPU samples](evidence/tuning-stages/python-cpu.txt),
[cumulative CPU view](evidence/tuning-stages/python-cumulative.txt), and
[allocation profile](evidence/tuning-stages/python-alloc.txt).

On the matched 54-file HTTPX formatting check, the retained original Ruff
0.17.5 run measured 15.87 ms / 16.31 MiB versus Prettiest at 93.77 ms /
33.17 MiB. Inputs were output-matched; Ruff used one Rayon thread and disabled
its cache. These measurements compare complete CLI invocations and do not
assign the gap to a specific Rust function. The raw result is
[python54-final.json](evidence/resource-spikes/python54-final.json).

The original Ruff CLI trace on one checked fixture records `format_path`, then
`Printer::print`, and 12.16 ms total. At the identified source revision, the
[formatter entry](https://github.com/astral-sh/ruff/blob/c91de8a012cb87efe279b762020a0d28dd75ddb5/crates/ruff_python_formatter/src/lib.rs#L142-L150)
and [Rayon file traversal](https://github.com/astral-sh/ruff/blob/c91de8a012cb87efe279b762020a0d28dd75ddb5/crates/ruff/src/commands/format.rs#L118)
show that Ruff formats parsed Python through its AST-based formatter and can
parallelize file paths. Those source choices are plausible contributors, not a
measured decomposition of the time difference. The actual CLI trace is retained
in [ruff-trace.txt](evidence/tuning-stages/ruff-trace.txt).

## Evidence quality and limits

- The stage clocks are source-instrumented and each run starts a fresh process;
  the 40-pass CPU profile is warmed. These identify costs in the current Go
  implementation, not costs inherent to Go or Tree-sitter.
- The uninstrumented CLI runs include launch and I/O. The one-off
  [`prettiest-direct.json`](evidence/tuning-rea/prettiest-direct.json) runs are
  smoke observations and are not benchmark samples.
- An earlier large-fixture xctrace capture had no time limit, ran 85.443
  seconds before it was stopped, and produced only eight usable startup or
  scheduler samples before the child was killed. It is explicitly discarded
  for attribution; the result and limitation are retained in the
  [profile evidence](evidence/tuning-rea/prettiest-swift-small-profile.json).
- REA MCP tools were unavailable in this session; actual pinned REA CLI
  inspections completed for all three binaries. REA's Go inventory is build
  metadata only, while the Mach-O inventories are structural. Function-level
  conclusions above come from source/disassembly and profiling, not from those
  static inventories alone.
- The Swift CLI coverage is a narrow supported property subset, and the Python
  performance corpus is 54 matched HTTPX files. No claim is made about all
  Swift or Python documents, different host hardware, or editor-daemon latency.
