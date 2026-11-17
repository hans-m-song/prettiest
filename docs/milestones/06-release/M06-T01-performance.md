# M06-T01: Measure and tune representative workloads

- Status: partial JSON/LSP measurement and profiling candidates; broader release workload coverage incomplete.
- Priority: P1.
- Dependencies: M04-T01, M03-T03; also subject to the milestone gates.
- Implementation approval: user authorized unsupervised M06 work on2026-11-17, bounded to04:00Brisbane.
- User acceptance: implemented overnight scope accepted on 2026-11-17 at `6c616f0`; unfinished parent scope remains open.
- Protection: focused tests for accepted parser/LSP/compiler behavior pass; see [acceptance record](../../verification/acceptance-2026-11-17.md).

## Outcome

Performance claims are backed by reproducible measurements against pinned tools and hardware.

## Scope

Follow the [upstream-port implementation principles](../../../AGENTS.md#implementation-principles); record behavioral differences separately from Go representation changes.

Apply Q07's measurement-first policy: compare equivalent workloads and relevant options against pinned Prettier and parser references on the selected macOS arm64 target. Record intentional style differences and establish correctness against our accepted formatting contract rather than requiring identical Prettier output. Measure CLI startup, cold/warm throughput, peak memory, LSP-stdio edit latency, and recovery on damaged input separately. Choose any numerical targets from measured baselines; no unmeasured speedup is a release promise. VS Code extension measurements are deferred to M05. Profile before optimizing. Revisit the initial post-acceptance JSON baseline owned by M01-T03; this task owns subsequent tuning and release comparisons, not early baseline capture.

## User verification

User can reproduce the published commands and interpret medians/tails, workload sizes, exclusions, and regressions. Parser-only timing is not presented as end-to-end formatting performance. Any failed target is reported and resolved or explicitly deferred.

## Evidence and completion

`scripts/measure-candidate.py` records fresh CLI timings/RSS and persistent LSP
initialization, open, formatting and edit-to-diagnostics timings, with exact
binary/driver/workload/output hashes. Independent source review closed output
overwrite, write-deadline, cleanup and timing-polling issues. Final
[CLI/LSP measurements](candidate-measurements-2026-11-17.md) use the frozen
binary from clean `7176f9a`, retaining all five samples. Independent data review
confirmed arithmetic, identities and method limits. Earlier runs affected by
timeout polling remain preliminary and are excluded from the final report.
Final delivery `6c616f0` contains the byte-identical measured CLI/LSP binary after
the final grammar-compiler addition; the report records this source distinction.

`scripts/profile-format/main.go` records CPU/allocs profiles and a timed-loop
TotalAlloc delta without correctness assertions. Its allocation-profile freshness
issue was fixed and re-reviewed. The [profiling record](profiling-2026-11-17.md)
retains the initial 50-iteration result and identifies compaction as a measured
allocation target. A separately reviewed capacity-only change reduced measured
TotalAlloc by 19.1% on that exact workload; paired source/binaries reproduce from
`fe61acf` plus the retained patch. No wall-time/general speedup is established.
Build/vet/gofmt and source review pass; no automated tests
were added or run. User acceptance remains pending.

Before requesting acceptance, record exact manual commands/editor steps, expected results, the identifiable source snapshot, build/static-check evidence, and known limitations here. After explicit batch acceptance, add and run focused unit and functional tests for meaningful accepted behavior and failure cases; record results here.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
