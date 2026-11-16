# M00-T02: Validate the Go parser design

- Status: complete.
- Priority: P0.
- Dependencies: M00-T01; also subject to the milestone gates.
- Planning execution approval: user authorized M00 on 2026-11-16; source implementation approval remains pending.
- User acceptance: accepted on 2026-11-16 after the M00 walkthrough and open-question resolution; accepted design snapshot M00-2026-11-16-20d178c3.
- Source build/test phase: not applicable; this task produces planning documents only.

## Outcome

Define the Go translation of Tree-sitter's grammar compiler, lexer, tree, recovery, scanner, and incremental-state implementation using JSON and TypeScript requirements.

## Scope

Follow the [upstream-port implementation principles](../../../AGENTS.md#implementation-principles); record behavioral differences separately from Go representation changes.

Inventory pinned upstream compiler/runtime sources and JSON/TypeScript grammars. Use Tree-sitter's implementation as the starting point for the Go translation and identify necessary changes rather than reopening the fresh-implementation choice. Identify required regex semantics, LR/GLR behavior, conflict handling, contextual lexing, and scanner state. Record upstream differences; TSX coverage is deferred. Specify source-retention and resource-limit invariants. Record attribution requirements for reused material.

## User verification

A design review traces representative valid, ambiguous, malformed, and edited input through the proposed engine. Unsupported features and staged support are explicit; no Tree-sitter equivalence or speedup is claimed.

## Evidence and completion

Prepared the [parser/compiler design](parser-design.md), [source pins](upstream-sources.md) and [B01–B03 source proposal](first-source-batches.md) under snapshot `M00-2026-11-16-20d178c3` (full digest in the milestone README). Separate compiler/runtime investigators inspected pinned sources; an independent technical review found no substantiated P1/P2 defect, and a minor source-list wording issue was corrected. A targeted batch-gate review also found no P1/P2 issue. See [review evidence](review.md).

Manual review: inspect the JSON/TypeScript feature matrix, compiler/runtime translation map, recovery/scanner contracts, snapshot ownership, logical limits and example traces. These are source-backed design proposals, not demonstrated Go behavior. The user accepted this documentation task on 2026-11-16. No source implementation, source builds or behavioral tests were performed.

Acceptance evidence includes the exact document snapshot, upstream source pins, compiler/runtime/scanner translation map, staged grammar coverage, tree/resource-limit interfaces, and design-review evidence in this task and the review packet, including concrete examples and known limits. The accepted documentation task is complete; obtain separate approval before a source batch.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
