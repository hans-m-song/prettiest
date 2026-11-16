# M04-T01: Reuse trees after document edits

- Status: partial candidate — real conservative JSON suffix reuse; full scanner-aware M04 incomplete.
- Priority: P1.
- Dependencies: M03-T02, M02-T01; also subject to the milestone gates.
- Implementation approval: user authorized unsupervised M04 work on2026-11-17, bounded to04:00Brisbane; JSON foundation proceeds while TypeScript remains incomplete.
- User acceptance: pending.
- Automated test phase: pending user acceptance of the approved batch.

## Outcome

The long-running server reparses edits using reusable syntax and scanner context.

## Scope

Follow the [upstream-port implementation principles](../../../AGENTS.md#implementation-principles); record behavioral differences separately from Go representation changes.

Implement edit mapping, immutable/versioned tree snapshots, reuse eligibility, scanner-context restoration, and invalidation. Full reparsing remains a correctness fallback. Do not promise bounded local work for every edit.

## User verification

User exercises sequential edits and undo before, inside, and after nested constructs, including comment/string boundaries and Unicode. Incremental and fresh parses agree on node kinds, fields, named/anonymous status, byte and point spans, ERROR/MISSING metadata, source slices, relevant diagnostics, and formatting results. Older snapshots remain unchanged. Measurements show actual reuse for suitable edits. Show representative manual evidence before acceptance; focused automated equivalence checks follow batch acceptance.

## Evidence and completion

`parse.Reparse` retains immutable, selected object/array/string metadata and
skips their descendant lexing/reductions in the real parse loop when entry state,
skipped mode, language identity and a byte-identical suffix throughEOF match.
This conservative suffix requirement replaces finer lookahead-dependency tracking
in this foundation. Root, recovery and named-extra contexts are excluded. A fresh
fallback carries cumulative work. Nodes are cloned/remapped with anchored points;
this is parser-work reuse with copying, not structural sharing.

CLI inspection supports `--previous`, `--incremental`, `--summary`, and optional
JSON reuse counters. LSP uses `FormatSnapshot` and bounded prior-parse caches;
the CLI's normal Format/Recover paths remain fresh. RFC validation still scans
the current document and invalid input never produces formatting edits.

Build/vet and independent parser/integration source reviews passed. Manual
49-byte sample:2subtrees/33bytes reused, lexer39vs133scanned bytes, parser23vs66
dispatches;32nodes cloned. Multiline25-byte sample:1subtree/18bytes reused,
lexer17vs78, dispatch14vs45; fresh/reused source/root/nodes/diagnostics JSON hashes
both53c2c3f50ef59b5bf5c286c106f64c58afb996cbaac788d057f300f8a771d6ee.
Missing-comma and comment examples report fresh fallback with0reused spans.

Limits: deterministic scannerless JSONv2 only; tables must remain immutable;
unchanged-source requests currently fresh-parse. Reused roots retain only their
own cache entry, so a later nested edit may lose descendant reuse and fresh-parse.
TypeScript/scanner contexts, prefix reuse and full Tree-sitter invalidation remain
unfinished. Old-snapshot immutability is source-reviewed; no broad automated
equivalence/cancellation suite has run. User acceptance/protection remain pending.
See [verification steps](../../verification/overnight-2026-11-17.md).

Before requesting acceptance, record exact manual commands/editor steps, expected results, the identifiable source snapshot, build/static-check evidence, and known limitations here. After explicit batch acceptance, add and run focused unit and functional tests for meaningful accepted behavior and failure cases; record results here.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
