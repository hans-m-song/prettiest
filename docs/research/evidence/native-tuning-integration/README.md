# Native tuning integration evidence

## Python editor reproduction

Generate a build overlay that disables persistent Python format results. Build a control and candidate from the same source tree and tags. The driver checks complete edit arrays across both processes for two successive document versions, including all replacement text and ranges. Pass a copy of HTTPX 0.28.1's `httpx/_client.py`. The measured source SHA-256 is recorded alongside the two binary hashes. [Delivered binary results](editor-delivery.json)

```sh
d=docs/research/evidence/native-tuning-integration
scratch=$(mktemp -d)
tags=$(sed -n 's/^      GRAMMAR_TAGS: //p' .github/workflows/golangci-lint.yml)
python3 "$d/make_python_cache_control.py" --root . --output "$scratch/overlay"
CGO_ENABLED=0 go build -tags="$tags" -overlay="$scratch/overlay/overlay.json" -o "$scratch/control" ./cmd/prettiest
CGO_ENABLED=0 go build -tags="$tags" -o "$scratch/candidate" ./cmd/prettiest
python3 "$d/python_lsp_cache.py" --control "$scratch/control" --candidate "$scratch/candidate" --source /path/to/httpx/_client.py --requests 40
```

## Go workers

The report-only `format --workers N` path is opt-in, Go-only, and capped at
three workers. It keeps a six-result ordered window so output remains stable
while bounding retained diagnostics. `--force` uses the same built-in
exclusion behavior as the serial formatter.

## Reproduce the comparison

The runner uses the active Go toolchain's `go`, `net`, `encoding`, and
`compress` source directories. It excludes `testdata`, files whose names start
with `_` or `.`, and symlinks. It performs one randomized warmup per variant,
then seven randomized rounds with seed 2911. Every measurement starts a fresh
process. The runner verifies the ordered changed-file list against `gofmt` and
between the serial and worker-enabled CLI runs.

```sh
go build -o /Volumes/Data/tmp/prettiest-workers-candidate ./cmd/prettiest
python3 docs/research/evidence/native-tuning-integration/go-workers.py \
  --binary /Volumes/Data/tmp/prettiest-workers-candidate \
  --output /Volumes/Data/tmp/prettiest-go-workers.csv \
  --rounds 7
```

The checked-in [seven-round measurements](go-workers.csv) were collected on
Go 1.27.1, `darwin/arm64`, on 2026-11-29. The corpus contained 868 files and
9,681,199 bytes. Two files needed formatting.

| Variant | Peak RSS | Process CPU | Wall time |
| --- | ---: | ---: | ---: |
| Prettiest serial | 24.34 MiB | 669.85 ms | 551.78 ms |
| Prettiest with three workers | 26.28 MiB | 855.45 ms | 314.27 ms |
| gofmt | 73.98 MiB | 923.02 ms | 125.99 ms |

Three workers reduced median wall time by 43% versus the serial CLI and used
36% of gofmt's peak RSS. The worker path remained 2.49 times slower than gofmt
on this workload. Its six-result window raised peak RSS by 1.94 MiB over the
serial CLI. A twelve-result window remains an unmeasured tuning question.
