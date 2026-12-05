# Native tuning candidate, 29 November 2026

The macOS ARM64 verification binary is `bin/native-tuning/prettiest`, SHA-256 `1aa517dc806b9125a57bd02e27e0a6b9dc9c882b54dd091745fb9b9283a80427`. The release-tag grammar subset built with `CGO_ENABLED=0` and passed `go vet` across all packages. This candidate awaits user verification.

## Python formatter

The formatter identifies operator-bearing parents before inspecting their children for operators. It records only recognized formatting directives, skips range sorting when there are no edits, and uses a small local traversal stack that can grow as needed. The existing syntax and lint rules still run. [Implementation](../../internal/format/python.go)

On an Apple M4 with Go 1.27.1, formatting an already parsed 11.7 KB HTTPX fixture took a median 111.6 µs before and 76.1 µs after. It allocated 2,232 and 1,568 bytes per operation, respectively, in 19 and 8 allocations. These are five runs of the existing `BenchmarkPythonStages/FormatParsed` benchmark with `-run '^$' -benchtime=350ms`. [Before](evidence/native-tuning-integration/cached-before.txt) · [Candidate](evidence/native-tuning-integration/cached-final.txt)

| Warm serial formatting | Before elapsed | Candidate elapsed | Before allocated | Candidate allocated |
| --- | ---: | ---: | ---: | ---: |
| All 60 HTTPX Python files | 113.2 ms | 107.8 ms | 20.94 MiB | 19.86 MiB |
| All 267 edited CPython files | 627.7 ms | 622.8 ms | 83.85 MiB | 72.87 MiB |

The ordered outcomes, including output bytes represented by SHA-256, diagnostics and change status, matched the baseline throughout. Each variant ran in two processes with one warmup each, then seven HTTPX or four CPython samples per process. The corpus runner includes output collection in allocated bytes. One scratch variant altered the syntax diagnostic traversal and showed inconsistent project memory results. The selected candidate keeps the original traversal. [Samples](evidence/native-tuning-integration/python-format.csv) · [Corpus runner](evidence/project-workers/bench.go)

| Fresh CLI, seven paired runs | Before peak RSS | Candidate peak RSS | Before elapsed | Candidate elapsed |
| --- | ---: | ---: | ---: | ---: |
| Check 54 HTTPX files | 36.50 MiB | 34.17 MiB | 125.1 ms | 111.8 ms |
| Check 265 changed CPython files | 95.38 MiB | 98.02 MiB | 585.5 ms | 568.2 ms |
| Lint 317 original CPython files | 104.77 MiB | 106.67 MiB | 814.3 ms | 852.5 ms |

The formatter changes reduced allocations in the warm project runs. Peak process memory moved in both directions. The CLI lint path shares the original Python parser and E722 implementation across these builds. Other work ran on this machine during the measurements, limiting conclusions about small timing or RSS differences. The runner checked exit code and both output streams for every paired run. [CLI samples](evidence/native-tuning-integration/python-cli.csv) · [Driver](evidence/native-tuning-integration/python_cli.py)

Direct formatting against Ruff 0.17.5 matched on 54 of 60 HTTPX files and all 267 edited CPython files. Of the latter, 265 restored the normalized pre-edit bytes. The earlier study found just 15 exact matches across 317 untouched CPython files. Native lint and Ruff E722 agreed on all 15 findings on those 317 original files, but native lint took 758 ms and 107 MiB versus Ruff's 22 ms and 41 MiB. [Corpus selection](2026-11-29-performance-tuning.md) · [Current Ruff formatter comparison](evidence/native-tuning-integration/ruff-format.json) · [Diagnostic comparison](evidence/native-tuning-integration/stdlib-lint-parity.json) · [Original tool timing](evidence/native-tuning-integration/stdlib-lint.csv)

## Python editor requests

Analysis already parses an unsaved buffer once and uses the tree for formatting and linting. The candidate also keeps its resulting edit available to a subsequent whole-document formatting request after the analysis queue drains. One edit can be retained per session, with a 1 MiB limit on replacement text. A change or close invalidates it. The tree is released after analysis. [Worker](../../internal/lsp/server.go) · [Reuse and limits](../../internal/lsp/jobs.go)

In two paired runs of 40 sequential requests on a 65,729-byte unsaved HTTPX buffer, control median latency was 10.228 and 9.214 ms. With persistent reuse in the delivered binary it was 0.195 and 0.188 ms. Every response returned the same edit as the control. A subsequent unsaved change yielded the new edit. This workload measures repeated requests on one analyzed buffer; new document versions still pay full analysis cost. [Delivered binary measurements](evidence/native-tuning-integration/editor-delivery.json) · [Reproduction](evidence/native-tuning-integration/README.md)

## Swift grammar loading

The production build still uses pinned GoTreeSitter v0.57.0. Its grammar runtime owns loading, identity verification, compaction and scanner setup. Replacing only the Go caller would bypass part of that lifecycle. The later v0.58.0 loader also expands the gzip payload in memory before decoding. The standalone streaming patch belongs at that dependency boundary. Its earlier first-use Swift measurement lowered peak RSS by 20.4% and elapsed time by about 1%. [Pinned implementation and spike](2026-11-29-swift-load-spike.md) · [v0.58.0 loader](https://github.com/odvcencio/gotreesitter/blob/v0.58.0/load_language.go)

The follow-up patch preserves the original error precedence on damaged inputs. The baseline and patched loaders loaded and re-encoded all 206 grammar blobs in the pinned module with identical outputs. Eighteen targeted cases covered versioned envelopes, a 293,942-byte trailer with 32,768 entries, malformed streams and oversize errors. A fresh paired benchmark of the corrected patch on a 22-byte Swift property confirmed a 20.4% peak RSS reduction, from 117.34 to 93.39 MiB. Median elapsed time moved from 102.15 to 99.99 ms. Nine randomized rounds after one warmup compared the delivered CLI and the same source built against the patched module. Every invocation returned the same exit status and output. [Validation harness](evidence/2026-11-29-swift-load/README.md) · [Corrected patch measurements](evidence/native-tuning-integration/swift-validated.csv)

## Go project checks

`format --workers 3 --language go ./` selects up to three concurrent workers for a multi-file report. The CLI defaults to serial. A six-slot result window bounds the number of outstanding results at three workers and preserves file selection order, including diagnostics. [CLI implementation](../../cmd/prettiest/format.go)

| 868 Go toolchain files, 9.68 MB | Peak RSS | CPU | Elapsed |
| --- | ---: | ---: | ---: |
| Serial | 23.83 MiB | 648 ms | 545 ms |
| Three workers | 25.84 MiB | 851 ms | 315 ms |
| Original gofmt | 76.59 MiB | 930 ms | 137 ms |

Across seven rounds the changed-file list agreed with gofmt and both Prettiest modes reported the same two files in the same order. Three workers cut elapsed time by 42% for 2.02 MiB more peak RSS and 31% more CPU than serial. The candidate used 34% of gofmt's peak RSS and took 2.29 times as long. [Delivered binary measurements](evidence/native-tuning-integration/go-delivery.csv) · [Driver](evidence/native-tuning-integration/go-workers.py)
