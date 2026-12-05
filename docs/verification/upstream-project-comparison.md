# Project inputs and diagnostic comparisons, 29 November 2026

The matching macOS ARM64 executable is `bin/upstream-comparison/prettiest`. It was built with CGO disabled and the CI grammar tags. Its SHA-256 is `099c133c7ad77b3072abf60eabe9944946b391d94e1d402b5176d7119e038cbc`. The Go test suite runs offline and the CI workflow includes it. Live comparisons require the stated upstream executables.

## Formatting substantial inputs

Each row passed a byte comparison against the original upstream CLI. This macOS ARM64 run used a CGO-disabled release-tag-set build, two warmup pairs and ten measured pairs of fresh processes with alternating order. The clock covered launch through exit. Stdin came from a file and stdout went to the null device after the separate correctness check. Peak resident memory is the median of per-process maxima returned by Darwin wait4, expressed in MiB. These figures include startup and runtime initialization. The [formatter harness](upstream-benchmarks.md) measures a different boundary because it captures formatted stdout on every run.

| Input | Bytes | Prettiest / upstream median ms | Prettiest / upstream peak MiB |
| --- | ---: | ---: | ---: |
| Go 1.27.1 net/url, changed package spacing, vs gofmt | 38,461 | 8.01 / 5.61 | 12.4 / 6.8 |
| HTTPX 0.28.1 _client.py, already formatted, vs Ruff 0.17.5 | 65,714 | 24.33 / 7.86 | 29.0 / 13.4 |
| npm CLI v12.2.2 package-lock.json, vs Prettier 3.10.1 | 437,638 | 193.88 / 157.07 | 84.5 / 148.2 |

Prettiest took about 3.1 times Ruff's wall time on the larger unchanged Python file. Go and JSON took about 1.4 and 1.2 times their reference tools' wall time respectively. Memory also depends on the workload. Prettiest used less peak memory than Prettier on the npm lockfile and more than gofmt and Ruff on these inputs. The Go and JSON oracle files and expected outputs are already in the repository. Run them through the persistent harness with the following command.

```sh
python3 scripts/benchmark-upstream.py --binary bin/upstream-comparison/prettiest \
  --prettier /path/to/prettier.cjs --manifest internal/format/testdata/upstream-projects.json \
  --require-tool prettier --require-tool gofmt --samples 7
```

The persistent harness passed both project fixtures in seven alternating samples per side. Its medians were 8.17 / 5.73 ms for Go and 197.21 / 164.89 ms for JSON.

To spot-check peak RSS for one workload on macOS, launch each tool separately with the same input and inspect the `maximum resident set size` field in bytes. The formatting comparison above uses the median of repeated launches.

```sh
input=internal/format/testdata/json-fixtures/npm-cli-lock/input.json.txt
/usr/bin/time -l bin/upstream-comparison/prettiest format --language json < "$input" > /dev/null
/usr/bin/time -l node /path/to/prettier.cjs --no-config --no-editorconfig --parser json < "$input" > /dev/null
```

The TypeScript 5.9.3 compiler parser file provides a negative control. Prettiest returned the 539,588-byte source unchanged. Prettier 3.10.1 produced 511,909 bytes. No competitive timing was credited for that case. General TypeScript and JSX printing, whole-workspace throughput, persistent editor edit latency and Linux timing remain open. The focused UTF-16 range and unsaved-buffer tests exercise LSP through its stdio message handler. VS Code extension-host acceptance remains open.

## Linting

The offline Go tests consume actual reports from the tools. The native Python test checks E722 rule, message and start/end positions, typed handlers, re-raise exceptions and suppressions. The native Terraform test compares duplicate variable and output diagnostics across files. Terraform highlights a block header while Prettiest highlights its name. The comparison requires matching kind, severity, file and line and a native range within the upstream header. A second suite verifies normalized ESLint and golangci-lint reports from their existing companion adapters.

The live harness checks exit status and normalized findings on every launch. Run it with Ruff 0.17.5 and Terraform 1.15.8. Add the optional companion flag with ESLint 10.15.0 and golangci-lint 2.15.0 on PATH to measure the cost of going through Prettiest's adapters.

```sh
python3 scripts/benchmark-lint-upstream.py --binary bin/upstream-comparison/prettiest --samples 7 --companions
```

| Workload | Prettiest median ms | Upstream median ms | Ratio |
| --- | ---: | ---: | ---: |
| Ruff E722, 420-byte Python file | 13.06 | 8.95 | 1.46 |
| Terraform validation, two duplicate declarations in a two-file module | 5.65 | 55.47 | 0.10 |
| ESLint adapter, one debugger statement | 100.10 | 91.67 | 1.09 |
| golangci-lint adapter, three findings in a dependency-free Go module | 185.26 | 180.89 | 1.02 |

The ESLint and golangci-lint rows include the original checker on both sides. They measure adapter overhead on a warm filesystem and Go build cache. The Terraform row measures equivalent findings on this module. Full Terraform validation, provider schemas, terraform-ls editor behavior, the wider Ruff rule set and type inference have different coverage. No universal performance threshold or release claim follows from these workloads.

## Swift first-use cost

On the 17-byte Swift formatter fixture Prettiest took 108.39 ms and swift-format took 8.41 ms. A separate native Go probe timed three consecutive operations on a typed integer property inside five fresh processes. Median first-call times were 88.10 ms for `swift.Language()`, 11.07 ms for `gotreesitter.NewParser(language)` and 2.69 ms for strict parsing, root validation and tree release. A second pass in each process took at most 0.003, 0.023 and 0.058 ms for those stages. The probe uses the pinned GoTreeSitter v0.57.0 Swift package and excludes CLI transport and printing.

This identifies first-use grammar loading and parser initialization as the main startup costs on this fixture. Reusing a process amortizes both. For single-file CLI performance, the relevant experiment is reducing the cost of loading the packaged Swift grammar, measuring startup, binary size, memory and recovery behavior together. These stage timings do not measure Swift project throughput.

## In-process Go benchmarks

```sh
go test -run '^$' -bench 'Benchmark(FormatAgainstUpstreamCases|LintHandlers)' -benchmem ./internal/format ./internal/python
```

All 16 formatter cases and the Python lint benchmark completed on Apple M4. With a 100 ms benchmark duration, formatting the unchanged HTTPX API file took 1.61 ms and about 96 KB allocated per operation. Restoring the changed counterpart took 1.71 ms and about 198 KB allocated per operation. Formatting the 17-byte Swift fixture inside an initialized process took 0.030 ms. The E722 benchmark repeats the 420-byte handler fixture 32 times and checks for all 32 expected findings. It took 3.61 ms and about 792 KB allocated per operation. These allocation totals come from Go's benchmark counters and have a different meaning from peak RSS.

For the larger HTTPX client, see the [Python parser and printer profile](python-format-profile.md).

After the annotation-spacing change, a repeat of the stage benchmark on HTTPX `_client.py` used three 500 ms samples per stage. Medians were 11.19 ms for full native formatting, 10.33 ms for parsing with syntax diagnostics, and 0.60 ms for formatting an already-parsed document. This confirms that parsing dominates the final candidate on this file.
