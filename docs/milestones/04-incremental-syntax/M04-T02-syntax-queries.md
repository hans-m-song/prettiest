# M04-T02: Expose the agreed syntax query surface

- Status: deferred under user-delegated recommendation; outside the CLI/LSP release gate.
- Priority: P2.
- Dependencies: M04-T01; also subject to the milestone gates.
- Implementation approval: pending.
- User acceptance: pending.
- Automated test phase: pending user acceptance of the approved batch.

## Outcome

Built-in syntax queries or inspection operations can select named nodes and fields from recovered trees.

## Scope

Q06 is resolved by deferring general query-language and stable public-Go-API compatibility. Keep source/tree inspection in the core CLI. If this task is later resumed, agree a bounded matching/capture/predicate vocabulary and error behavior before source work. Queries shipped with languages remain built in; inspection does not introduce dynamic grammar loading or a plugin system. This task is not a prerequisite for M04 completion or M06 packaging.

## User verification

User runs the agreed queries on valid and damaged JSON/TypeScript examples and receives correct captures and source ranges. Unsupported predicates or syntax fail explicitly. If Q06 defers queries, explicitly defer this task rather than silently dropping it.

## Evidence and completion

No implementation, build/static-check results, user acceptance, or automated test results exist yet.

Before requesting acceptance, record exact manual commands/editor steps, expected results, the identifiable source snapshot, build/static-check evidence, and known limitations here. After explicit batch acceptance, add and run focused unit and functional tests for meaningful accepted behavior and failure cases; record results here.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
