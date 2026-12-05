# Prettier and Prettiest in VS Code

Measured on 22 November 2026 in desktop VS Code 1.147.0 on macOS arm64.
Each case used an isolated profile and extension directory. Prettier for
VS Code 12.4.0 used its bundled Prettier 3.7.4. The local Prettiest
extension 0.0.1 used the verified JSON stream executable.

| Input | Extension | First format | Warm median | Peak host RSS | Peak Go server RSS | Peak combined RSS |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| npm CLI lockfile, 437,638 bytes | Prettier | 133 ms | 93 ms | 300 MiB | — | 300 MiB |
| npm CLI lockfile, 437,638 bytes | Prettiest | 77 ms | 64 ms | 257 MiB | 141 MiB | 361 MiB |
| Scaled lockfile, 2,300,041 bytes | Prettier | 484 ms | 417 ms | 551 MiB | — | 551 MiB |
| Scaled lockfile, 2,300,041 bytes | Prettiest | 762 ms | 739 ms | 274 MiB | 55 MiB | 328 MiB |
| Scaled lockfile, 24,779,026 bytes, one extra space | Prettier | 2.84 s | 3.01 s | 1,473 MiB | — | 1,473 MiB |
| Scaled lockfile, 24,779,026 bytes, one extra space | Prettiest | 5.19 s | 5.20 s | 544 MiB | 272 MiB | 726 MiB |

Every completed format on these inputs changed the buffer and matched
the same expected bytes. File names ended in `.json` without the
`package-lock.json` basename so both editors exercised their ordinary
JSON layout on the lockfile contents.

## Method

A temporary extension opened and displayed each document, selected the
profile’s configured default formatter, then timed VS Code’s
`editor.action.formatDocument` through application of the edits. Each
case used a fresh host. The two smaller inputs ran six requests, with
three seconds after open and 2.5 seconds after each reset of the unsaved
buffer. The 24.8 MB case used three requests and ten-second settling
intervals. That case removes one extra space near the end of a
previously formatted lockfile. The warm median omits the first request.
The command timing excludes the open and reset delays.

The open-and-show call took 49–126 ms across the smaller cases. On the
24.8 MB input it took 374 ms with Prettier and 392 ms with Prettiest.
Server analysis can continue after the call returns. Scroll and input
latency during background work were outside this measurement.

An external sampler recorded RSS and cumulative CPU about every 90 ms.
Combined RSS is the highest same-sample sum of the extension host and
the Prettiest Go server where present. Shared pages can be counted in
both processes. The renderer and other VS Code helpers are outside this
figure. Peaks are sampled lower bounds, especially for short operations.
The extension host includes VS Code and the profiling harness.

## CPU and follow-up

Across the six-request session after the initial open, including edits
and work between requests, sampled host plus server CPU on the real
lockfile was 1.47 s for Prettiest and 1.08 s for Prettier. On the
2.3 MB file it was 11.49 s and 3.39 s respectively. On that larger file,
approximately 5.89 s of Prettiest CPU fell within the formatting windows
and 5.60 s fell between them. Window boundaries are approximate at the
sampling interval.
The three-request 24.8 MB session consumed 31.88 s of CPU for Prettiest
and 12.50 s for Prettier, including both unsaved resets and work between
requests.

The small file uses Prettiest's ordinary whole-document parse path.
Eligible JSON from 1 MiB uses the streaming route. In Prettiest 0.0.1, a
large JSON edit schedules background analysis that calls the formatter with
`io.Discard`; the explicit format request runs the engine again.
Measuring a validation-only background path against these same editor
workloads would test how much of the between-request CPU can be removed.
[Request routing](../../internal/lsp/jobs.go:168) · [Large JSON worker](../../internal/lsp/large_json.go:275)

The real input is the checked-in npm CLI fixture. The scaled input
repeats real npm package values under distinct keys in a single
`packages` object. The performance numbers describe one local
session per case. [npm fixture](../../internal/format/testdata/json-fixtures/README.md) · [Scaled fixture method](../milestones/06-release/M06-T04-large-input.md)

Raw events, samples, workload files and the temporary runner are available
locally in [the profiling directory](/Volumes/Data/tmp/prettiest-editor-profile.ZgzRzo).

## Validation-only background analysis

Prettiest 0.0.2 keeps the same bounded object framing and RFC validation for
large JSON background work. It skips layout construction, rendering and output
comparison. Shapes outside the stream scope still use the ordinary JSON parser
for diagnostics. An explicit Format Document request uses the same printer
and compact edit path as 0.0.1.

The VS Code run used the same inputs, profile settings and timing harness.
Every updated format request produced the expected bytes.

| Workload | Version | Session CPU | Warm format | Peak combined RSS |
| --- | --- | ---: | ---: | ---: |
| 2.3 MB, six requests | 0.0.1 | 11.49 s | 739 ms | 328 MiB |
| 2.3 MB, six requests | 0.0.2 | 11.14 s | 792 ms | 308 MiB |
| 24.8 MB, three requests | 0.0.1 | 31.88 s | 5.20 s | 726 MiB |
| 24.8 MB, three requests | 0.0.2 | 30.11 s | 5.50 s | 754 MiB |

The sampled session CPU fell about 3% and 6% respectively. The warm
format command ran slower in these repeat sessions and memory moved in
different directions. Each version had one editor session per workload.
The sessions do not establish an editor latency or memory improvement.

To isolate background analysis, each version received the full `didOpen`
snapshot in three fresh stdio processes per input. Wall time runs through
the first diagnostics notification. Child CPU includes startup and shutdown.
All opens returned empty diagnostics as expected for valid input.

| Input | Diagnostics wall time, before → after | Server CPU, before → after |
| --- | ---: | ---: |
| 2.3 MB | 662 → 435 ms | 0.859 → 0.571 s |
| 24.8 MB | 5.47 → 3.84 s | 5.85 → 4.09 s |

Manual stdio runs also verified late syntax errors, ordinary JSON array
fallback, unchanged buffer reformatting, cancellation and stale requests.

[Validation path](../../internal/format/jsonstream/format.go) · [Background worker](../../internal/lsp/large_json.go)

## Prettier on V8

The bundled Prettier 3.7.4 JSON parser uses Babel's `parseExpression`
for the full document. It turns off token arrays, extra ranges, and
Babel comment attachment, then checks the AST for JSON syntax. Prettier
builds a layout document from that AST and renders it with an explicit
command stack and an early-exit line-fit check. The inspected 12.4.0
extension calls the formatter on request and trims its edit in-process.
No custom V8 heap flags or formatting worker pool appeared in the
installed code for this path.
[JSON parser](https://github.com/prettier/prettier/blob/3.7.4/src/language-json/parser-json.js)
· [Layout engine](https://github.com/prettier/prettier/blob/3.7.4/src/document/printer/printer.js)
· [Extension format path](https://github.com/prettier/prettier-vscode/blob/v12.4.0/src/PrettierEditService.ts#L422)

The bundled Prettier package was also run directly in Node 24.19.0
(V8 13.6.233.17) on the 2.3 MB fixture. All runs matched the expected
bytes. With one warm-up and five profiled formats per setting, the median
was 393 ms with normal V8 and 3.40 s with `--jitless`. This measures the
effect of the engine switch as a whole in standalone Node.
[V8 compiler tiers](https://v8.dev/blog/maglev)

In a separate nine-format default profile, about 10.5% of main-thread
samples were attributed to garbage collection. The document engine
accounted for 30%, Prettier core 26%, ESTree printing 23%, and the
Babel module 7%. The GC sample share excludes concurrent collection
work on other threads. An exploratory `--max-semi-space-size=16` run
increased observed GC events from 129 to 499. Median format time moved
from 386 to 393 ms and process peak RSS from 909 to 779 MiB. Each
setting had one instrumented process. These process figures are separate
from the editor RSS measurements.
[V8 collector](https://github.com/v8/v8/blob/main/docs/heap/garbage-collection.md)
· [Node young-generation tuning](https://nodejs.org/api/cli.html#--max-semi-space-sizesize-in-mib)

Prettiest bounds memory by framing and separately parsing object members.
The same input passed through 8,628 package entries. Each bounded parse
initializes its own parser runtime, including grammar lookup tables.
One instrumented CLI format allocated 1.33 GiB cumulatively. These
different work boundaries help explain why a low peak RSS can coexist
with more CPU work. The profiles do not isolate the cost of parser
initialization. [Member parser](../../internal/format/jsonstream/format.go:334)
· [Parser setup](../../internal/parse/parser.go:121)

## Go heap tuning in VS Code

Two isolated VS Code sessions ran the same 2.3 MB workload through
Prettiest 0.0.2, with six requests per setting and identical output.

| Go heap target | Warm Format Document | Session CPU | Peak Go RSS | Peak combined RSS |
| --- | ---: | ---: | ---: | ---: |
| `GOGC=100` | 712 ms | 9.86 s | 45 MiB | 316 MiB |
| `GOGC=400` | 667 ms | 7.68 s | 91 MiB | 351 MiB |

In this pilot, the larger target saved 6% of warm command time and 22%
of session CPU, with 35 MiB more sampled combined peak RSS. These are
single sessions on one workload. Raw Node and Go evidence is under
[the runtime profiling directory](/Volumes/Data/tmp/prettier-v8-profile.v8YYHC).

## Go parser allocation profile

A scratch build sampled allocations for one 2.3 MB CLI format with
`GOGC=100` and reproduced the expected bytes. Of approximately 1.33 GiB
allocated cumulatively, 49% was allocated directly in parser runtime
initialization. Rebuilding action and goto lookups accounted for about
385 MiB, and initial node and stack arrays accounted for about 279 MiB.
These are estimated allocation volumes over the run. Peak RSS and
format latency need separate before-and-after measurements.

[Parser setup](../../internal/parse/parser.go:121) · [Allocation profile](/Volumes/Data/tmp/prettiest-alloc-profile.OjiOKq/allocs.pprof)

## CLI optimization trials

Three fresh macOS arm64 processes per trial and input. Runs were
interleaved within each trial series, with stdout directed to the null
device. The default trials used `GOGC=100` and the default Go memory
limit. CPU is user plus system time. RSS is the formatted child process.

| Trial | 2.3 MB elapsed | 24.8 MB elapsed | 24.8 MB CPU | 24.8 MB peak RSS |
| --- | ---: | ---: | ---: | ---: |
| Flag-only candidate | 0.943 s | 8.57 s | 9.76 s | 17.3 MiB |
| Smaller scratch alone | 0.942 s | 8.40 s | 9.55 s | 17.2 MiB |
| One worker control | 0.946 s | 8.53 s | 9.68 s | 17.7 MiB |
| Two workers | 0.455 s | 3.74 s | 8.93 s | 18.0 MiB |
| Four workers | 0.500 s | 4.13 s | 14.78 s | 20.6 MiB |
| Reused parser lookups | 0.884 s | 7.77 s | 8.59 s | 17.3 MiB |
| Lookup reuse and smaller scratch | 0.885 s | 7.73 s | 8.55 s | 17.2 MiB |
| PGO | 0.896 s | 7.95 s | 9.10 s | 17.4 MiB |
| Two workers, lookup reuse and smaller scratch | 0.377 s | 3.17 s | 7.49 s | 18.0 MiB |
| Same combination with `--gc-percent=400` | 0.298 s | 2.60 s | 5.57 s | 30.1 MiB |

The smaller-scratch-only trial used 32 stack slots and 64 node slots
for small strict fragments. The lookup-reuse trial held action and goto
tables once per stream formatter instance. The combined lookup and scratch
trial used 16 stack slots and 32 node slots initially. The two- and
four-worker trials kept at most twice the worker count in flight and
published in source order. The PGO profile was trained on the real
438 KB fixture and the 2.3 MB sample. The 24.8 MB input was outside that
training set and shares the same package corpus.

All variants matched the expected 2.3 MB output in manual comparisons.
The two-worker and combined prototypes also matched the 24.8 MB reference
and returned the original bytes with exit 2 for a late syntax error.

The separate GC flag trial at 2.3 MB moved elapsed time from 0.952 to
0.904 s, CPU from 1.101 to 0.935 s, and peak RSS from 16.7 to 28.0 MiB.
The cgo-free `bin/prettiest` candidate contains the CLI flags. The parser,
worker and PGO variants are scratch builds.

[Runtime flag verification](../verification/runtime-tuning-2026-11-22.md)
· [Trial binaries, overlays and timing logs](/Volumes/Data/tmp/prettiest-tuning.sAZamp)

### Combined prototype in VS Code

The installed extension wrapper was copied to an isolated extension
directory with the combined prototype as its Go server. The trial used
two formatting workers, reused parser lookups, smaller initial buffers
and `GOGC=100`. All format requests returned the expected bytes.

| Input | Formatter | Warm format | Peak combined RSS | Session CPU |
| --- | --- | ---: | ---: | ---: |
| 2.3 MB | Prettier | 417 ms | 551 MiB | 3.39 s |
| 2.3 MB | Prettiest 0.0.2 | 792 ms | 308 MiB | 11.14 s |
| 2.3 MB | Combined prototype | 482 ms | 300 MiB | 10.48 s |
| 24.8 MB, one extra space | Prettier | 3.01 s | 1,473 MiB | 12.50 s |
| 24.8 MB, one extra space | Prettiest 0.0.2 | 5.50 s | 754 MiB | 30.11 s |
| 24.8 MB, one extra space | Combined prototype | 2.73 s | 718 MiB | 30.42 s |

The 24.8 MB prototype's first format took 3.48 s. The two later runs
took 2.86 and 2.59 s. Each row describes a single isolated session.
The Prettier and 0.0.2 rows are the earlier sessions in this report.
On these inputs the prototype reduced warm editor latency substantially
while session CPU remained above Prettier's. [Editor trial log](/Volumes/Data/tmp/prettiest-tuning.sAZamp/editor-trial.log)
