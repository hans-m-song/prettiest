# Upstream formatter comparison

Run date: 29 November 2026. This is a narrow, repeatable CLI comparison for the
checked-in fixtures in [`cases.json`](../../internal/format/testdata/upstream/cases.json).
It measures process-launch latency after warmups, not only formatter function
time. Every measurement starts a fresh process and includes startup, stdin,
formatting, and stdout capture.

## Method

[`scripts/benchmark-upstream.py`](../../scripts/benchmark-upstream.py) first
compares Prettiest output and the live upstream formatter output byte-for-byte
with each fixture's expected file. It checks exit status as well: upstream
formatters must exit 0; Prettiest must exit 1 when its output changes the input
and 0 when it does not. A fixture contributes no timing if either output or
status differs. The harness runs two warmups, then seven alternating samples
per side, and reports medians and observed ranges. Each timed run repeats the
output and status checks.

The references run with configuration discovery disabled where supported:
Prettier `--no-config --no-editorconfig`, Ruff `--isolated`, swift-format with
an explicit empty configuration, and Taplo `--no-auto-config`. Terraform fmt
and gofmt use their built-in defaults. These settings keep the reference from
silently inheriting this repository's local style configuration.

The measured candidate was freshly built from the 29 November working tree for
Darwin ARM64 using Go 1.27.1, `CGO_ENABLED=0`, and the current
`GRAMMAR_TAGS` value in
[`golangci-lint.yml`](../../.github/workflows/golangci-lint.yml). Candidate
SHA-256: `099c133c7ad77b3072abf60eabe9944946b391d94e1d402b5176d7119e038cbc`.

| Reference | Version |
| --- | --- |
| Prettier | 3.10.1 |
| Ruff | 0.17.5 |
| gofmt | Go 1.27.1 |
| Terraform | 1.15.8 |
| swift-format | 6.4.4 |
| Taplo | 0.10.0 |

The captured command was:

```sh
python3 scripts/benchmark-upstream.py \
  --binary /Volumes/Data/tmp/prettiest-benchmark-2026-11-29-v3 \
  --manifest internal/format/testdata/upstream/cases.json \
  --prettier /Volumes/Data/tmp/prettiest-feature-observations.QCcknM/package/bin/prettier.cjs \
  --node /Users/axatol/.nvm/versions/node/v24.19.0/bin/node \
  --ruff /Volumes/Data/cache/prettiest-uv/archive-v0/mBeRR_PBhKD4BPRo/bin/ruff \
  --gofmt /opt/homebrew/bin/gofmt \
  --terraform /opt/homebrew/bin/terraform \
  --swift-format /Volumes/Data/Applications/Xcode.app/Contents/Developer/Toolchains/XcodeDefault.xctoolchain/usr/bin/swift-format \
  --taplo /Volumes/Data/tmp/prettiest-oracle-audit.5X9V6o/taplo \
  --warmups 2 --samples 7 \
  --require-tool prettier --require-tool ruff --require-tool gofmt \
  --require-tool terraform --require-tool swift-format --require-tool taplo
```

## Results

All 16 cases ran, all six upstream tools were present, and both implementations
matched every golden byte-for-byte. There were no mismatches, unavailable
formatters, or missing required coverage. The manifest covers 13 language
labels, including four Python inputs. Input size is shown because most cases are
small startup probes; the two HTTPX files are each 438 lines.

| Case | Input bytes | Prettiest median | Upstream median | Ratio |
| --- | ---: | ---: | ---: | ---: |
| JSON | 47 | 6.01 ms | Prettier 55.06 ms | 0.11 |
| TypeScript | 24 | 19.09 ms | Prettier 60.68 ms | 0.31 |
| CSS | 25 | 7.78 ms | Prettier 53.00 ms | 0.15 |
| Markdown | 40 | 5.87 ms | Prettier 61.39 ms | 0.10 |
| HTML | 32 | 6.70 ms | Prettier 54.44 ms | 0.12 |
| JSX | 31 | 11.30 ms | Prettier 53.18 ms | 0.21 |
| YAML | 43 | 10.14 ms | Prettier 50.69 ms | 0.20 |
| Ansible YAML | 24 | 10.22 ms | Prettier 51.66 ms | 0.20 |
| Python | 30 | 12.74 ms | Ruff 6.18 ms | 2.06 |
| Terraform | 44 | 5.76 ms | Terraform 40.69 ms | 0.14 |
| Go | 32 | 5.58 ms | gofmt 3.71 ms | 1.51 |
| Swift | 17 | 108.39 ms | swift-format 8.41 ms | 12.90 |
| HTTPX `_api.py`, formatted | 11,743 | 14.17 ms | Ruff 6.53 ms | 2.17 |
| HTTPX `_api.py`, spacing edits | 11,751 | 13.96 ms | Ruff 6.47 ms | 2.16 |
| TOML | 66 | 5.68 ms | Taplo 8.25 ms | 0.69 |
| Python annotations | 60 | 11.75 ms | Ruff 6.22 ms | 1.89 |

The ratio is Prettiest median divided by upstream median; below 1 means
Prettiest was faster on that fixture. It was faster on the eight Prettier
fixtures, Terraform, and TOML. It was slower on all four Ruff fixtures, gofmt,
and swift-format. The largest gaps are Python at about 1.9–2.2x and Swift at
12.9x for a 17-byte input. The small Swift input makes this a process-latency
observation, not evidence of Swift throughput on a real file. The two HTTPX
fixtures provide a more representative Python workload and show a consistent
roughly 2.2x gap while preserving exact output.

Prettier's 50–61 ms results include launching Node for every call, so these
ratios describe the standalone CLI experience and do not establish that the
Prettiest formatter algorithms are faster. Conversely, Ruff and swift-format
are fast native executables, exposing the current Python and Swift startup plus
formatting cost. RSS, long-running server latency, workspace throughput, and
editor completion/diagnostic latency were not measured here.

Observed sample ranges are in the harness JSON output at
`/Volumes/Data/tmp/prettiest-upstream-benchmark-final-2026-11-29.json`. Terraform
had a wide Prettiest range (4.96–22.25 ms), so its median should be rechecked in
a quieter run. All other conclusions here remain limited to the stated
fixtures and machine.

## Harness failure-path check

A temporary mixed manifest contained one passing gofmt case and one Prettier
case without a configured Prettier executable. The command returned 1, recorded
the successful gofmt result, listed the skipped Prettier case as unavailable,
and reported `missing_required_tools: ["prettier"]` with no output mismatches.
This checks that a manifest entry alone does not satisfy required tool
coverage.

## Larger project workloads

[`upstream-projects.json`](../../internal/format/testdata/upstream-projects.json)
contains a larger Go `net/url` fixture and a JSON npm CLI lockfile. Their
process and memory measurements, plus the HTTPX `_client.py` workload, are
reported separately in
[`upstream-project-comparison.md`](upstream-project-comparison.md). Keep those
project-sized results separate from the single-fixture table above.
