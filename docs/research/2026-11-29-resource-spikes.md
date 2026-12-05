# Formatter memory and performance spikes, 29 November 2026

We treated peak resident memory as the first consideration for millisecond-scale workloads. Both time and memory ratios over 2× their original tool deserve investigation, including calls under 100 ms. Absolute latency, total CPU time, binary size and staging costs provide context. The measurements below are on an Apple M4, Darwin ARM64, Go 1.27.1. They do not establish Linux, editor-host, energy or cold-filesystem performance.

## Findings

The JSON tree change is the only product optimization applied. Root-object JSON streaming delivered the largest reduction in peak process memory, with additional temporary-file I/O. Serial Python minimized RSS. Four Go workers brought an 868-file check within 2× of ordinary gofmt time at 42% of its RSS. Swift cold startup and Python project formatting still exceed the upstream time threshold. These measurements cover formatting, project checks and two small native lint fixtures. Project-scale lint, editor requests, Linux and concurrent editor sessions need separate measurements.

## Adopted change to JSON recovery

The Go allocation profile of the npm lockfile attributed 29.7% of cumulative allocations to publishing the recovered syntax tree. The traversal kept a temporary slice of complete nodes, then allocated a second slice to preserve creation order. The working-copy change stores one error flag per visited node on the first pass. The final pass copies the original node and remaps its children once. This preserves diagnostic propagation, child ownership, root mapping, work accounting and order. The change is in [recovery.go](../../internal/parse/recovery.go).

| Input | Peak RSS before → after, MiB | CPU before → after, ms | Wall before → after, ms |
| --- | ---: | ---: | ---: |
| npm CLI lockfile, 437,638 B | 84.38 → 65.02 | 230.70 → 219.04 | 173.85 → 169.32 |
| VS Code 1.100.0 lockfile, 707,588 B | 110.80 → 94.47 | 327.25 → 301.58 | 248.67 → 231.11 |
| Both lockfiles in a single 1.15 MB object | 186.94 → 159.42 | 581.96 → 546.89 | 450.07 → 425.33 |

The two-file wrapper is an explicit scaling experiment. The individual inputs are actual project files. The adopted change saved 15–23% peak RSS on these cases. In the in-process npm benchmark, allocation volume fell from 215.64 to 176.58 MB per operation, while the allocation count remained near 2.65 million. No binary size increase was observed for this build. All three outputs matched Prettier 3.10.1 byte-for-byte. Independently, 103 distinct small valid and damaged JSON inputs produced identical inspect and format stdout, stderr and exit status against the previous binary.

## JSON streaming, scheduler and temporary storage

| Workload and mode | Peak RSS, MiB | CPU, ms | Wall, ms |
| --- | ---: | ---: | ---: |
| npm, Prettier | 150.12 | 294.10 | 143.30 |
| npm, existing stream, two logical processors | 15.30 | 141.87 | 136.54 |
| VS Code, Prettier | 173.48 | 348.02 | 173.98 |
| VS Code, existing stream, two logical processors | 15.53 | 195.91 | 187.73 |
| Combined, Prettier | 232.45 | 404.42 | 217.75 |
| Combined, existing stream, one logical processor | 15.45 | 336.08 | 345.62 |
| Combined, existing stream, two logical processors | 16.00 | 245.42 | 151.86 |
| Combined, existing stream, default processor count | 18.12 | 319.09 | 140.82 |

The two-processor setting is a measured combination for supported large JSON objects. On the combined input it used 0.55 MiB more memory than the one-processor setting, while saving 91 ms CPU and 194 ms elapsed. The stream formatter enables two member workers for inputs at least 1 MiB when at least two logical processors are available. Worker queues have four slots and a 512 KiB pending-source budget. Below that size, changing GOMAXPROCS still affects the runtime. The `env` launcher is included in tuned CLI timings. [Worker implementation](../../internal/format/jsonstream/workers.go)

```sh
GOMAXPROCS=2 bin/resource-spikes/prettiest format --stream --language json package-lock.json
```

Stream mode supports a restricted set of root object layouts, stages input and output in private scratch files and writes formatted bytes to stdout. The two staging files together hold approximately the input plus formatted output bytes. The combined run therefore needs roughly 2.3 MB of scratch space in addition to process RSS. Filesystem cache and writeback energy were not measured. Ordinary formatting retains its broader input and write contract. [Stream contract](../verification/json-stream-2026-11-21.md)

### Combined settings on the final working-copy binary

A second seven-sample comparison verified the exact final binary running stream mode with two logical processors. On the combined lockfiles it used 15.88 MiB peak RSS, 244.71 ms CPU and 149.82 ms elapsed, versus Prettier's 232.97 MiB, 416.81 ms and 215.12 ms. On the individual npm and VS Code lockfiles the final streaming process used 15.42 and 15.48 MiB. For VS Code the time ratio was 1.19× (184.36 versus 154.46 ms). These consume the `combined-confirm` rows in the raw-sample CSV.

## Runtime knobs and profile-guided compilation

Seven rotated fresh-process samples per variant included byte equality and status checks. The PGO training set included the npm lockfile and the small language fixtures. The VS Code lockfile and large HTTPX client were held out. Relative changes of a few percent on this shared host are inconclusive. [Go PGO guidance](https://go.dev/doc/pgo)

- The PGO executable grew by 130,656 bytes. Swift in the scaling run fell from 104.15 to 99.17 ms while remaining at about 117 MiB. The combined JSON object's ordinary formatter fell from 450.07 to 420.14 ms but rose from 186.94 to 211.27 MiB. These results do not justify shipping a global training profile.
- Lowering GOGC to 50 saved about 23 MiB on small Swift. A 32 MiB soft Go memory target reduced median Swift RSS from 117.47 to 81.05 MiB but raised CPU time from 126.58 to 690.77 ms. On the npm lockfile it reduced RSS by 13 MiB and raised CPU time from 244 to 1,126 ms. The memory target can trigger GC even when doing so frees little memory. Keep the existing flags available for particular constraints. [Go GC and memory limits](https://go.dev/doc/gc-guide)
- In the same scaling run, the larger HTTPX client took 21.63 ms and 27.47 MiB versus Ruff's 7.06 ms and 13.34 MiB. Restricting Go to two logical processors brought RSS to 23.00 MiB and elapsed time to 22.78 ms. The time ratio still exceeded 3×. On the 17-byte Swift fixture Prettiest used 117.22 MiB and 104.15 ms versus swift-format's 9.50 MiB and 8.25 ms. Tuning the scheduler did little to address the Swift grammar's first-use footprint.

[Reproduction instructions, source patch and version pins](evidence/resource-spikes/README.md) · [All sampled values](evidence/resource-spikes/measurements.csv)

## Verification

The native working-copy candidate is `bin/resource-spikes/prettiest`, SHA-256 `e8cdcbf5797620517f9e7376b44f1f93b3ef272d0e0a4a24feaa4bba8a119886`. The full tagged Go suite, vet, golangci-lint and all 16 live upstream formatter fixtures passed. The parser and formatter passed race instrumentation. The existing LSP race run hit its five-second test-client frame deadline on the 74,500-member range fixture on both the baseline and candidate. With a temporary test-only 30-second deadline, the full candidate LSP race suite completed with no reported race. The ordinary test client and production LSP timeouts were left as-is.

## A project time ratio above 2× with lower CPU and memory

We compared every top-level `.go` file, including tests, in seven Go 1.27.1 source packages: `net/url`, `go/ast`, `go/parser`, `go/printer`, `go/token`, `go/scanner` and `go/format`. Both CLIs returned bytes identical to each other and to each of the 60 original files (692,948 B total). Then each process received the same explicit file list, using `prettiest format` in report-only batch mode and `gofmt -l`. Both streams were empty and both statuses were zero on every measured launch.

| 60-file project check | Peak RSS, MiB | CPU, ms | Wall, ms |
| --- | ---: | ---: | ---: |
| Prettiest | 17.27 | 47.27 | 42.23 |
| gofmt | 21.14 | 77.68 | 15.83 |
| Prettiest, GOMAXPROCS=2 | 15.66 | 45.10 | 43.48 |
| gofmt, GOMAXPROCS=2 | 13.44 | 41.74 | 24.78 |

The ordinary upstream comparison triggers the time-ratio concern (2.67×). At an absolute cost of 26.4 ms, Prettiest uses 18% less peak memory and 39% less CPU than default gofmt on this workload. Under the same two-processor cap the ratio is 1.75×, with gofmt using less memory and CPU. Prettiest currently processes files in order, whereas gofmt permits multiple files to run concurrently within a size-weighted budget. This is an appropriate tradeoff to expose in project-level measurements. [gofmt implementation](https://github.com/golang/go/blob/go1.27.1/src/cmd/gofmt/gofmt.go) · [Samples](evidence/resource-spikes/go-project.csv)

The same project ran through a separate in-process worker harness, with sources already loaded and results kept in file order. All four settings matched the previously verified gofmt output on all 60 files. The results below are medians across five process launches per setting, with three timed passes per launch. Peak RSS includes input and output retention and harness overhead. Direct CLI timings above include file reads. [Worker harness](evidence/project-workers/bench.go) · [Worker samples](evidence/resource-spikes/go-workers.csv)

| Workers / logical processors | Peak RSS, MiB | CPU per pass, ms | Wall per pass, ms |
| --- | ---: | ---: | ---: |
| 1 / 2 | 17.53 | 32.94 | 30.69 |
| 2 / 2 | 19.03 | 38.37 | 21.84 |
| 4 / 4 | 21.36 | 48.19 | 15.99 |
| 8 / 8 | 26.56 | 64.76 | 13.70 |

On this workload eight workers reduced elapsed time by 17 ms, added 9 MiB of peak memory and almost doubled CPU consumption. Serial execution fits the stated resource preference. Two workers provide an intermediate option for a future explicitly latency-sensitive mode.

## End-to-end vectorized search experiment

We put Go's standard-library `bytes.IndexByte` into the actual JSON stream string scanner, using it on buffered spans to find quotes and backslashes. The experiment retained the existing 256-byte cancellation interval and used the existing buffer. Go's ARM64 implementation includes vector loads and comparisons. These nine-sample runs used `GOMAXPROCS=2` on both sides. All four outputs matched a separately generated Prettier oracle. [Go implementation](https://github.com/golang/go/blob/go1.27.1/src/internal/bytealg/indexbyte_arm64.s) · [Experimental patch](evidence/resource-spikes/stream-search.patch)

| Workload | Peak RSS before → after, MiB | Wall before → after, ms |
| --- | ---: | ---: |
| npm lockfile | 15.58 → 15.52 | 134.75 → 132.97 |
| VS Code lockfile | 15.39 → 15.45 | 187.87 → 182.35 |
| Both lockfiles | 15.92 → 15.98 | 146.41 → 142.28 |
| 200 generated long strings including escapes | 14.45 → 14.62 | 60.30 → 58.63 |

The 1–3% observed wall-time improvement came with effectively flat RSS. This is a lower priority than reducing peak allocations in parsing. The search substitution remains an experiment.

## Binary footprint

A scratch link with `-ldflags='-s -w'` reduced the candidate executable from 23,517,682 to 16,236,402 bytes (31%). On the 17-byte Swift fixture both builds still used about 117 MiB of peak RSS. Across the four checked workloads, RSS did not reliably improve. Stripping removes debugging material, so this is a distribution-size choice for the future release pass. [Go linker flags](https://pkg.go.dev/cmd/link)

## Python combinations and comparison coverage

On HTTPX's 23-file package (284,396 B), all tested worker and compiler combinations produced exactly the same ordered Prettiest results. Nineteen files matched isolated Ruff 0.17.5. On this whole-package experiment, worker-to-worker comparisons are valid and whole-package Ruff speed ratios would mix unequal work. Prettiest differed on inline comments after commas, folding adjacent string literals and quoting an f-string. A separate [comment-spacing experiment](evidence/resource-spikes/python-comment.patch) brought the match count to 21 of 23. It was excluded from all performance rows.

| Native Go build, GOMAXPROCS=2 | Peak RSS, MiB | CPU, ms | Wall, ms |
| --- | ---: | ---: | ---: |
| Default, one worker | 44.95 | 46.40 | 44.80 |
| PGO, one worker | 44.59 | 46.42 | 45.87 |
| Default, two workers | 57.56 | 54.17 | 28.98 |
| PGO, two workers | 57.78 | 52.04 | 27.13 |

Two workers plus PGO saved about 18 ms versus the ordinary single worker and used about 13 MiB more peak memory. That combination is a poor default for this resource priority. Each row has five fresh launches, one warmup and three timed in-process passes per launch with sources preloaded. The same harness resets the heap between passes. [Samples](evidence/resource-spikes/python-worker-pgo.csv)

## Hardware offload

On the M4, counting 37,704 quote bytes in the npm lockfile took 120.15 µs in a scalar Go loop, 7.13 µs using Go's standard-library SIMD routine and 429.79 µs for a complete warm Metal request. The Metal command-buffer interval alone took 27.81 µs. The implemented GPU path retained 882,116 bytes for the 437,638-byte source, its shared input copy and partial reduction results. The scalar and SIMD routines operated directly on the resident input. Counts agreed across all implementations. For this kernel and payload, CPU SIMD used fewer buffers and finished about 60× sooner than a warm GPU request in the measured Swift host. The host used swiftc’s default unoptimized build, including its loop over the partial results. End-to-end formatting benefits were much smaller in the scanner experiment above. [Metal hardware results and Apple references](2026-11-29-vector-metal-spike.md)

An independent rerun used `swiftc -O` for the host. The warm Metal median fell to **206.71 µs**, still **29×** the measured 7.13 µs Go SIMD count. GPU command-buffer time was 31.44 µs. All 30 requests returned the expected count.

## Project-scale Go formatting

The command-line comparison used 868 real files (9,681,199 bytes) under the Go 1.27.1 standard library's go, net, encoding and compress directories. Every formatted file matched gofmt byte-for-byte. Two files needed formatting. Every timed command reported exactly those two files in order with its expected exit status. Each row has seven fresh launches after one warmup.

| Report mode | Peak RSS, MiB | Total CPU, ms | Wall, ms |
| --- | ---: | ---: | ---: |
| Current serial Prettiest | 23.92 | 647.10 | 547.06 |
| Experimental two workers, two logical processors | 28.14 | 681.59 | 355.97 |
| Experimental four workers, four logical processors | 30.56 | 761.44 | 209.94 |
| Experimental eight workers, eight logical processors | 37.73 | 1065.34 | 157.87 |
| Original gofmt | 73.56 | 915.46 | 122.46 |
| Original gofmt, two logical processors | 34.80 | 583.58 | 301.43 |

Four workers are the lowest measured count within 2× of unrestricted gofmt time (1.71×). Compared to serial, this used 6.64 MiB more peak RSS to save 337 ms. Two workers used 19% less memory than two-processor gofmt, with 18% longer elapsed time. The prototype parallelizes multi-file reporting and keeps results ordered. A production decision needs evidence across file-size distributions and concurrent invocations. [Worker patch](evidence/resource-spikes/go-project-workers.patch) · [Raw samples](evidence/resource-spikes/go-scale.csv)

## Python and Swift follow-up

Across the full 60-file HTTPX corpus 54 files matched Ruff. On those 54 matching files the project-study Prettiest executable (SHA-256 prefix 0a776c, distinct from the JSON candidate) used 33.47 MiB and 96.61 ms, versus 18.48 MiB and 17.08 ms for single-thread Ruff. This 5.66× time ratio deserves investigation even below 100 ms. Moving from one to eight Go workers on all 60 files increased median process RSS from 43.80 to 139.88 MiB. On the existing warm HTTPX stage benchmark, parsing with syntax diagnostics took 1.52 ms, printing an already parsed document took 0.104 ms, and a full format took 1.80 ms. Parsing and diagnostics are therefore the first place to investigate. In particular, the Python grammar can represent a missing suite as an empty block without setting a tree error flag, so simply skipping diagnostics for apparently clean roots would change behavior. [Diagnostic traversal](../../internal/python/python.go) [Project worker study](2026-11-29-project-workers.md)

In a scratch build, streaming the Swift grammar during decoding reduced peak memory while preserving the grammar payload. On the tiny Swift formatter fixture an independent comparison measured 117.14 MiB / 109.37 ms at baseline, 93.41 MiB / 107.35 ms with streaming decode, and 80.75 MiB / 105.96 ms with streaming decode plus GOGC=50. Original swift-format measured 9.52 MiB / 8.61 ms. These are startup-dominated end-to-end measurements on this input, including parsing, printing and I/O. The dependency patch is a candidate for upstream review. [Grammar-loading study](2026-11-29-swift-load-spike.md)

## Native lint diagnostics

On the recorded bare-except fixture, Python-native lint used 24.31 MiB and 12.43 ms versus 15.98 MiB and 8.38 ms for Ruff 0.17.5 with E722 selected. On the duplicate-definition module, native Terraform HCL diagnostics used 11.56 MiB and 5.59 ms versus 57.45 MiB and 47.53 ms for Terraform 1.15.8 validate. These are nine interleaved fresh launches per tool after two warmups. The existing oracle checks rule, severity, file and location, allowing Prettiest to highlight the Terraform name within Terraform's highlighted header. The Terraform native validator covers a smaller feature set. These small modules establish startup cost for the specified diagnostics only. [RSS measurement patch for the existing lint harness](evidence/resource-spikes/lint-rss.patch)

## Chunked child storage

A scratch variant grouped immutable child references from nearby published syntax nodes in ordinary Go slices, capped each node's child slice to its own length, and allocated a separate chunk when a parent exceeded the available space. It kept the Go GC and used up to 1,024 entries per ordinary chunk. Compared with the final binary in the same seven-round session, median RSS moved from 79.05 to 76.77 MiB on npm, from 93.30 to 94.81 MiB on VS Code and from 161.28 to 159.34 MiB on the combined input. Wall time was within 2 ms of control on every case. The mixed direction and small effect leave the simpler per-node allocation preferable. The npm control also shows why RSS comparisons should use interleaved samples from the same session. All four formatted outputs matched their stored oracles. [Experimental patch](evidence/resource-spikes/child-slab.patch) · [Raw samples](evidence/resource-spikes/child-slab-results.json)

## Confirmation on the final Python binary

The JSON candidate also formatted all 54 matching HTTPX files byte-for-byte identically to their inputs and isolated Ruff 0.17.5. On those paths, seven interleaved report-only runs of the final binary measured **33.17 MiB / 93.77 ms**, against **16.31 MiB / 15.87 ms** with original Ruff, caching disabled, one Rayon thread and isolated defaults. Both tools returned success on every run. This independently confirms a 2.03× peak-RSS ratio and a 5.91× elapsed-time ratio on matched work below 100 ms. [Samples](evidence/resource-spikes/python54-final.json)
