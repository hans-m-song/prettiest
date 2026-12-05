# Python file-worker and memory spike

Date: 29 November 2026. This is research only. The production CLI remains
serial; no worker-pool or formatter behavior was changed.

## Results

I compared one, two, four and eight file workers against the same sorted HTTPX
Python inputs. The worker counts ran in one Go process, with two warmups and
seven measured corpus passes. Each result slot is indexed by its input position,
so completion order cannot change the output order. Every result was compared
byte-for-byte with the serial pass, including changed flags and diagnostics.
All worker settings produced the same ordered outcomes and zero parser
diagnostics. The Python package corpus changed two files; the complete source
and test corpus changed three.

| HTTPX corpus | Files / bytes | Workers | Median wall | Median process CPU | Median cumulative allocations | Median peak RSS |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `httpx/` package | 23 / 284,396 | 1 | 44.31 ms | 43.56 ms | 12.94 MiB | 45.83 MiB |
| `httpx/` package | 23 / 284,396 | 2 | 25.08 ms | 46.68 ms | 17.69 MiB | 53.05 MiB |
| `httpx/` package | 23 / 284,396 | 4 | 18.71 ms | 66.34 ms | 42.45 MiB | 87.55 MiB |
| `httpx/` package | 23 / 284,396 | 8 | 20.83 ms | 97.44 ms | 87.84 MiB | 129.83 MiB |
| HTTPX source and tests | 60 / 569,958 | 1 | 98.84 ms | 98.00 ms | 14.28 MiB | 43.80 MiB |
| HTTPX source and tests | 60 / 569,958 | 2 | 53.14 ms | 103.20 ms | 21.07 MiB | 61.98 MiB |
| HTTPX source and tests | 60 / 569,958 | 4 | 35.44 ms | 130.12 ms | 41.88 MiB | 92.95 MiB |
| HTTPX source and tests | 60 / 569,958 | 8 | 32.77 ms | 188.78 ms | 90.35 MiB | 139.88 MiB |

Peak RSS is the median of five **separate fresh processes per worker count**,
each doing one warmup and one measured corpus pass. This keeps the high-water
RSS measurement separate for each setting. The in-process wall and CPU
measurements exclude file discovery, disk reads and process startup.

Two workers nearly halved wall time on both corpora. On the 60-file project,
that added about 18 MiB peak RSS, 5% process CPU and 48% cumulative allocations
over one worker. Four workers cut another 33% from the two-worker wall time,
while raising peak RSS by 50% and process CPU by 26%. Eight workers saved only
another 7.5% wall time versus four, while raising peak RSS by a further 51%, CPU
by 45% and cumulative allocations by 116%. On the 23-file package, eight workers
were slower than four and raised peak RSS from 87.55 to 129.83 MiB.

For this workload, a resource-first CLI should stay serial by default. Two
workers are a measured latency option for a 60-file project if an approximately
46% shorter in-process pass is worth the extra memory. Four or eight workers
are difficult to justify for these file counts when CPU and RAM matter more
than wall time.

## Ruff check and output comparison

Ruff 0.17.5 uses Rayon parallel iteration over the selected file paths in its
formatter implementation. Its CLI has `--check`; this experiment set
`RAYON_NUM_THREADS` to 1, 2, 4 and 8 for the workspace checks. [Ruff's pinned
formatter source](https://github.com/astral-sh/ruff/blob/0.17.5/crates/ruff/src/commands/format.rs#L2361-L2365)
uses `.par_iter()`, and [Rayon documents the thread-count environment
setting](https://github.com/rayon-rs/rayon/blob/main/FAQ.md). The exact Ruff
pool size was not independently inspected at runtime.

The source project's `pyproject.toml` was used; it specifies Ruff lint rules
but no formatter-specific settings. Ruff's output reference was generated into
a scratch copy of the same explicit input files. The read-only check compared
Prettiest's report-only `format --language python` invocation with Ruff's
`format --check --no-cache`, both receiving the same sorted path list. Full-set
checks and exact-output-matched subsets were measured separately. The triplets
below are median **wall ms / process CPU ms / peak RSS MiB** across five fresh,
interleaved process runs. Prettiest's CLI is serial. The Ruff columns show each
Ruff thread setting.

| Input set | Exact output match | Exit: Prettiest / Ruff | Prettiest | Ruff 1 | Ruff 2 | Ruff 4 | Ruff 8 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `httpx/` package, all | 19 / 23 | 1 / 1 | 59.83 / 65.84 / 36.38 | 14.21 / 10.94 / 18.58 | 12.94 / 11.36 / 20.31 | 11.89 / 12.74 / 22.58 | 12.65 / 16.92 / 25.73 |
| `httpx/` package, matched | 19 / 19 | 0 / 0 | 49.01 / 53.15 / 31.94 | 12.51 / 9.71 / 18.39 | 11.98 / 9.89 / 19.53 | 11.22 / 11.01 / 21.89 | 11.60 / 14.84 / 24.81 |
| Source and tests, all | 54 / 60 | 1 / 1 | 116.49 / 123.17 / 37.84 | 19.62 / 16.51 / 18.80 | 15.82 / 17.29 / 21.42 | 13.33 / 18.29 / 25.41 | 13.22 / 25.44 / 29.55 |
| Source and tests, matched | 54 / 54 | 0 / 0 | 96.61 / 100.86 / 33.47 | 17.08 / 14.40 / 18.48 | 14.52 / 15.17 / 21.69 | 12.70 / 16.16 / 24.28 | 14.14 / 22.30 / 28.14 |

The check statuses agree on these inputs. On the full sets, each formatter
reported three changed files, but the changed-file sets are disjoint. Exact
output matches cover 19 of 23 package files and 54 of 60 project files. The
six project mismatches are:

- `httpx/_main.py` and `httpx/_urlparse.py`: Prettiest emits one space before
  an inline comment after a comma; Ruff emits two.
- `httpx/_exceptions.py`: Ruff folds adjacent string literals; Prettiest keeps
  the original separate strings.
- `httpx/_urls.py`: Ruff changes f-string quoting; Prettiest preserves it.
- `tests/client/test_auth.py`: Prettiest emits one space before inline type or
  explanatory comments; Ruff emits two.
- `tests/test_content.py`: Ruff changes assert-parenthesis layout; Prettiest
  preserves the existing line breaks.

The current Python printer only edits supported horizontal whitespace and
preserves indentation, strings, comments and line breaks, as documented in
[its implementation](../../internal/format/python.go#L1-L15). The workspace
comparison therefore measures a narrower formatting contract than Ruff's full
Python formatter. Ruff's lower end-to-end times do not imply equal output
coverage or parity. For context, Prettiest's serial CLI took 96.61 ms on the
54-file exact-match subset; Ruff took 12.70 ms at four threads, but the two
tools still differ in startup and implementation work.

## Measurement boundaries

- The Go harness loads and sorts source files once before timing. Each result
  retains its output string until the ordered batch has been compared. This
  exercises the real `format.Format` path, but output retention can increase
  peak memory relative to a streaming serial CLI or a pool that drains completed
  results in order.
- `runtime.GC` and `debug.FreeOSMemory` run before each warmup and timed sample;
  their time is excluded from the measured formatter interval. This resets
  inter-sample heap state and differs from a continuously warm LSP process.
- The timed Go function path includes worker dispatch, formatting, and result
  collection, but not file discovery or disk reads. The separate CLI checks
  include process startup, reading all selected files and report generation.
- Cumulative allocations are not retained memory. Peak RSS comes from Darwin
  `wait4` `ru_maxrss`, with the local byte-to-MiB conversion in the
  [measurement runner](evidence/project-workers/run.py). The sandbox denied
  `/usr/bin/time -l` when it queried `sysctl kern.clockrate`, so `wait4` was
  used instead. A local 32 MiB child-process sanity run returned 40,812,544 for
  `ru_maxrss`, consistent with bytes on this host; Apple's [archived
  `getrusage(2)` page](https://developer.apple.com/library/archive/documentation/System/Conceptual/ManPages_iPhoneOS/man2/getrusage.2.html)
  describes that field in kilobytes. Treat absolute RSS units as a host-local
  measurement and use the within-host comparisons here.
- The host was Darwin arm64; Go reported 10 CPUs and `GOMAXPROCS=10`. Results
  cover one machine, one 2026-11-29 candidate binary and this 0.28.1 corpus.
  The report-only CLI runs used no `--write`; source hashes were equal before
  and after every run.

The existing CLI traverses and formats files sequentially in its ordered loop
([`cmd/prettiest/format.go`](../../cmd/prettiest/format.go#L142-L166)). Each
Python call creates its own GoTreeSitter parser
([`internal/python/python.go`](../../internal/python/python.go#L64-L86)), so the
experiment tested independent file calls without sharing mutable parser state.
No production concurrency behavior is implied by the benchmark harness.

## Reproduction and evidence

The upstream archive path and hash were verified against all 60 source files;
the package and workspace manifest hashes are `8bfe69be98007c6722a2df5324e403ab8c90a44ec835a022f13c4ef8c5dcdc81` and
`70afd308c5cab986cf69721e69d85d7e43c4a81373bd90458aa3077df4d09f91`. The
exact archive check is in
[`httpx-source-archive-verification.json`](evidence/project-workers/httpx-source-archive-verification.json).
The reproduction commands, binary hashes and raw metrics are in the
[evidence README](evidence/project-workers/README.md),
[package report](evidence/project-workers/httpx-package-results.json), and
[full workspace report](evidence/project-workers/httpx-workspace-results.json).
