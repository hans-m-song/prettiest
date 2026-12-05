# Python formatter profile

Profile snapshot: 29 November 2026. This is a local in-process profile of the
current Python CLI formatting path, not an upstream parity or release result.

## Fixture and environment

The large fixture is `httpx/_client.py` from HTTPX 0.28.1, staged from the
project's codeload archive. It is 65,714 bytes and 2,019 lines with SHA-256
`c43f941baefe58c91e96d00039e1868fe719d91453026d7db1647194563bff8d`. The
repository also carries the 11,743-byte [expected.py](../../internal/format/testdata/upstream/httpx-0.28.1/expected.py)
from the same upstream project for the default benchmark fixture.

Measurements used Go 1.27.1 on macOS ARM64 / Apple M4. They ran after the
shared benchmark window had closed. The seven-sample timing run measured the
pre-existing Python formatter before the later Python type-annotation spacing
parity edit. Re-run the benchmark before comparing performance after formatter
changes.

## Method and results

[BenchmarkPythonStages](../../internal/format/benchmark_test.go) measures three
stages in warmed Go benchmark loops. `Full` calls the complete native formatter
on a source string. `Parse` calls the Python parser and its syntax-diagnostic
pass. `FormatParsed` parses once before timing and measures edit collection and
output formatting on that retained tree. Process startup and fixture loading
are excluded. No external language tool is invoked.

Command used for the seven samples:

```sh
go test ./internal/format -run '^$' -bench '^BenchmarkPythonProfile$' -benchmem -benchtime=1s -count=7
```

That command was run with a temporary benchmark harness, which was removed
afterwards. Use the checked-in benchmark for repeatable measurements:

```sh
go test ./internal/format -run '^$' -bench '^BenchmarkPythonStages$' -benchmem -benchtime=1s -count=7
go test ./internal/format -run '^$' -bench '^BenchmarkPythonStages$' -benchmem -benchtime=1s -count=7 -args -python-profile-fixture=/path/to/httpx/_client.py
```

The current checked-in benchmark ran both the default fixture and the optional
`_client.py` path successfully. The external path was validated with 100
iterations per stage:

```sh
go test ./internal/format -run '^$' -bench '^BenchmarkPythonStages$' -benchmem -benchtime=100x -count=1 -args -python-profile-fixture=/Volumes/Data/tmp/prettiest-python-provider-comparison-20261125/httpx-0.28.1/httpx/_client.py
```

`go test` does not require the external fixture; the path is read only when
explicitly supplied.

| Stage | Median | Seven-sample range | Allocations |
| --- | ---: | ---: | ---: |
| Full format, 65,714 bytes | 10.913 ms | 10.807–11.657 ms | Median 89 allocs/op; 89–289. Median 179,889 B/op; 106,370–316,807. |
| Parse plus syntax diagnostics | 10.111 ms | 10.066–10.285 ms | 57 allocs/op. Median 87,756 B/op; 16,490–87,756. |
| Format retained parse | 0.634 ms | 0.602–0.637 ms | 32 allocs/op; 16,200 B/op in every sample. |

In this run, parsing is about 92.7% of full-format median time. The retained-tree
format pass is about 5.8%. The remaining difference includes the `string` to
`[]byte` conversion, API checks, and measurement variation; the sample does
not isolate those individual costs.

Allocation bytes vary with parser scratch reuse, even though the repeated
`Parse` sample allocation count is stable. Treat the byte counts as observed
allocation churn for this run, not as retained memory or peak RSS. The
temporary `Parse` stage also assigned the diagnostics slice to a one-object
result sink; the checked-in benchmark omits that allocation. Re-run it when
precise current parser allocation counts are needed.

## Profiles and interpretation

The clean allocation profile was collected with:

```sh
go test ./internal/format -run '^$' -bench '^BenchmarkPythonProfile/Full$' -benchtime=3s -memprofile=/Volumes/Data/tmp/prettiest-python-full-clean.mem
go tool pprof -top -alloc_space -nodecount=20 /Volumes/Data/tmp/prettiest-python-full-clean.mem
```

It recorded 60.93 MB total allocated over the profile. The formatter call stack
accounted for 56.39 MB cumulatively (92.54%). The direct string-to-byte copy at
`sourceBytes := []byte(source)` accounted for 23.05 MB (37.82% of total). The
parser call stack accounted for 29.84 MB cumulatively. `pythonCollectEdits`
accounted for 2.00 MB (3.29%), and GoTreeSitter's `HasErrorOrMissing` accounted
for 1.50 MB (2.46%). These are cumulative allocation samples, not live heap
size.

A CPU profile on the same workload placed 77.27% of samples in
`runtime.kevent`; `parseInternal` was 6.06% cumulative and
`pythonCollectEdits` 1.82% cumulative. This profile did not give a trustworthy
CPU attribution on this macOS run, so the stage timing is the basis for the
latency conclusion. The raw profile is at
`/Volumes/Data/tmp/prettiest-python-full-clean.pprof`.

## Decision and limits

No formatter optimization was made from this profile. The measured printer
pass is small relative to parsing, and changing comment, string, or protected
range handling without a demonstrated hotspot risks altering the source
preservation contract. Parser pooling was not attempted because this profile
does not establish that sharing parser state is safe.

The allocation profile does identify two bounded areas for future evaluation:

- A byte-oriented formatter entry point could avoid the 65,714-byte source copy
  when an upstream caller already owns the input as `[]byte`. It would target
  allocation churn, not the measured parser time, and needs an ownership review.
- The full-tree `HasErrorOrMissing` check contributes allocation churn. Keep it
  until the parsed-document error contract proves that formatter callers
  cannot supply a malformed tree with empty diagnostics; the current guard
  supports fail-closed formatting.

This run does not measure Ruff on the same fixture, process startup, peak RSS,
workspace throughput, concurrent requests, or LSP edit latency. It is therefore
not a speedup claim against Ruff or an end-user memory claim. The earlier
single-file CLI comparison on `httpx/_api.py` remains a separate observation in
the [Python milestone record](../milestones/07-language-support/M07-T14-python.md).
