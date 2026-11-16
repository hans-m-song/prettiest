# JSON CLI/LSP candidate measurements — 2026-11-17

Measured binary SHA256:
`0676c97cf13a5a95819b6c2c89d7156ad289f8fabedaef2ab5d98baa8b570a39`.
It was packaged from clean source `7176f9aa94daa23ff8035ca26a1bf29593441665`,
99 source files with aggregate SHA256
`39ee63f38c8e2c4ece672269b6e94c7fa79db28460cbf256aa9c7a5b753cb17e`.

Final delivery source `6c616f0` adds counted repetition in the build-time grammar
compiler. Its packaged CLI/LSP binary has the identical SHA256 above. The final
manifest has a new source fingerprint; these measurements identify the unchanged
executable rather than claim a second timing run.

This is a short local performance capture, not a correctness/conformance test,
release target or comparison with Prettier. [Raw samples and outputs](candidate-measurements-2026-11-17.json)
retain every observation. No sample was discarded.

## Workload and method

Host: Apple M4, 24 GiB, macOS 27.0.1 arm64; Go 1.27.1, Python 3.14.8.
Policy: `json-1`. The 38,661-byte JSON workload has a head number and 256 nested
records with Unicode labels. Five fresh CLI launches format stdin; peak RSS uses
five separate `/usr/bin/time -l` launches. CLI elapsed time includes process
startup, Python input transfer and blocking completion observation, with an
independent deadline watchdog rather than timeout polling.

Each of five LSP sessions initializes, opens an unsaved document, waits for its
versioned diagnostics, formats, replaces the full text with a changed head value,
waits for the latest diagnostics, formats again, then shuts down. Thus formatting
requests follow completed analysis and can reuse the unchanged snapshot. This
does not measure arbitrary on-save requests while analysis is pending.

LSP timing includes encoding/writing the request and receiving its result or
latest-version diagnostics. The process is wrapped by `time -l` for session RSS;
paired no-op wrapper observations are retained and not subtracted. Median paired
wrapper delta was 1.36 ms, including one negative/noisy observation.

## Observations

With five samples, nearest-rank p95 is the maximum sample.

| Observation | Median | p95 / maximum |
| --- | ---: | ---: |
| Fresh CLI stdin formatting | 40.56 ms | 448.58 ms |
| LSP process spawn (wrapper included) | 1.32 ms | 1.43 ms |
| LSP initialize round trip | 3.08 ms | 3.28 ms |
| Open to diagnostics | 25.70 ms | 26.06 ms |
| Format after open analysis | 10.33 ms | 10.44 ms |
| Change to latest-version diagnostics | 17.47 ms | 18.71 ms |
| Format after changed-version analysis | 10.48 ms | 10.92 ms |
| CLI peak RSS | 29.64 MiB | 30.09 MiB |
| LSP session peak RSS | 44.61 MiB | 45.17 MiB |

CLI raw elapsed samples were 448.58, 41.71, 39.74, 40.53 and 40.56 ms. The slow
first launch remains in the table; its cause was not established. Filesystem
cache state, CPU scheduling, GC and other machine load were uncontrolled. This
does not separate controlled cold startup from warm-cache throughput.

Every session recorded zero diagnostics for this valid workload and one edit per
format request. Outputs and hashes are retained for human inspection rather than
compared against goldens. That does not establish formatter conformance or user
acceptance. Peak RSS is process memory, distinct from the separate profiling
record's allocated bytes. The older M01 baseline uses different inputs/methods;
do not treat these numbers as a direct regression/speedup comparison.

## Reproduce

From the source checkout on macOS arm64 with Python 3.10+:

```sh
measure_root=$(mktemp -d /tmp/prettiest-measure.XXXXXX)
python3 scripts/measure-candidate.py --binary dist/overnight-2026-11-17/prettiest-darwin-arm64/prettiest --output "$measure_root/results.json" --samples 5
```

The report refuses existing output paths. `--no-memory` omits process metrics.
Driver SHA256 for this run:
`dd26ecbd7f011b1f9cb0c32ec44ad742040a7c5a4a2924bfd00842f81cc69229`.
Workload SHA256:
`835da94079e1034442e6000e5c6595b1ce5b0a2edf1fb3c6098504ea7b899e7d`.

[Allocation investigation](profiling-2026-11-17.md) separately records the paired
capacity-only change and its 19.1% lower TotalAlloc on one workload. Broader
language/recovery workloads, controlled cold/warm measurements and release
acceptance remain unfinished. No general performance advantage is established.
