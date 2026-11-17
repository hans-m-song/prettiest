# M04-T01: Reuse trees after document edits

- Status: partial candidate — real conservative JSON suffix reuse; full scanner-aware M04 incomplete.
- Priority: P1.
- Dependencies: M03-T02, M02-T01; also subject to the milestone gates.
- Implementation approval: user authorized unsupervised M04 work on2026-11-17, bounded to04:00Brisbane; JSON foundation proceeds while TypeScript remains incomplete.
- User acceptance: implemented overnight scope accepted on 2026-11-17 at `6c616f0`; unfinished parent scope remains open.
- Protection: focused tests for accepted parser/LSP/compiler behavior pass; see [acceptance record](../../verification/acceptance-2026-11-17.md).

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
edited-source reuse copies storage. An exactly unchanged eligible snapshot instead
shares its immutable tree/cache, returning a new result and independent counters.
The charged equality scan and ordinary runtime/table validation still run;
validation, printing and rendering are repeated by the formatter.

CLI inspection supports `--previous`, `--incremental`, `--summary`, and optional
JSON reuse counters. LSP uses `FormatSnapshot` and bounded prior-parse caches;
the CLI's normal Format/Recover paths remain fresh. RFC validation still scans
the current document and invalid input never produces formatting edits.

A subsequent candidate preserves cached descendants when cloning a reused
root, remapping their node IDs and anchored positions into the new snapshot.
This lets a later edit inside that root reuse an unaffected tail. Cache entry
and parser-work bounds remain in force. `inspect --previous` can be repeated
up to 16 times, oldest first; only the final snapshot/tree/counters are printed.
Independent source review found no substantiated defect; build/vet/gofmt and
whitespace checks passed. User acceptance and automated protection remain pending.

Build/vet and independent parser/integration source reviews passed. Manual
49-byte sample:2subtrees/33bytes reused, lexer39vs133scanned bytes, parser23vs66
dispatches;32nodes cloned. Multiline25-byte sample:1subtree/18bytes reused,
lexer17vs78, dispatch14vs45; fresh/reused source/root/nodes/diagnostics JSON hashes
both53c2c3f50ef59b5bf5c286c106f64c58afb996cbaac788d057f300f8a771d6ee.
Missing-comma and comment examples report fresh fallback with0reused spans.

Sequential manual example: a head edit first reuses the tail array; a subsequent
edit inside its first object still reuses 2 subtrees/18 bytes, clones 25 nodes,
and reports 103 inspected bytes/52 dispatches versus fresh 163/82 on 52 bytes
of input. The final tree has 58 nodes and no syntax diagnostics. This is narrow
manual evidence, not a broad equivalence suite.

A 62-byte multiline/emoji chain reuses 2 subtrees/23 bytes. Fresh and reused
source/root/nodes/complete/diagnostics projections both hash to
`572a00a081ce9d1714e4f83ba549202fe1407eadda2b8d5bb24f600499b09949`.
An unchanged 50-byte snapshot reports one whole snapshot/50 bytes reused, zero
clones, zero lexer bytes and zero dispatches; a following nested edit and undo
still reuse two unaffected subtrees. Independent unchanged-snapshot review found
no substantiated defect; build/vet/gofmt/diff checks passed. This does not prove
cancellation or broad incremental equivalence at runtime.

Limits: deterministic scannerless JSONv2 only; tables must remain immutable.
Cache bounds can omit entries. Changed-source roots remain excluded; only exact
unchanged snapshots share the whole tree.
TypeScript/scanner contexts, prefix reuse and full Tree-sitter invalidation remain
unfinished. Old-snapshot immutability is source-reviewed; no broad automated
equivalence/cancellation suite has run. User acceptance/protection remain pending.
See [verification steps](../../verification/overnight-2026-11-17.md).

Before requesting acceptance, record exact manual commands/editor steps, expected results, the identifiable source snapshot, build/static-check evidence, and known limitations here. After explicit batch acceptance, add and run focused unit and functional tests for meaningful accepted behavior and failure cases; record results here.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
