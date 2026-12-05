# Lint scaling results, 29 November 2026

This is comparative performance and behavior evidence for the unaccepted
`prettiest` candidate. It does not change product code or establish user
acceptance. The pinned candidate was the binary described in
[`resource-spikes evidence`](evidence/resource-spikes/README.md), SHA-256
`e8cdcbf5797620517f9e7376b44f1f93b3ef272d0e0a4a24feaa4bba8a119886`.
The full raw measurements, source manifests and hashes are in
[`evidence/tuning-lint/`](evidence/tuning-lint/README.md).

## Scope and comparison

The Python CLI path used `prettiest lint --provider python-native --workspace`
over the staged HTTPX corpus. It runs the built-in Python parser and E722
diagnostics. Ruff ran `check --isolated --no-cache --select E722` over the same
explicit files. HTTPX 0.28.1 contains no unsuppressed bare `except`, so both
reported zero E722 findings and exited 0 at all tested sizes. A separate
positive fixture produced the same one E722 diagnostic at line 4, columns 5–11,
and both tools exited 1. The rule's intent is documented in
[Ruff's E722 reference](https://docs.astral.sh/ruff/rules/bare-except/).

The source corpus is the [`encode/httpx` 0.28.1 tag](https://github.com/encode/httpx/tree/0.28.1),
verified against its archive: 60 `.py` files and 569,958 bytes, archive SHA-256
`61fe412dd34b6d95197feb9dbfb6a6e2c749197b67287b2f75925ec257bb41ae`. The
captured cohorts were one 11,743-byte API file, the 23-file/284,396-byte
`httpx/` package, and all 60 source/test files.

Terraform comparisons use deterministic, no-provider HCL modules with 2, 16,
64, 256 or 1,024 files. Each file has unique variable/output declarations; two
files also share one variable and one output name. The native HCL provider and
`terraform validate -json` found those same two duplicate declarations at every
size and both exited 1. Native label spans are contained within Terraform's
reported declaration spans. These fixtures measure parsing and duplicate
checking at increasing file counts; they do not represent full provider,
module, backend or plan validation.

All measured invocations were fresh processes. Each case has an unwarmed-process
sample, two untimed warmups and seven timed samples. Native/upstream launches and
worker settings were interleaved; no OS page-cache flush was performed. “Unwarmed”
therefore describes the target process/case, not a cold filesystem. Wall time,
user plus system CPU time and peak RSS were collected from child-process usage.

## Environment and assets

The host was macOS 27.2.1 ARM64 with 10 logical CPUs, Go 1.27.1 and Python
3.14.8. Tool identities:

- Prettiest candidate SHA-256: `e8cdcbf5797620517f9e7376b44f1f93b3ef272d0e0a4a24feaa4bba8a119886`.
- Ruff 0.17.5 SHA-256: `1af9b4c19c81c8cc3ead3b71ad1d38f89a18d0e5ed8e39f7611a07977b23ea01`.
- Terraform v1.15.8 Darwin ARM64. Its official release archive hash matched the
  corresponding entry in the [HashiCorp release checksums](https://releases.hashicorp.com/terraform/1.15.8/):
  `f210110c5698b94d803a7a63cdb0251b5455c150841478808e2bbb343f95ed68`.
  The checksum signature was not verified. The extracted binary hash is
  `ec83c7c64d8eb67b2d7c37935d6bcbe93b4ec3533b1ee223a8fb07daa098f9e8`.

All raw stdout/stderr, per-file hashes, ordered manifests and source hashes are
captured in [`lint-scaling-raw.json`](evidence/tuning-lint/lint-scaling-raw.json).
The default-scheduler Python measurements are a separate later capture in
[`lint-scaling-default-python.json`](evidence/tuning-lint/lint-scaling-default-python.json).

## Python CLI and Ruff

These are medians of seven interleaved warm samples. CPU is user plus system.
RSS is MiB. The first table uses the default Go/Rayon scheduling settings; the
second is the full-corpus scheduler sweep.

| HTTPX cohort | Files / bytes | Prettiest ms / CPU ms / RSS | Ruff ms / CPU ms / RSS |
| --- | ---: | ---: | ---: |
| One API file | 1 / 11,743 | 13.84 / 16.08 / 25.83 | 10.15 / 7.34 / 15.69 |
| `httpx/` package | 23 / 284,396 | 56.05 / 57.39 / 30.45 | 11.98 / 15.94 / 24.69 |
| Source and tests | 60 / 569,958 | 109.84 / 115.68 / 37.48 | 12.70 / 22.40 / 26.78 |

| Scheduler setting | Prettiest ms / CPU ms / RSS | Ruff ms / CPU ms / RSS |
| ---: | ---: | ---: | ---: |
| 1 (`GOMAXPROCS=1`, `RAYON_NUM_THREADS=1`) | 132.46 / 128.02 / 35.36 | 17.28 / 14.30 / 16.89 |
| 2 | 120.10 / 120.59 / 36.08 | 14.28 / 14.02 / 18.72 |
| 4 | 122.56 / 124.30 / 37.58 | 13.49 / 16.94 / 21.22 |
| 8 | 124.49 / 128.48 / 37.64 | 13.93 / 22.41 / 24.72 |
| 16 | 125.69 / 128.02 / 36.70 | 15.35 / 27.39 / 29.62 |

The full-corpus native command is about 7.7× slower in wall time and uses about
2.1× peak RSS versus Ruff at one worker. The operations cover the same selected
E722 rule on valid source, while Prettiest also reports parser diagnostics.
Ruff's 2–4 thread settings were fastest in this run; higher thread counts used
more CPU and memory. The native CLI's project walk/check loop is serial in
[`internal/lint/native.go`](../../internal/lint/native.go), so changing
`GOMAXPROCS` does not select a per-file worker count. The small timing differences
across its settings are not evidence of meaningful concurrency or a stable gain.
The separate default-scheduler capture is not directly comparable to the main
matrix because host load varied between captures.

## Terraform size sweep

| `.tf` files | Source bytes | Prettiest ms / CPU ms / RSS | Terraform ms / CPU ms / RSS |
| ---: | ---: | ---: | ---: |
| 2 | 390 | 6.99 / 5.31 / 11.42 | 23.66 / 25.47 / 57.56 |
| 16 | 2,170 | 7.47 / 6.14 / 11.73 | 25.30 / 26.54 / 57.84 |
| 64 | 8,266 | 9.05 / 7.26 / 12.56 | 28.58 / 32.66 / 59.44 |
| 256 | 32,906 | 13.99 / 13.20 / 14.78 | 34.05 / 39.37 / 62.34 |
| 1,024 | 132,234 | 36.88 / 39.10 / 16.39 | 61.49 / 79.67 / 69.59 |

The narrow synthetic workload scales smoothly for native HCL lint and stays
below Terraform CLI startup RSS. At 1,024 files, native lint used 40% less wall
time, 51% less CPU and 76% less peak RSS. Treat this as duplicate-declaration
scaling evidence only: Terraform also validates provider schemas, modules and
other semantics that this native provider does not implement.

## Scratch bounded worker harness

The research-only Go harness calls `internal/python.Lint` on already-loaded
HTTPX source text. It does not exercise CLI walking, file reads, output encoding
or provider setup; its in-process wall measurements isolate parsing/linting. The
separate process RSS includes a serial correctness reference, warmups and the
timed pass.

| Worker limit | In-process pass ms | Whole process wall / CPU / RSS |
| ---: | ---: | ---: |
| 1 | 101.02 | 421.04 ms / 414.91 ms / 33.97 MiB |
| 2 | 53.46 | 294.94 ms / 449.57 ms / 49.64 MiB |
| 4 | 42.10 | 236.56 ms / 545.14 ms / 82.11 MiB |
| 8 | 36.40 | 227.05 ms / 725.50 ms / 153.17 MiB |
| 16 | 37.08 | 235.41 ms / 810.36 ms / 270.00 MiB |

The in-process pass was 2.4× faster with four workers and 2.8× with eight, but
eight workers raised process peak RSS from 34 MiB to 153 MiB and increased CPU
use. Sixteen workers were no faster than eight and peaked near 270 MiB. The
60-file HTTPX input has no E722 findings; a separate 16-file positive fixture
probe produced 16 findings with the same ordered diagnostic hash at all five
worker limits. See [`lintworkers-positive-e722.json`](evidence/tuning-lint/lintworkers-positive-e722.json).

## Limits

- The Prettiest candidate binary is pinned by hash and was not rebuilt for this
  sweep. Current working-copy lint source hashes are recorded separately in the
  raw report, so they should not be assumed to identify the exact binary source.
- HTTPX gives realistic project-scale scanning but no positive E722 finding;
  the single and repeated diagnostic fixtures cover that case separately.
- The Terraform projects are generated, provider-free scale fixtures and only
  compare duplicate variable/output declarations. They are not full projects or
  evidence of general Terraform compatibility.
- The scratch worker pool is an experiment, not an implementation. It does not
  establish race safety or justify adding parallelism to the CLI.
- No product source was changed and no automated tests were run.
