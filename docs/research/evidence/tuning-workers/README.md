# Project formatter worker sweep

Use Go 1.27.1 and the native CGO-disabled multi-language build from the [baseline instructions](../resource-spikes/README.md). Build a second binary with [workers.patch](workers.patch) by patching a scratch copy of `cmd/prettiest/format.go` and overlaying that file, following the Go project example there. The sweep uses the 54 HTTPX files whose outputs were independently identical in the [HTTPX manifest](../project-workers/httpx-workspace-results.json). Supply the real HTTPX source root and Ruff 0.17.5 path in a local copy of the manifest. The Go project uses the same 868 toolchain files as the preceding study.

```sh
python3 docs/research/evidence/tuning-workers/sweep.py --candidate "$product" --workers "$worker_binary" --goroot "$(go env GOROOT)" --manifest "$httpx_manifest" --output "$scratch/sweep.csv"
PYTHONDONTWRITEBYTECODE=1 python3 docs/research/evidence/tuning-workers/stdlib.py "$product" "$worker_binary" "$ruff" "$scratch" "$scratch"
```

Both launchers verify the original formatter bytes per file. The sweep randomizes variant order per round with a fixed seed. All Go and Prettiest multi-file checks validate exit, stderr and ordered reports. Ruff's silent check verifies exit on each timed run. For the second Python corpus, the script notes source, package selection, hashes and parity in its manifest. The normalized corpus consists of temporary copies formatted once by original Ruff. The input sizes and workspace are held fixed within each comparison. The CPU count on the measured M4 is ten. Capping GOMAXPROCS and varying the number of workers are distinct controls.

After running the standard library driver, run the two commands below using the same scratch and results directories. The first edits scratch copies, checks that both tools individually restore the original normalized bytes, and times multi-file change detection on only those matches. The second compares native syntax and E722 diagnostics with Ruff E722 on the untouched source corpus, including severity, message, spans and path. Coordinates are normalized to byte columns.

```sh
PYTHONDONTWRITEBYTECODE=1 python3 docs/research/evidence/tuning-workers/changed.py "$product" "$worker_binary" "$ruff" "$scratch" "$scratch"
PYTHONDONTWRITEBYTECODE=1 python3 docs/research/evidence/tuning-workers/stdlib_lint.py "$product" "$ruff" "$scratch"
```
