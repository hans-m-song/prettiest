# Native grammar, parse and formatting stages

The timed product binary is identified in the [baseline](../../2026-11-29-resource-spikes.md). Research overlays add timing at the native Go API boundaries. This uses actual package code, with the cost of clock calls and stderr writes confined to the instrumented run. The separate uninstrumented CLI measurements include I/O and launch. The Swift multi-file native CLI reports changed paths and swift-format prints bytes; all fixtures here are already formatted and both outcomes were checked.

```sh
python3 docs/research/evidence/tuning-stages/instrument.py "$scratch"
tags=$(sed -n 's/^      GRAMMAR_TAGS: //p' .github/workflows/golangci-lint.yml)
CGO_ENABLED=0 go build -pgo=off -trimpath -tags="$tags" -overlay="$scratch/stage-overlay.json" -o "$scratch/stage" ./cmd/prettiest
python3 docs/research/evidence/tuning-stages/collect.py "$scratch/stage" "$scratch" "$httpx_manifest" "$scratch/stages.csv"
CGO_ENABLED=0 go build -pgo=off -trimpath -tags="$tags" -o "$scratch/profile" ./docs/research/evidence/tuning-stages
"$scratch/profile" "$httpx_manifest" "$scratch/cpu.pprof" "$scratch/alloc.pprof"
go tool pprof -top -cum "$scratch/profile" "$scratch/cpu.pprof"
go tool pprof -top -alloc_space "$scratch/profile" "$scratch/alloc.pprof"
```

The clock driver exercises nine fresh launches per language with 54 paths per invocation. Columns give nanoseconds; setup includes parser construction, caps and cancellation registration. Python printing includes edit discovery and output generation. The Swift final column covers inspection and edit work after parsing. The broader CPU profile samples 40 passes after warmup; the allocation profile is process-lifetime cumulative allocated space and includes initialization and the warmup. RSS is a separate process high-water mark.

The pool experiment applies [the Go integration patch](python-pool.patch) and [the v0.57.0 dependency patch](upstream-pool.patch) to temporary copies. The latter extends the existing pool with scoped cancellation; both work caps and the memory cap remain active. Build the temporary dependency through a separate modfile with a local replacement. For workers, apply the independent [CLI overlay](../tuning-workers/workers.patch) as well. For E722, the separate [lexical gate](lint-prefilter.patch) skips the rule walk only when the parsed source contains no literal `except`; syntax diagnostics still run.

The uninstrumented Python commands are the ordinary 54-path format check and `lint --provider python-native --json` on the same paths plus `internal/python/testdata/ruff/handlers.py`. Use the [per-child resource runner](../resource-spikes/measure.py), storing the control's output as the parity oracle for configuration changes. Original Ruff supplies the independent byte oracle for formatting; the lint study compares diagnostic fields. The initial GC matrix varied GOMAXPROCS (1, 2, 4) independently of GOGC (50, 100, 200); the 13-round repeat fixed two logical processors. The pooling matrix used eleven rounds and the combined Python worker experiment used nine. The three gctrace captures are illustrative separate runs.

The overlay generator also writes `lint-stage.json`. Build a second instrumented CLI with that overlay and run `lint --provider python-native --json` on every original path in [the CPython manifest](../tuning-workers/stdlib-manifest.json). For each file, stderr contains a four-duration `stages` record followed by the E722 `rule` duration in nanoseconds. The seven launches used for [lint-stages.csv](lint-stages.csv) produced the original CLI's exact output and exit status on every run. Sum each stage per launch before taking medians.
