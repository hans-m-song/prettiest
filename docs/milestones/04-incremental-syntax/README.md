# M04: Deliver incremental syntax functionality

**Reconciled status, 3 December 2026.** Closed for accepted JSON suffix and unchanged-snapshot reuse. Cross-language incremental candidates and resource/equivalence qualification continue in M09. [Follow-up register](../09-follow-ups/README.md)

## Original scope and evidence

Reuse unaffected syntax after edits. General query-language support is explicitly deferred outside this milestone's release requirements.

- Priority: P1.
- Proposed order: 5.
- Milestone dependencies: M03.
- Status: JSON suffix and unchanged-snapshot reuse has accepted coverage. The current candidate extends incremental CLI inspection to CSS, Go and Swift alongside TypeScript, and adds editor tree reuse. Interactive verification, scanner-aware equivalence and resource measurements remain open.
- Completion: all included tasks user accepted, focused protection tests completed, and any deferrals explicitly reconciled.

## Tasks

- [M04-T01: Reuse trees after document edits](M04-T01-incremental-parsing.md)
- [M04-T02: Expose the agreed syntax query surface](M04-T02-syntax-queries.md) — deferred P2; not required for M04 completion or CLI/LSP packaging.

Apply the [batch gates](../../roadmap.md#ordering-and-gates). Task files own detailed status and evidence.

[Back to roadmap](../../roadmap.md)
