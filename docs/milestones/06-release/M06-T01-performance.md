# M06-T01: Measure and tune representative workloads

- Status: partial JSON/LSP candidate measurements in preparation; broader release workload coverage incomplete.
- Priority: P1.
- Dependencies: M04-T01, M03-T03; also subject to the milestone gates.
- Implementation approval: user authorized unsupervised M06 work on2026-11-17, bounded to04:00Brisbane.
- User acceptance: pending.
- Automated test phase: pending user acceptance of the approved batch.

## Outcome

Performance claims are backed by reproducible measurements against pinned tools and hardware.

## Scope

Follow the [upstream-port implementation principles](../../../AGENTS.md#implementation-principles); record behavioral differences separately from Go representation changes.

Apply Q07's measurement-first policy: compare equivalent workloads and relevant options against pinned Prettier and parser references on the selected macOS arm64 target. Record intentional style differences and establish correctness against our accepted formatting contract rather than requiring identical Prettier output. Measure CLI startup, cold/warm throughput, peak memory, LSP-stdio edit latency, and recovery on damaged input separately. Choose any numerical targets from measured baselines; no unmeasured speedup is a release promise. VS Code extension measurements are deferred to M05. Profile before optimizing. Revisit the initial post-acceptance JSON baseline owned by M01-T03; this task owns subsequent tuning and release comparisons, not early baseline capture.

## User verification

User can reproduce the published commands and interpret medians/tails, workload sizes, exclusions, and regressions. Parser-only timing is not presented as end-to-end formatting performance. Any failed target is reported and resolved or explicitly deferred.

## Evidence and completion

No implementation, build/static-check results, user acceptance, or automated test results exist yet.

Before requesting acceptance, record exact manual commands/editor steps, expected results, the identifiable source snapshot, build/static-check evidence, and known limitations here. After explicit batch acceptance, add and run focused unit and functional tests for meaningful accepted behavior and failure cases; record results here.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
