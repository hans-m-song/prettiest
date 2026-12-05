# Lint scaling evidence

This directory holds the benchmark runner, the bounded Python analysis harness
source, and captured raw results. Generated HTTPX/Terraform inputs, downloaded
tooling, and the compiled harness live in `/Volumes/Data/tmp/prettiest-tuning-lint/`.

## Captured results

- [`lint-scaling-raw.json`](lint-scaling-raw.json): seven interleaved samples
  for HTTPX E722, five explicit scheduler settings, five synthetic Terraform
  module sizes, and the scratch worker sweep. It includes full stdout/stderr,
  wall/CPU/RSS, exit codes, source and tool hashes, and finding comparisons.
- [`lint-scaling-default-python.json`](lint-scaling-default-python.json):
  separate default-scheduler samples, added after the primary sweep.
- [`lintworkers-positive-e722.json`](lintworkers-positive-e722.json): positive
  E722 diagnostics reproduced across the bounded worker settings.
- [`run_lint_scaling.py`](run_lint_scaling.py) and
  [`run_python_default.py`](run_python_default.py): reproducible runners.
- [`lintworkers/main.go`](lintworkers/main.go): research-only in-process
  bounded worker harness. It is not imported by product packages.

The source HTTPX tree was checked against the `0.28.1` tag archive; its archive
SHA-256 is `61fe412dd34b6d95197feb9dbfb6a6e2c749197b67287b2f75925ec257bb41ae`.
The 60-file source and test manifest has SHA-256
`70afd308c5cab986cf69721e69d85d7e43c4a81373bd90458aa3077df4d09f91`.
The original archive verification is in
[`httpx-source-archive-verification.json`](../project-workers/httpx-source-archive-verification.json).

Terraform v1.15.8 was run from its official Darwin ARM64 release archive. The
archive's SHA-256 matched the corresponding entry in HashiCorp's
[official release checksums](https://releases.hashicorp.com/terraform/1.15.8/):
`f210110c5698b94d803a7a63cdb0251b5455c150841478808e2bbb343f95ed68`. The
checksum signature itself was not verified. The extracted binary hash is
`ec83c7c64d8eb67b2d7c37935d6bcbe93b4ec3533b1ee223a8fb07daa098f9e8`.

## Reproduction

Build the scratch worker harness with the pinned local Go toolchain and cache:

```sh
env -u GOROOT GOENV=off GOWORK=off GOTOOLCHAIN=local GOFLAGS= GOEXPERIMENT= GOCACHEPROG= \
  CGO_ENABLED=0 GOPATH=/Volumes/Data/cache/go \
  GOMODCACHE=/Volumes/Data/cache/go/pkg/mod \
  GOCACHE=/Volumes/Data/cache/prettiest-tuning-lint-go-build \
  GOTMPDIR=/Volumes/Data/tmp/prettiest-tuning-lint-go-tmp \
  /opt/homebrew/bin/go build \
  -o /Volumes/Data/tmp/prettiest-tuning-lint/lintworkers \
  ./docs/research/evidence/tuning-lint/lintworkers
```

Run the primary sample set from the repository root:

```sh
python3 docs/research/evidence/tuning-lint/run_lint_scaling.py \
  --httpx-root /Volumes/Data/tmp/prettiest-python-provider-comparison-20261125/httpx-0.28.1 \
  --prettiest bin/resource-spikes/prettiest \
  --ruff /Volumes/Data/cache/prettiest-uv/archive-v0/mBeRR_PBhKD4BPRo/bin/ruff \
  --terraform /Volumes/Data/tmp/prettiest-tuning-lint/tooling/terraform-1.15.8/terraform \
  --workers-binary /Volumes/Data/tmp/prettiest-tuning-lint/lintworkers \
  --output /Volumes/Data/tmp/prettiest-tuning-lint/lint-scaling-reproduction.json \
  --samples 7 --warmups 2 --worker-counts 1,2,4,8,16
```

The runner writes generated inputs below `/Volumes/Data/tmp` and the selected
raw output path. It refuses to overwrite mismatched staged inputs or an
existing raw result. Choose a fresh `--output` path for each additional sample
set.

The default-scheduler supplement is reproducible with:

```sh
python3 docs/research/evidence/tuning-lint/run_python_default.py \
  --raw docs/research/evidence/tuning-lint/lint-scaling-raw.json \
  --prettiest bin/resource-spikes/prettiest \
  --ruff /Volumes/Data/cache/prettiest-uv/archive-v0/mBeRR_PBhKD4BPRo/bin/ruff \
  --output docs/research/evidence/tuning-lint/lint-scaling-default-python.json \
  --samples 7 --warmups 2
```
