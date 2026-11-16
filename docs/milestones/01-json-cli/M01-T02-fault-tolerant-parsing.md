# M01-T02: Recover useful JSON trees

- Status: proposed.
- Priority: P0.
- Dependencies: M01-T01; also subject to the milestone gates.
- Implementation approval: pending.
- User acceptance: pending.
- Automated test phase: pending user acceptance of the approved batch.

## Outcome

Incomplete and malformed JSON yields a source-preserving tree plus diagnostics, while valid regions remain inspectable.

## Scope

Follow the [upstream-port implementation principles](../../../AGENTS.md#implementation-principles); record behavioral differences separately from Go representation changes.

Implement recovery, error nodes, explicit missing-syntax markers, cancellation/resource limits, and progress guarantees for the initial language, using pinned Tree-sitter behavior as the recovery reference under D08. Recovery insertions are tree metadata, not edits to the original source. Preserve original source bytes; do not assume whitespace is emitted as ordinary syntax nodes.

## User verification

Inspect missing commas/brackets, extra tokens, unfinished strings, and nested damage. Later valid values remain discoverable where recovery permits; the source can be reconstructed exactly. Limits return an explicit incomplete result rather than hanging.

## Evidence and completion

No implementation, build/static-check results, user acceptance, or automated test results exist yet.

Before requesting acceptance, record exact manual commands/editor steps, expected results, the identifiable source snapshot, build/static-check evidence, and known limitations here. After explicit batch acceptance, add and run focused unit and functional tests for meaningful accepted behavior and failure cases; record results here.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
