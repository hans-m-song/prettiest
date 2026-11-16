# B02 recovery implementation notes

B02 extends the existing inspection path; it adds no viewer, formatting or file
writes. [M01-T02](M01-T02-fault-tolerant-parsing.md) owns status, acceptance and
verification evidence. B02 is accepted and protected.

## Reference and representation

The reference remains Tree-sitter v0.27.2, commit
`3fb7be49145acfb07e33b61ed5689e2b6771b2e9`:

- `lib/src/parser.c`: potential reductions (1107–1223), recover-to-state/error
  skipping (1225–1480), missing-token candidates (1481–1573), version comparison
  (244–285) and pruning/resume (1814–1913).
- `lib/src/stack.c`: candidate versions, summaries and compatible paths;
  Go graph nodes and immutable semantic values replace C reference counting.
- `lib/src/error_costs.h`: recovery 500, missing tree 110, skipped tree 100,
  skipped line 30, skipped byte 1. A missing leaf includes the recovery cost.
- `crates/generate/src/build_tables.rs::populate_error_state`: error-mode token
  selection from lexical conflicts and coincident tokens.

The source map records responsibilities, not an equivalence or performance claim.
All required notices remain in third_party/tree-sitter/LICENSE.

The internal table format advances to version 2 with an explicit RecoveryTokens
list. Ordinary parser state zero remains the canonical LR initial state. Error
mode is separate Go control state, representing upstream error-state Recover
dispatch without copying its C ABI/state numbering. Recovery lexing must not
simply enable every terminal: the pinned JSON error set excludes string_content
but includes escape_sequence despite both being immediate tokens.

The strict B01 Parse entry point remains available. Recover returns a complete
inspection result containing the chosen immutable tree, diagnostics and recovery
counters, or a cancellation/budget/operational error with no successful dump.
Speculative versions must share only immutable values. Abandoned candidate nodes
must not appear in the published indexed node list.

The recovery implementation is divided into `recovery_runtime.go` (scheduler,
potential reductions, error handling, missing insertion and pruning),
`recovery_stack.go` (shared heads/links, recursive compatible-predecessor merging,
pop enumeration and summaries), and `recovery_values.go` (source-backed semantic
values, ERROR grouping/costs, selected-tree publication). `recovery.go` holds the
entry point, result types, shared limits and work-aware sort helper.

Six heads can be retained, with four temporary overflow heads. Each graph node
can retain eight links; up to 64 concurrent pop/summary iterators follow the
pin's in-place ordering. These limits apply to graph nodes and heads rather than
truncating all alternatives to eight whole-stack paths. Syntax values remain
immutable while internal graph links are merged during one parse request.

Candidate cost and progress are distinct: direct visible children affect skipped
tree cost, while visible descendants affect progress-based pruning. Missing
leaves cost 610. ERROR extents and nested internal error grouping follow the
pinned refund rules. Positive-error-cost ties select the later tree, with no
dynamic precedence in this JSON scope. Missing markers use the stack boundary
before unrepresented trailing whitespace; the document root still covers the
complete retained source as documented in B01.

## Observable behavior

- Existing `inspect` displays recovered ERROR nodes and zero-width MISSING
  markers. Inserted syntax is metadata; source bytes never change.
- Text diagnostics go to stderr. Syntax-damaged inspection returns status 2
  while still emitting its complete inspection tree. Operational failures emit
  no successful tree dump. Status 0 means no parser syntax diagnostics; the
  separate RFC 8259 validity pass is still deferred to B03.
- JSON dumps keep source/root/nodes and add complete, diagnostics and recovery
  counters. Invalid UTF-8 is retained in the tree source. Because JSON strings
  replace invalid UTF-8, such dumps additionally include sourceBytesBase64 for
  exact byte reconstruction.
- Choose among candidate paths using the pinned costs/order and bounded
  exploration, rather than committing to the first repair. Initial controls are
  six active versions, four overflow versions, summary depth 16 and eight links;
  the implementation must record any material difference from those controls.
- Recovery work is limited to one million operations within the total parser
  work budget of 32 million. Source/node/depth/output guards remain; long loops
  must charge work and poll cancellation. These are not hard time/memory bounds.
- Go additionally limits graph stack-node allocations to four million, separately
  from the syntax-node guard. Failed lexical scans retain their consumed cursor
  so raw error regions progress without repeatedly rescanning an unfinished token.

Source mappings, actual deviations, dimensions and observed examples are recorded
in the task. Automated tests were deferred until user acceptance; focused
protection and its results are now recorded there.
