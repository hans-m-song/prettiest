# Why language engines slow down unrelated formatting

This follow-up compares the formatter-only control and the macOS ARM64 research builds from the [standalone language intelligence study](2026-11-24-standalone-language-intelligence.md). The first table measures the effect of adding each engine's command import and dispatch on fresh processes with warm filesystem caches. Source, input, formatter options and expected bytes were held fixed. A command such as help never calls the provider, but Go initializes imported packages before entering main. [Go initialization rules](https://go.dev/ref/spec#Program_initialization_and_execution)

| Linked command | Help, ms | Help peak RSS, MiB | 438 kB lockfile, ms | Lockfile peak RSS, MiB |
|---|---:|---:|---:|---:|
| Formatter control | 3.69 | 9.03 | 162.86 | 81.59 |
| Terraform LS | 7.88 | 19.73 | 173.99 | 96.20 |
| Native TypeScript | 8.13 | 19.22 | 173.03 | 96.33 |
| gopls | 14.98 | 31.98 | 179.90 | 197.50 |
| golangci-lint | 37.76 | 54.09 | 202.03 | 148.00 |
| All linked | 44.05 | 68.31 | 208.37 | 241.17 |
| All linked, two initializers deferred | 28.29 | 57.76 | 193.32 | 143.12 |

Each entry is a median over 16 help launches or nine lockfile runs per binary, after one warm-up per case. Order was shuffled each round with a fixed seed. Each measured process produced the reference bytes and expected exit status. Peak RSS is the operating system's per-process high-water mark. The single-engine rows share dependencies, so adding their individual deltas would double-count work. Deep Thought independently recomputed all 42 wall-time, CPU and RSS medians and flagged a dependency-version difference between the original control and the engine builds.

The full executable spent about 40 ms more than the control on help and 46 ms more on a lockfile format. Their similar absolute costs, alongside the earlier unchanged warm-editor format timings, indicate a large fixed cost paid once per process. The figures alone do not attribute every remaining millisecond of formatting or imply a cold-disk startup time. The Go editor's 100 MB heap ballast explains much of the high memory use on real formatting. Allocation and physical residency differ. Help in the gopls-only build consumed 32 MiB at peak. Deferring the allocation preserves its intended behavior when starting a Go editor cache. [Pinned gopls source](https://github.com/golang/tools/blob/gopls/v0.24.0/gopls/internal/cache/cache.go)

## Why costs remain after deferring the two initializers

Import-graph inspection connected golangci-lint's commands to the formatter's colored-diff renderer, which imports Chroma's general-purpose lexer and style registries. The formatter calls this generic entry point with exactly three constant names: diff, terminal and native. The Go modernize analysis package is reachable through both golangci-lint's analyzer registry and gopls settings. Removing only one importer would leave it in the full executable. The golangci-lint command also directly imports the JSON schema validator. [Colored diff call site](https://github.com/golangci/golangci-lint/blob/v2.14.0/pkg/goformat/runner.go) · [Chroma highlighter](https://github.com/alecthomas/chroma/blob/v2.27.0/quick/quick.go)

With both previously identified initializers deferred, three traced launches still initialized 785 packages with trace records. The median sum was 18.37 MB allocated, 151,707 allocations and 16.52 ms of reported package-initialization clocks. The control recorded 63 packages, 0.78 MB, 3,022 allocations and 0.71 ms. These traced allocation totals differ from peak RSS and the clocks exclude launcher and loader costs. All six processes returned the same 107 output bytes on the small JSON fixture.

## Two improvements within one executable

1. **Load only the resources used by colored diffs.** A scratch replacement uses Chroma's upstream diff lexer XML, native style XML, token coalescer and terminal formatter. It initializes the lexer and style on the first colored diff. This removed the general lexer and style packages from the startup trace. Those packages had allocated 4.67 MB across about 71,000 allocations in one trace. A real file through golangci-lint fmt with colored diffs returned the same exit code and all 293 output bytes, including ANSI color escapes. On the 81-file Go fixture the specialized build returned the original three structured lint findings.
2. **Extract constant analyzer documentation during the build.** The pinned modernize package makes 30 initialization-time calls to MustExtractDoc on the same embedded doc.go. Each call parses Go comments to produce a constant string. The scratch generator runs the pinned extractor and substitutes its output. The modernize package's trace dropped from 3,687,576 allocated bytes and 1,529 allocations to 9,576 bytes and 59 allocations. The resulting gopls api-json output matched all 325,185 bytes of the reference, including analyzer documentation. Deep Thought also matched all 30 generated strings to the corresponding entries in the 248-analyzer API inventory. The generated values must be regenerated from the same pinned source on dependency updates. [Pinned extractor](https://github.com/golang/tools/blob/24a65270771e/internal/analysis/analyzerutil/extractdoc.go)

### End-to-end intervention measurements

The second interleaved run compared both changes with the original, matched-graph and earlier deferred controls. Each row uses the same 16 and nine repetitions and byte/exit checks as the first table. Help measures startup to process exit. CPU is process user plus system time and can exceed wall time when goroutines execute concurrently.

| Build | Help, ms | Help CPU, ms | Lockfile, ms | Lockfile CPU, ms | Lockfile peak RSS, MiB |
|---|---:|---:|---:|---:|---:|
| Original formatter | 3.60 | 3.16 | 166.90 | 221.82 | 81.45 |
| Formatter, whole-portfolio module versions | 3.78 | 3.18 | 170.20 | 224.25 | 81.62 |
| All engines eagerly linked | 46.27 | 62.24 | 213.60 | 238.28 | 241.44 |
| Defer Go cache ballast and password dictionaries | 30.36 | 35.85 | 194.60 | 279.51 | 143.84 |
| Also specialize colored diffs | 24.73 | 28.17 | 192.64 | 260.28 | 138.45 |
| Also precompute analyzer documentation | 23.32 | 26.61 | 188.78 | 264.30 | 148.98 |
| Formatter carrying gopls as an unexecuted resource | 3.68 | 3.17 | 169.41 | 227.17 | 81.33 |

Relative to the eagerly linked build, all four interventions together saved 22.95 ms on help and 24.82 ms on the lockfile. The final build still took 19.54 ms longer on help and 18.58 ms longer on formatting than the matched-graph formatter. Peak RSS and total format CPU did not decrease monotonically. The fastest linked variant had a 10.53 MiB higher group median than the colored-diff-only refinement, but used less memory in five of nine paired rounds. The median paired difference was −1.42 MiB, so the direction of that memory effect is unresolved. The data support a startup and elapsed-time improvement. Heap profiles and repeated GC traces would be needed to attribute that memory difference. In particular, the ballast was intended to change garbage collection behavior.

## Keeping the formatter's import graph small

A separate build shipped gopls v0.24.0 as 42,372,098 bytes of embedded data. The distribution was 63,608,306 bytes, with the byte-identical original formatter as its control. Plain formatting never extracted or ran gopls. Warm LSP formatting after an edit measured 11.07 ms for the control and 11.01 ms with the payload across five sessions each. Initialization round trips measured 3.03 and 3.10 ms. The helper successfully returned Add through an LSP document-symbol request. A private writable gopls index directory and the Go toolchain were available.

First use had a substantial cost. The prototype extracted the executable into a new private directory each time. Across nine samples, extraction alone took 90.60 ms. A second probe timed a real go-to-definition operation through process exit. Across five paired launches after warm-up, direct gopls took 110.87 ms and the freshly extracted helper took 566.81 ms. All 12 replies, including warm-ups, were byte-identical and pointed to the correct declaration. To isolate the penalty, a third probe wrote the same binary to a new directory and ran it twice against the same warm project and gopls index. Median write time was 92.06 ms, first execution after the write was 466.82 ms, and reuse of the very same file was 110.43 ms. First execution includes the semantic request. This isolates a first-execution effect on this host; attributing it to a particular macOS or security subsystem would require additional instrumentation.

This option provides one file to distribute, then creates another executable on disk. An immutable, versioned helper cache could amortize extraction and first execution; only reuse of an already-written helper was measured. A production cache would need safe publication across simultaneous starts, artifact verification and update handling. The benchmark covers one gopls helper on macOS ARM64. Full-portfolio helper size, peak process-tree memory during semantic work, signed release behavior, cold storage and other platforms are open.

## Recommendation

For a strict one-executable runtime, defer the optional Go cache and lint dictionary setup, specialize the colored-diff dependency, and generate constant analyzer documentation with the pinned upstream extractor. Prefer upstreamable changes and repeat the same comparisons on dependency updates. For a thin formatter that ships one file but can execute a private helper, the gopls experiment recovered formatter baseline performance. Reuse the extracted helper across sessions and keep the running server alive across edits; a fresh extraction on every operation incurred a much larger penalty than any linked variant's startup. These measurements prioritize dependency initialization and process lifetime ahead of SIMD, GPU or general-purpose pooling. No production source was edited.

The [measurement and source archive](evidence/2026-11-24-engine-startup.tar.gz) contains the individual samples, package traces, source transformations, provider probes, method notes and reference checks. The [previous source archive](evidence/2026-11-24-language-intelligence-sources.tar.gz) supplies the frozen base.
