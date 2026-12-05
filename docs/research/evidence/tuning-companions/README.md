# Companion linter comparisons

Use the [existing fixture/oracle script](../../../../scripts/benchmark-lint-upstream.py). Install or select ESLint 10.15.0 and golangci-lint 2.14.0 on PATH. Run on Darwin ARM64 with a warm Go build cache and a dedicated writable lint cache.

```sh
python3 docs/research/evidence/tuning-companions/measure.py "$scratch/companions.csv" --binary bin/resource-spikes/prettiest --samples 9 --warmups 2 --companions
```

The driver reuses the exact upstream commands, temporary fixture construction and diagnostic normalization from the original harness. The per-child wait4 statistics and a sampled simultaneous sum of resident bytes for the active child and its descendants are reported separately. Apple exposes process task resident size via proc_pidinfo flavor PROC_PIDTASKINFO; proc_listchildpids restricts the sample to the target subtree. The three-millisecond polling interval adds timing granularity and may miss short-lived processes. CPU includes process accounting as returned by wait4.
