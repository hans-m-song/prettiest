# Formatter performance methodology

## Prettiest prints Go files with grouped imports twice

Prettiest parses a private AST, walks it for bounds and tag candidates, aligns
tags, and sorts imports in place. It passes that tree to `go/format.Node`.
Go 1.27.1 treats any grouped import declaration as potentially unsorted.
`Node` prints the AST to a temporary buffer, reparses it, sorts imports on
that copy, and prints again. The extra cycle protects callers that own an
AST. Prettiest already owns and sorts its AST. gofmt also sorts its private AST
and calls `printer.Config.Fprint` once for complete files.
[Prettiest Go formatter](../../internal/format/go.go#L38-L75) · [Go 1.27.1 format.Node](https://github.com/golang/go/blob/go1.27.1/src/go/format/format.go#L53-L90) · [Grouped import check](https://github.com/golang/go/blob/go1.27.1/src/go/format/format.go#L117-L132) · [gofmt processing](https://github.com/golang/go/blob/go1.27.1/src/cmd/gofmt/gofmt.go#L238-L270) · [gofmt complete-file printing](https://github.com/golang/go/blob/go1.27.1/src/cmd/gofmt/internal.go#L94-L110)

Two scratch CLI builds from checkout `3caf336` used Go 1.27.1 with CGO
disabled. The variant used an overlay to substitute direct printer invocation
with gofmt's pinned printer settings, including its private number-normalization
mode bit. The builds used the same formatter checks, tag pass, and output writer.
The benchmark interleaved 30 fresh-process stdin/stdout measurements per
fixture and tool after three warmups, with an output comparison.

| Input | Original median | One pass median | gofmt median |
| --- | ---: | ---: | ---: |
| Go standard-library printer (42,604 bytes) | 5.65 ms | 4.49 ms | 4.12 ms |
| Go standard-library HTTP server (139,414 bytes) | 12.48 ms | 8.50 ms | 7.23 ms |
| Generated tagged structs, no imports (39,584 bytes) | 4.55 ms | 4.53 ms | 3.62 ms |

One pass eliminated 76% of the measured gap on each standard-library file.
The two Prettiest builds produced identical bytes on all three inputs. Their
tagged output differs from gofmt because of Prettiest's alignment pass.
The no-import case supports the grouped-import explanation. The private
printer mode is a toolchain dependency in the experiment. A production proposal
would need to account for numeric literals, comments, build tags and upgrades.
[Scratch benchmark and results](/Volumes/Data/tmp/prettiest-go-printer.vHKUfr/results.json)

## JSON spends heavily on tree construction

The measured Prettier 3.10.1 artifact uses Babel's expression parser for
`--parser json`, with token collection disabled. It checks the expression
tree for JSON-compatible shapes, wraps it as `JsonRoot`, and feeds the ESTree
printer. Prettier itself still builds and renders a layout document.
Prettiest uses a recoverable, token-preserving CST, compacts the selected tree,
validates its stricter JSON policy, and builds and renders its layout document.
The clearest architectural difference is the representation and publication of
the parse tree. The measured data does not assign relative cost to Prettier's
individual stages.
[Exact release Babel bundle](/Volumes/Data/tmp/prettiest-real-cli.DSBC2J/reference/package/plugins/babel.mjs) · [Prettier parser source](https://github.com/prettier/prettier/blob/3c329a708d715932b7a71195f6bb20a2feac2db5/src/language-json/parse/json.js#L7-L70) · [Prettier core](https://github.com/prettier/prettier/blob/3c329a708d715932b7a71195f6bb20a2feac2db5/src/main/core.js#L27-L48) · [Prettiest formatting](../../internal/format/format.go#L30-L52)

The 437,638-byte npm lockfile produced equal output and took 169.13 ms
in Prettiest versus 126.07 ms in Prettier. Over 25 repeated instrumented
in-process calls to Prettiest, cumulative allocations averaged 266,472,821
bytes per call (254 MiB). The allocation profile attributed 24.38% of sampled
allocation bytes directly to tree compaction, and 24.17% to growing the node
slice. Compaction copies nodes and child slices. The recovery stack's
`push` accounted for 6.04%. These percentages describe sampled allocated
bytes across the profile, with setup included.
[CLI results](/Volumes/Data/tmp/prettiest-real-cli.DSBC2J/results.json) · [Allocation profile](/Volumes/Data/tmp/prettiest-lockfile-alloc.nH3OBL/json.pprof.allocs) · [Tree compaction](../../internal/parse/recovery.go#L161-L249) · [Node storage](../../internal/parse/parser.go#L645-L651)

The pinned Tree-sitter runtime uses inline representations for eligible
small leaves, a bounded stack-node free list and a subtree pool. It publishes
the selected root into a tree. These are concrete differences from Prettiest's
growing node slice, per-node stack allocations and final compaction. Its
reference-counting and ownership model differs from Go's. Suitable experiments
include bounded sizing or slabs for node storage and fewer copies during
publication, with immutable snapshots and incremental reuse preserved.
An earlier compaction-sizing experiment lowered allocations 19.1% on its own
fixture. It did not isolate a wall-time gain.
[Tree-sitter stack](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/stack.c) · [Tree-sitter subtree representation](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/subtree.c) · [Tree-sitter publication](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/parser.c#L2235-L2250) · [Earlier sizing profile](../milestones/06-release/profiling-2026-11-17.md)

## Pools and arenas

- **File workers.** gofmt runs independent file jobs under a semaphore weighted
  by input bytes and serializes reporting in input order. Prettiest traverses
  its CLI inputs serially and has one LSP formatting worker. A bounded worker
  pool is a batch throughput or concurrent-request experiment. The benchmark
  supplies one file per process. Worker reuse cannot remove its parser or printer
  work, and parallel jobs multiply live memory.
  [gofmt sequencer](https://github.com/golang/go/blob/go1.27.1/src/cmd/gofmt/gofmt.go#L99-L166) · [CLI loop](../../cmd/prettiest/format.go#L116-L151) · [LSP worker](../../internal/lsp/server.go#L172-L185)
- **Scratch pooling.** The Go printer already uses `sync.Pool` and discards
  printer buffers above 64 KiB. Prettier's process and Prettiest's fresh CLI
  launches each get a fresh heap. Pooling temporary Go buffers across requests
  is most relevant to batches and LSP, with capacity caps and no references
  retained to document contents or live trees. A parser-local free list can also
  reuse scratch allocations within one large fresh request.
  [Go printer pool](https://github.com/golang/go/blob/go1.27.1/src/go/printer/printer.go#L1325-L1359) · [sync.Pool](https://pkg.go.dev/sync#Pool) · [Immutable tree ownership](../../internal/syntax/tree.go#L34-L48)
- **Arenas.** The existing parser node slice already uses index-based storage.
  Ordinary Go slices or fixed-size slabs can isolate scratch lifetimes from
  published tree lifetimes and reduce backing-array growth. An arena alone
  does not remove tree-copy work. Go's experimental arenas API is on hold and
  carries manual lifetime and concurrent-use constraints. It has no measured
  benefit here.
  [Go arenas proposal](https://github.com/golang/go/issues/51317) · [Experimental arena contract](https://github.com/golang/go/blob/go1.27.1/src/arena/arena.go)

## JSON scratch node storage trial

The scratch builds used Go 1.27.1 with CGO disabled and the formatting source
at `3caf336`. The first variant reserved `len(source)/4` nodes, clamped to
256–131,072. The second allocated typed Go slices in fixed blocks of 1,024
nodes as the parser appended nodes. Both kept compaction and the published
tree representation. A follow-up varied the block size.

The benchmark interleaved 12 fresh CLI runs per fixture and variant after
three warmups. It read stdin from a file, sent output to the null device, and
took each process's peak RSS from macOS `wait4`. A separate capture checked
stdout, stderr, and exit status. The in-process figures are medians of three
processes, each measuring 20 formatter calls on the large inputs after three
warmups. Cumulative allocations come from the change in `TotalAlloc`.

| Input and metric | Baseline | Bounded reservation | 1,024-node slabs |
| --- | ---: | ---: | ---: |
| Grammar JSON CLI time | 107.82 ms | 105.32 ms | 103.18 ms |
| Grammar JSON peak RSS | 55.38 MiB | 60.38 MiB | 50.65 MiB |
| Grammar JSON allocations per call | 157.38 MiB | 135.01 MiB | 126.51 MiB |
| npm lockfile CLI time | 167.25 ms | 162.58 ms | 156.53 ms |
| npm lockfile peak RSS | 106.45 MiB | 107.37 MiB | 78.16 MiB |
| npm lockfile allocations per call | 254.13 MiB | 217.94 MiB | 205.39 MiB |

The larger slabs incurred 0.187 MiB of cumulative allocation per call on the
21-byte malformed input, up from 0.111 MiB. Warm lockfile time was 111.71 ms
for baseline, 106.09 ms for reservation and 110.08 ms for slabs. That run's
clearest improvement was resource use, with a more modest CLI latency change.
The reservation also occurs at parser initialization, ahead of the unchanged
snapshot shortcut. A production reservation would need to defer that work.
[First trial samples](/Volumes/Data/tmp/prettiest-json-storage.IUVQX9/results.json) · [Benchmark driver](/Volumes/Data/tmp/prettiest-json-storage.IUVQX9/benchmark.py)

### Follow-up with 256-node slabs

| Input | Baseline CLI / peak RSS / allocations | 256-node slabs CLI / peak RSS / allocations |
| --- | --- | --- |
| Prettier package JSON | 5.36 ms / 11.20 MiB / 4.435 MiB | 5.35 ms / 11.12 MiB / 3.944 MiB |
| Grammar JSON | 111.20 ms / 55.50 MiB / 157.39 MiB | 108.93 ms / 51.15 MiB / 126.61 MiB |
| npm lockfile | 168.02 ms / 106.45 MiB / 254.12 MiB | 161.10 ms / 78.06 MiB / 205.65 MiB |
| Tiny malformed JSON | 2.09 ms / 6.27 MiB / 0.111 MiB | 2.12 ms / 6.16 MiB / 0.111 MiB |

The smaller slabs kept the large-file memory gains and avoided the extra
allocation on tiny malformed JSON. All variants agreed on format output,
diagnostics and exits for the four inputs. A manual edit inspection matched the
accepted binary's fresh and incremental tree dumps, with two reused subtrees
covering 13 bytes. The candidate overlay built and passed `go vet` for the
parser and CLI. The measurements cover the scratch variant on these fixtures.
The scratch slab implementation also introduces a flattening copy on the
strict parse path. An implementation batch should keep slab storage scoped to
recovery scratch, retain current tree publication, and measure fresh and
incremental behavior before acceptance. The accepted binary checksum remained
`8266aca738b2507f23bcb96667fb234b7f69a044045727a6749631c722a55bc0`.
[Follow-up samples](/Volumes/Data/tmp/prettiest-json-storage.IUVQX9/results-tuned.json) · [Follow-up driver](/Volumes/Data/tmp/prettiest-json-storage.IUVQX9/benchmark-tuned.py)
