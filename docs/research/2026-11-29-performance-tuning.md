# Window sizes, concurrency and upstream performance, 29 November 2026

## What this pass covers

This research compares fresh processes on one ten-core Apple M4, Darwin ARM64, with Go 1.27.1. Prettiest is the CGO-disabled working-copy candidate with SHA-256 `e8cdcbf5797620517f9e7376b44f1f93b3ef272d0e0a4a24feaa4bba8a119886`. Only research harnesses and scratch overlays changed. Peak resident set size (RSS) is the first criterion on millisecond-scale workloads. The report also flags time ratios above 2×. Timing includes startup; CPU is user plus system time; process RSS excludes filesystem caches and may omit GPU-managed memory. Upstream versions include Ruff 0.17.5, swift-format 6.4.4 and gofmt 1.27.1. These are finite searches on a shared machine. Small differences and exact fastest counts need independent replication on the deployment hardware.

## Engineering decisions

- Keep the ordinary CPU path for individual files. The tuned byte-search experiments yield small, workload-dependent whole-format changes. A GPU-resident bulk pipeline is a separate workload requiring its own input ownership and crossing-cost measurements.
- The previously measured Swift streaming decoder reduced first-use memory from about 117 to 93 MiB with a roughly 1 ms timing change. Prioritize validating that dependency change across grammars. Build-time table layout is a further latency hypothesis. Preserve the existing grammar identity, malformed-input semantics and resource limits when evaluating a build-time table layout.
- Target Python strict parsing, especially scratch allocations and repeated full-tree construction. Benchmark changed sources and lint diagnostics together. Native parser pooling and faster E722 rule traversal made little difference on their own.
- Keep project worker settings workload-specific. Go moves close to gofmt with modest memory growth. More Python workers reduce latency at a much larger RSS cost, and increasing the pool again can slow the run down. GOGC=200 is a promising short-lived Python CLI setting. It still needs measurement on mixed-language workloads and long-running editor sessions before becoming a default.

## Actual formatter SIMD

We swept 16, 32, 64, 128 and 256-byte search windows in the streaming JSON formatter. One implementation invokes Go's standard byte-search routine for the quote and backslash. The other uses one ARM64 NEON pass to compare against both. Both preserve the existing cancellation-poll boundary. All ten variants matched Prettier on each of four inputs. The fused implementations also matched the original binary's exact stdout, stderr and status on 242 distinct valid, malformed, truncated and boundary-aligned inputs. [Go byte-search source](https://github.com/golang/go/blob/go1.27.1/src/internal/bytealg/indexbyte_arm64.s) · [Implementations, fixtures and measurements](evidence/tuning-scanner/README.md)

The wide search produced different winners across inputs. We repeated the existing scalar path and both 256-byte variants for eleven rounds. Median peak RSS stayed within 0.15 MiB of the control on each input.

| Real formatting wall time, ms | Existing scanner | Go dual search | Fused NEON |
| --- | ---: | ---: | ---: |
| npm CLI lockfile | 138.08 | 141.90 | 138.44 |
| VS Code lockfile | 191.90 | 203.44 | 193.29 |
| Both lockfiles in one object | 148.61 | 146.85 | 145.50 |
| Generated long strings | 62.11 | 61.34 | 61.42 |

Across 40 warm runs on the combined lockfile object, only 0.87 of 10.47 sampled CPU seconds (8.31%) were on stacks inside the complete string-framing routine. Quote lookup is just part of that routine. This is a CPU-work bound on this profile; scheduling and overlapping workers preclude using it directly as a wall-time bound. [Full formatter profile](evidence/tuning-scanner/format-profile.txt) · [String-framing profile](evidence/tuning-scanner/string-profile.txt)

The real-file results do not justify maintaining a new platform-specific scanner. The earlier quote-count comparison answered a much narrower question than an end-to-end formatter comparison. [Confirmation samples](evidence/tuning-scanner/confirm.json)

## Metal and CPU quote counting

We compared two GPU kernels on the physical M4, varying per-thread byte windows, concurrent disjoint partitions and whether the source already occupied a shared Metal buffer. The second kernel uses contiguous vector loads and a SIMD-group reduction. The follow-up swept supported threadgroup widths from 32 through 512 and repeated the selected configurations separately. Every implementation counted the same bytes against a scalar oracle. These timings measure counting only. The integrated scanner measurements above bound their relevance to the product. [Detailed Metal sweep](2026-11-29-metal-windows.md) · [Implementation](evidence/tuning-gpu/metal_sweep.swift) · [Cross-check against the scalar oracle](evidence/tuning-gpu/results/audit-summary.json) · [Apple threadgroup sizing](https://developer.apple.com/documentation/metal/calculating-threadgroup-and-grid-sizes)

| Preselected configuration, independent 101-sample repeat | Direct Go SIMD | Go pool | Resident Metal | Metal with upload |
| --- | ---: | ---: | ---: | ---: |
| npm lockfile, 437,638 bytes | 6.80 µs | 6.94 µs (1 worker) | 178.50 µs (2) | 171.25 µs (1) |
| Synthetic 32 MiB, repeated lockfile bytes | 563.74 µs | 332.10 µs (4 workers) | 547.75 µs (4) | 1,370.75 µs (4) |

Each GPU column reports the configuration selected for that transfer mode before confirmation, so the columns can differ in worker count and kernel geometry. On 32 MiB resident Metal was within 3% of direct Go SIMD. Four Go workers finished in 332 µs. The selected upload configuration retained 33,816,576 bytes for input and partial results; its median copy alone was 764 µs. After fixing autoreleased command objects that accumulated between samples, final process high-water RSS across the shortlisted GPU configurations was 14.55 MiB on npm and 141.78 MiB on 32 MiB. Those totals include the host and do not isolate device residency. Directly filling shared storage could avoid that copy, but resident timing excludes provisioning and filling buffers. No GPU formatter or lint engine was benchmarked. [Final Metal confirmation](evidence/tuning-gpu/results/metal_synthetic_32m_winner_repeat.json) · [Final CPU confirmation](evidence/tuning-gpu/results/cpu_synthetic_32m_winner_repeat.json)

## File-worker counts

We swept 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 12 and 16 workers on real CLI report operations with one excluded warmup and five randomized rounds. The CLI experimental path reads and formats files in parallel, emitting changed paths in input order. The timed 868-file Go check found two changes. All 868 formatted files matched gofmt individually. All 54 HTTPX Python inputs matched Ruff individually. Baseline and scratch binaries were separately identified and rebuilt as described in the [worker evidence](evidence/tuning-workers/README.md).

| Workers, scheduler default | Go peak RSS, MiB | Go wall, ms | Python peak RSS, MiB | Python wall, ms |
| --- | ---: | ---: | ---: | ---: |
| Current serial CLI | 24.12 | 572.02 | 37.73 | 120.89 |
| 1 | 23.66 | 598.71 | 35.09 | 107.20 |
| 2 | 27.20 | 337.70 | 49.16 | 94.02 |
| 3 | 29.62 | 278.97 | 56.81 | 62.92 |
| 4 | 30.66 | 255.26 | 66.61 | 65.07 |
| 5 | 33.27 | 282.88 | 76.23 | 71.56 |
| 6 | 34.72 | 206.19 | 86.36 | 58.92 |
| 7 | 36.84 | 194.66 | 71.09 | 72.86 |
| 8 | 40.88 | 179.85 | 91.22 | 65.80 |
| 9 | 44.44 | 176.29 | 71.94 | 67.22 |
| 10 | 45.58 | 187.81 | 103.39 | 71.58 |
| 12 | 49.94 | 178.67 | 111.94 | 54.19 |
| 16 | 58.02 | 191.29 | 119.14 | 62.61 |
| Original tool, default | 70.59 | 163.40 | 27.09 | 14.28 |

On Go, three workers were the lowest measured uncapped count inside 2× of gofmt on this run. The previous four-worker run also stayed inside 2×. Eight and nine workers approach gofmt time, but raise RSS and total CPU. On Python, increasing worker count alone did not reach 2× of Ruff and the larger pools consumed much more memory. [Raw worker samples](evidence/tuning-workers/sweep.csv)

An independent eleven-round repeat compared the current CLI, two, three, four and eight workers, and original gofmt on the same 868 files, verifying both changed paths on every run. Three workers used **29.19 MiB / 844.84 ms CPU / 243.25 ms wall**. Original gofmt used **68.45 MiB / 925.50 ms CPU / 128.45 ms wall**. Three workers were again the lowest measured count within 2× upstream elapsed time (1.89×), using 43% of its peak RSS. Two workers took 316.71 ms (2.47×). Four used 30.30 MiB and took 216.48 ms. This supports three as a resource-conscious opt-in starting point for this project shape. [Independent repeat](evidence/tuning-workers/go-confirm.csv)

## Python formatting on a second corpus

We inspected all 317 real Python files in 17 packages of Homebrew CPython 3.14.8 (4,477,800 bytes). Only 15 original files produced identical formatted bytes in both tools. After Ruff normalization, 281 were unchanged in both. We then removed whitespace around one assignment in eligible normalized copies. Both tools individually restored the same original bytes on 265 of 267 edited files. The performance table uses those 265 changed files (3,209,905 bytes) and validates every changed path in the native report. The timed Ruff silent check validates the batch exit status, supplemented by the individual byte comparisons above. It measures multi-file change detection, including parsing and discovering edits. Disk writes are outside the comparison. The 265-file corpus extends the evidence beyond checks on already-clean files. [Manifest and per-file parity](evidence/tuning-workers/changed-manifest.json) · [Unnormalized coverage](evidence/tuning-workers/stdlib-manifest.json)

| Changed-file check | Peak RSS, MiB | CPU, ms | Wall, ms |
| --- | ---: | ---: | ---: |
| Current native CLI | 102.84 | 574.08 | 542.70 |
| Native serial, GOMAXPROCS=2 and GOGC=200 | 97.50 | 546.84 | 531.54 |
| Native two workers / two processors, GOGC=200 | 119.98 | 604.36 | 326.98 |
| Native three workers / three processors, GOGC=200 | 139.95 | 657.60 | 247.87 |
| Native four workers / four processors, GOGC=200 | 156.44 | 783.69 | 240.27 |
| Native eight workers / eight processors, GOGC=200 | 218.84 | 1070.31 | 246.71 |
| Ruff one thread, cache disabled | 28.14 | 58.43 | 60.34 |
| Ruff default threads, cache disabled | 48.59 | 90.61 | 21.71 |

Three workers used 16.49 MiB less RSS and 126.09 ms less CPU than four, at a cost of 7.60 ms elapsed. Four workers improved native time over the current CLI while using about 54 MiB more RSS. Eight used another 62 MiB and took longer. Ruff remained about 11× faster than the four-worker configuration. The 281-file normalized comparison also favored Ruff. [Changed-file measurements](evidence/tuning-workers/changed.csv) · [Normalized measurements](evidence/tuning-workers/stdlib.csv)

## Where Swift and Python spend time

REA inspected the compiled Go artifact and both upstream Mach-O binaries. Disassembling the same native candidate independently shows calls from the Python and Swift paths to runtime.Language, NewParser and ParseStrict, and calls inside LoadLanguage to ReadAllGzipWithSizeHint and the gob decoder. A bounded Instruments recording of the shipped native binary also captured gob decoding, decompression and grammar transition compaction on live stacks. Its 111 nonempty backtraces corroborate execution. The quantitative costs below come from repeated measurements. [Binary investigation](2026-11-29-binary-performance.md) · [Selected linked calls](evidence/tuning-stages/linked-calls.txt)

Nine separately launched, instrumented native CLIs each processed 54 files per language. Swift inputs were short, supported property declarations. Python inputs were the 54 HTTPX files with equal output. Times below are medians of per-launch stage totals. The second column for each language is summed across its remaining 53 files. The first Python file differs in size and content from later files. [Clock locations, driver and profiles](evidence/tuning-stages/README.md)

| Stage, ms | Swift first | Swift next 53 | Python first | Python next 53 |
| --- | ---: | ---: | ---: | ---: |
| Grammar getter | 84.42 | 0.01 | 3.26 | 0.01 |
| Parser construction, policy and cancellation setup | 10.78 | 0.24 | 2.14 | 0.13 |
| Strict parse | 2.21 | 0.89 | 1.65 | 70.31 |
| Swift edits or Python syntax diagnostics | 0.004 | 0.034 | 0.027 | 3.314 |
| Python formatting of the parsed tree | — | — | 0.036 | 5.171 |

The native Swift grammar is stored as a 385,302-byte compressed blob that expands to a 16,898,621-byte gob stream on first use. On a single supported file the end-to-end native comparison took 103.54 ms / 117.55 MiB versus swift-format at 13.26 ms / 10.61 MiB. At 54 input files the numbers were 107.16 ms / 117.55 MiB versus 30.28 ms / 11.09 MiB. Subsequent native files amortize grammar initialization. The native CLI supports a narrow Swift formatting subset; the Swift scaling sample is synthetic and within that subset. The independent streaming-decoder spike reduced startup RSS, leaving most first-use CPU cost intact. [Grammar loader study](2026-11-29-swift-load-spike.md) · [CLI samples](evidence/tuning-stages/swift-cli.json)

On Python, the strict parser remains costly across a project. The warm profile attributed 41.2% of process CPU cumulatively to ParseStrict. The runtime also spent 19.6% flat in madvise and 18.2% flat clearing memory in that profile. Cumulative figures may overlap other samples. The largest individual allocation sites included generalized-parser stack scratch. These observations explain why optimizing only the printer or the byte-count kernel misses much of the cost. They measure this implementation and corpus, not an inherent cost of Go. [CPU attribution](evidence/tuning-stages/python-cumulative.txt) · [Allocated space](evidence/tuning-stages/python-alloc.txt)

The shipped Ruff binary reports commit `c91de8a012cb87efe279b762020a0d28dd75ddb5`. At that revision, its formatter parses Python to an AST and token stream, derives trivia ranges, formats the AST and prints the result. The project CLI uses Rayon to distribute file paths. Its E722 checker receives an exception handler, optional type and statement body from the AST visitor. These specific differences in work organization are plausible contributors. The measurements above attribute time inside Prettiest; they do not assign a fraction of the cross-tool gap to any one Rust routine. The original Ruff CLI also emitted its own formatter and printer trace on a checked HTTPX input. [Shipped version](evidence/tuning-stages/ruff-version.json) · [Original CLI trace](evidence/tuning-stages/ruff-trace.txt) · [Ruff formatter entry](https://github.com/astral-sh/ruff/blob/c91de8a012cb87efe279b762020a0d28dd75ddb5/crates/ruff_python_formatter/src/lib.rs#L142-L150) · [Parallel file traversal](https://github.com/astral-sh/ruff/blob/c91de8a012cb87efe279b762020a0d28dd75ddb5/crates/ruff/src/commands/format.rs#L118) · [Ruff E722 rule](https://github.com/astral-sh/ruff/blob/c91de8a012cb87efe279b762020a0d28dd75ddb5/crates/ruff_linter/src/rules/pycodestyle/rules/bare_except.rs#L60)

## GC, pooling and lint

On the 54-file HTTPX check, an eleven-round trial of GoTreeSitter's parser pool with a request-local cancellation flag produced only small, mixed changes. On serial formatting the pool moved RSS from 33.55 to 34.89 MiB and elapsed from 106.30 to 103.70 ms. At four workers it raised both RSS and elapsed time. Skipping the E722 rule traversal only when the parsed source lacked the literal keyword also produced little change. Both remain scratch experiments. [Pool results](evidence/tuning-stages/pool-results.json) · [E722 prefilter results](evidence/tuning-stages/lint-prefilter.json)

At GOMAXPROCS=2, a thirteen-round confirmation on HTTPX showed GOGC=200 used 27.92 MiB / 96.81 ms for formatting versus 35.12 MiB / 98.42 ms at GOGC=100. For lint, the same change moved 35.92 MiB / 97.38 ms to 27.64 MiB / 94.43 ms. One separate traced launch per setting recorded six collections at 100, two at 200 and one at 400. These are measured effects of a short-lived CLI. They do not predict retained memory in an editor daemon. Imposing a 16 MiB Go memory target roughly doubled elapsed time on the format workload and still produced 37.56 MiB process RSS. [GC confirmation](evidence/tuning-stages/gc-confirm.json) · [Runtime matrix](evidence/tuning-stages/runtime.json) · [Go GC guide](https://go.dev/doc/gc-guide)

On 317 untouched CPython files, native lint and Ruff E722 agreed on all 15 findings, including messages, severity, paths and start/end positions. Unicode columns were normalized to byte positions. Native default took 652.28 ms / 101.20 MiB; two logical processors with GOGC=200 took 649.18 ms / 86.17 MiB. Ruff default took 18.73 ms / 40.94 MiB and Ruff on one thread took 46.51 ms / 19.27 MiB. Native JSON emits a per-file completion report and wrote 95,116 bytes versus Ruff's 7,454. Both measurements used fresh processes and Ruff's cache was disabled. [Diagnostic parity](evidence/tuning-workers/stdlib-lint-parity.json) · [CLI measurements](evidence/tuning-workers/stdlib-lint.csv)

A separate seven-launch timing overlay on those same 317 Python inputs measured median stage totals of 680.46 ms in strict parsing, 26.04 ms in syntax diagnostics and 12.88 ms in the E722 rule. The instrumented run emitted timestamps and ran in a different measurement window; those durations should not be subtracted from the uninstrumented CLI time. The relative costs point to parsing as the first lint optimization target too. A separate output-mode control measured native text/JSON at 664/657 ms and Ruff concise/JSON at 19.8/19.5 ms. Reducing report output did not close the gap. [Output-mode control](evidence/tuning-workers/lint-output-modes.json) [Native lint stages](evidence/tuning-stages/lint-stages.csv)

The product currently advertises Swift format and inspect. A native Swift lint comparison cannot be scored. Original swift-format lint on the 1/8/54 clean supported properties took 13.23/15.31/29.66 ms and 10.70/10.94/11.27 MiB. [Swift lint reference measurements](evidence/tuning-stages/swift-cli.json)

## Terraform validation and HTTPX lint workers

Across generated **2, 16, 64, 256 and 1,024-file** provider-free Terraform modules, both commands reported the two intended duplicates. The established range contract allows native name spans inside Terraform's broader block-header spans. At two files, native HCL diagnostics used 11.42 MiB / 6.99 ms versus Terraform validate at 57.56 MiB / 23.66 ms. At 1,024 files, the figures were 16.39 MiB / 36.88 ms versus 69.59 MiB / 61.49 ms. This evaluates duplicate detection; plugin-backed provider schemas and full validation have broader semantics.

In the HTTPX E722 analysis-only worker harness, increasing concurrency from 1 to 16 shortened the internal lint pass from 101.02 to 37.08 ms while raising process peak RSS from 33.97 to 269.91 MiB. Normal native CLI comparison and scratch workers use distinct entry points. The positive fixture and 317-file CPython comparison above exercise findings as well as clean files. [Lint corpus, runtime controls and results](2026-11-29-lint-scaling.md)

## Existing external lint adapters

On the existing one-finding JavaScript fixture and three-finding Go module, every measured adapter and original-tool invocation matched the repository's normalized rule, severity and location oracle. We used ESLint 10.15.0 and installed golangci-lint 2.14.0, a warm Go analysis cache, nine randomly ordered pairs after two warmups, and fresh processes. The adapters themselves invoke the reference checkers. These rows measure the process boundary and the accompanying resource cost.

| Tool | Adapter family RSS / elapsed | Original family RSS / elapsed |
| --- | ---: | ---: |
| ESLint | 89.56 MiB / 88.05 ms | 78.33 MiB / 84.11 ms |
| golangci-lint | 102.27 MiB / 165.49 ms | 91.66 MiB / 169.95 ms |

The family RSS column sums resident bytes across the particular child process and its then-live descendants about every 3 ms, retaining the largest sum. Sampling can miss peaks, and shared pages can be counted in multiple processes. The table establishes approximately 11 MiB additional observed family memory in both cases. The small golangci wall difference varied with run order and does not establish an adapter speed advantage. [Harness](evidence/tuning-companions/measure.py) · [Raw observations including process counts](evidence/tuning-companions/results.csv)
