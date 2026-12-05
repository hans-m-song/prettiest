# Project worker benchmark evidence

This directory contains the in-process Go formatter harness, the macOS runner
for peak RSS and CLI checks, the upstream-source verifier, and two captured JSON
reports. The benchmark is research tooling; it is not imported by the product.

## Corpus identity

The source is the `encode/httpx` 0.28.1 tag from its codeload archive. Its SHA-256
is `61fe412dd34b6d95197feb9dbfb6a6e2c749197b67287b2f75925ec257bb41ae`. The
archive verifier confirms that the local `httpx/` and `tests/` Python files are
an exact path and byte match: 60 `.py` files and 569,958 bytes. There are no
`.pyi` files in this archive.

The package corpus is 23 files and 284,396 bytes. The full source/test corpus is
60 files and 569,958 bytes. The prior local project setup also contains 106
Python files in `.venv`, three injected `provider_probe` files, and three
root-level research scripts. Those are not part of the upstream corpus and the
harness excludes them. It also excludes `.git`, `node_modules`, `__pycache__`,
and other `.venv` directories. The verified manifest hashes are recorded in the
two result files.

## Reproduction

From the repository root, verify the archive contents:

```sh
python3 docs/research/evidence/project-workers/verify_archive.py \
  --root /Volumes/Data/tmp/prettiest-python-provider-comparison-20261125/httpx-0.28.1 \
  --archive /Volumes/Data/tmp/prettiest-project-workers-20261129/httpx-0.28.1.tar.gz
```

Build the in-process harness with the repository's pinned Go toolchain and
existing module cache:

```sh
env -u GOROOT GOENV=off GOWORK=off GOTOOLCHAIN=local GOFLAGS= GOEXPERIMENT= GOCACHEPROG= \
  CGO_ENABLED=0 GOPATH=/Volumes/Data/cache/go GOMODCACHE=/Volumes/Data/cache/go/pkg/mod \
  GOCACHE=/Volumes/Data/cache/prettiest-go-build GOTMPDIR=/Volumes/Data/tmp/prettiest-go \
  go build -o /Volumes/Data/tmp/prettiest-project-workers-20261129/bench \
  ./docs/research/evidence/project-workers
```

To compare all worker counts in one Go process, preserving exact ordered output
and diagnostic equality against the one-worker reference:

```sh
/Volumes/Data/tmp/prettiest-project-workers-20261129/bench \
  --root /Volumes/Data/tmp/prettiest-python-provider-comparison-20261125/httpx-0.28.1 \
  --subtree httpx --workers 1,2,4,8 --warmups 2 --samples 7

/Volumes/Data/tmp/prettiest-project-workers-20261129/bench \
  --root /Volumes/Data/tmp/prettiest-python-provider-comparison-20261125/httpx-0.28.1 \
  --subtree . --workers 1,2,4,8 --warmups 2 --samples 7
```

`run.py` creates an isolated Ruff-formatted copy, compares each native output
byte-for-byte with the reference, runs the one-process worker sweep, records
per-setting peak RSS from separate `wait4` processes, and compares report-only
CLI checks on both the full input list and the exact-output-matched subset.
Paths below are specific to this machine; update them for a fresh checkout.

```sh
python3 docs/research/evidence/project-workers/run.py \
  --root /Volumes/Data/tmp/prettiest-python-provider-comparison-20261125/httpx-0.28.1 \
  --subtree . \
  --bench /Volumes/Data/tmp/prettiest-project-workers-20261129/bench \
  --prettiest /Users/axatol/Workspace/hans-m-song/prettiest/prettiest \
  --ruff /Volumes/Data/cache/prettiest-uv/archive-v0/mBeRR_PBhKD4BPRo/bin/ruff \
  --output /Volumes/Data/tmp/prettiest-project-workers-20261129/full-report.json \
  --warmups 2 --samples 7 --process-runs 5
```

The package run uses `--subtree httpx` and a different `--output` path.
`--language go` is available on `bench.go` for an optional gofmt-matching
workload, with `--expected-root` pointing at its separately formatted mirror.

## Captured files

- [`httpx-package-results.json`](httpx-package-results.json): package-only corpus.
- [`httpx-workspace-results.json`](httpx-workspace-results.json): complete upstream source/test corpus.
- [`httpx-source-archive-verification.json`](httpx-source-archive-verification.json): source paths, bytes, and content hashes match the tag archive.

The Go harness binary used for these runs had SHA-256
`65365db092f67063584b7239f36bbaca9f97304364a4d0c2c3e583b42bf4de22`. The
report-only CLI comparisons used `./prettiest` SHA-256
`0a776cf378b49d11003665bdab128fefc6437da6e07784cd3fddba92fda2fd81` and Ruff
0.17.5.
