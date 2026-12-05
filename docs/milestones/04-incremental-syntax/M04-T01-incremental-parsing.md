# M04-T01: Reuse trees after document edits

- Status: partial delivery. JSON reuse has accepted coverage. The December cross-language candidate awaits verification. Scanner-aware equivalence across edit sequences remains open.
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

## TypeScript incremental inspection candidate — 2026-11-29

The new `internal/typescript` adapter wraps GoTreeSitter v0.57.0 `ParseStrict` and `ParseIncrementalStrict`. `Reparse` finds one changed span by matching the common prefix and suffix, aligns those boundaries to UTF-8 code points, derives Tree-sitter byte points, and applies the edit to a copied previous tree. The previous snapshot remains available to the caller. The copy cost has not been measured and belongs in the final performance phase.

`inspect --language typescript --previous OLD.ts NEW.ts --summary` and `--json` now expose TypeScript incremental metadata. Repeated `--previous` paths are applied oldest first, matching the JSON inspection contract. The summary distinguishes the old-tree route from compact-path reuse counters because the GoTreeSitter runtime reports compact subtree counts only on that path.

Manual observation used 500 valid TypeScript declarations (14,316 bytes), changed one integer literal to a longer literal, then compared incremental and fresh `inspect --json` trees and diagnostics after removing the incremental metadata. They matched. GoTreeSitter reported its old-tree route selected. Compact-path telemetry reported zero subtrees and bytes, which does not measure reuse on its other incremental route. `go build` and `go vet` with the selected grammar tags passed. No automated test was added or run. This sample does not establish broad semantic equivalence, allocation savings, edit latency, or scanner boundary correctness. TypeScript incremental inspection awaits user verification and focused regression coverage after acceptance.

## Cross-language incremental syntax candidate, 2 December 2026

The GoTreeSitter adapter shares edit and snapshot handling across CSS, Go, Swift, Python and TypeScript. On an eligible change it applies the replacement to a private tree copy and requests a strict incremental parse. Each grammar and its external scanner can select a fresh parse. When the previous tree contains recovery syntax, the incremental parser fails, or its output contains recovery syntax, the adapter uses a fresh parse. JSON continues through its existing incremental parser.

| Consumer | What the candidate reuses |
| --- | --- |
| CSS live analysis and document formatting | Eligible changed trees can use the pinned CSS scanner and old-tree parser. |
| Python, Swift and TypeScript editor requests | An eligible unchanged document can reuse its tree, including Python lint and TypeScript selection formatting. Changed contents use a fresh parse under the existing work limits. |
| CSS, Go and Swift CLI inspection | The inspector passes a prior snapshot when eligible. The Go and Swift grammars can select different routes for the same kind of edit. |
| Go document formatting and Terraform editor features | Both continue through their existing language-specific paths. |

The editor considers clean trees for documents up to 1 MiB. It charges an estimated maximum of 8 MiB per tree and 32 MiB across cached entries. These budgets govern cache admission, not process RSS. CSS edits can retain an earlier arena, so prior estimated weight counts against the next cache entry. Eviction, close, and cancellation release obsolete snapshots after their active worker has finished using them.

### Candidate evidence

The macOS ARM64 0.0.21 VSIX at `bin/prettiest-local-0.0.21-darwin-arm64.vsix` embeds the same binary as `bin/m04-incremental-2026-12-02/prettiest-darwin-arm64/prettiest` (SHA-256 `1c034dbd9ef218d3793f1fa4170708fa198d865853eeb7fdd882f564ec9db375`). Full release-grammar build and vet passed. The packaged manifest activates on CSS and Python.

Manual CLI inspection changed a numeric literal in a copy of the Go CSS formatter (8,051 bytes, 3,103 nodes) and a width from 10px to 11px in a three-rule CSS document (74 bytes, 44 nodes). Both reported the old-tree route and zero compact subtree counters. For each, removing the incremental metadata yielded identical serialized fresh and incremental trees and diagnostics. Editor verification and broader equivalence and performance evidence are pending. Automated tests were deferred until acceptance.

### Verifying an edit

Save two versions of a CSS, Go or Swift file. Make one change in the middle of a declaration while leaving surrounding declarations intact. With the candidate CLI, compare the tree and diagnostics for the final version (substitute CSS or Swift filenames to repeat).

```sh
prettiest inspect --summary --previous before.go after.go
prettiest inspect --json --previous before.go after.go
prettiest inspect --json after.go
```

The tree and diagnostics should agree. The incremental report identifies the chosen parser route. The runtime can select a route with no compact-subtree count. Repeat with an unterminated string or comment, then repair it in a third snapshot. Repeated `--previous` flags take the snapshots in chronological order.

In VS Code, use Prettiest as the formatter. In a flat CSS ruleset change one property value, format the document, and compare it with formatting after closing and reopening it. With a Python file open, add a bare `except:` to a try statement and check for E722. Change it to `except ValueError:` and check that the finding clears. Format, then close and reopen the file. The final diagnostics and formatting should agree. In Swift, edit and format a supported top-level property. In TypeScript, edit a supported declaration and compare document and selection formatting before and after reopening. Editor output alone cannot establish which parser route ran.

After acceptance, compare incremental and fresh trees, diagnostics and formatted output across nested edits, Unicode, newline changes, scanner boundaries, error recovery, rapid version changes, cancellation and close/reopen. Measure retained memory and edit latency separately before claiming a speedup.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
