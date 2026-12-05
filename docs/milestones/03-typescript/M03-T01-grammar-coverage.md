# M03-T01: Compile the TypeScript grammar

- Status: partial implementation candidate — frontend, integer/named ordered precedence and production-edge aliases; full TypeScript compilation blocked.

[D21](../../decisions.md#agreed-direction) selects GoTreeSitter for TypeScript
inspection. This file retains the in-house compiler work and its evidence.
Development of that compiler’s TypeScript coverage is outside the inspection batch.
- Priority: P1.
- Dependencies: M00-T02, M01-T01; also subject to the milestone gates.
- Implementation approval: user authorized unsupervised M03 work on2026-11-17, bounded to04:00Brisbane.
- User acceptance: implemented overnight scope accepted on 2026-11-17 at `6c616f0`; unfinished parent scope remains open.
- Protection: focused tests for accepted parser/LSP/compiler behavior pass; see [acceptance record](../../verification/acceptance-2026-11-17.md).

## Outcome

The Go grammar compiler accepts the selected TypeScript definition with an explicit compatibility report.

## Scope

Follow the [upstream-port implementation principles](../../../AGENTS.md#implementation-principles); record behavioral differences separately from Go representation changes.

Implement required lexical and parse precedence, associativity, declared conflicts, dynamic precedence, fields, aliases, hidden/inline rules, extras, keyword handling, and grammar regex behavior. Resolve any additional constructs found during the pinned-grammar audit. Use the upstream Tree-sitter implementation as the starting point. TSX is deferred and excluded from this milestone's coverage.

## User verification

User runs the development compiler on the pinned grammar twice and compares generated-output digests. Inspect its feature report and generated symbol, field, alias, lexical-mode and external-symbol metadata. Every construct in the pinned input is either supported or explicitly blocks this task; no silent grammar rewriting is used to claim compatibility. This task verifies grammar compilation, not TypeScript runtime trees; representative tree inspection belongs to M03-T02 after scanner/runtime support exists.

## Evidence and completion

Six bounded slices are implemented and source-reviewed:

- Complete pinned non-TSX grammar/scanner inputs, notices and provenance;
  `DecodeExtended` preserves aliases, precedence, externals, conflicts, inline and
  word metadata, validating every rule. `grammar-gen -check [-json]` inventories
 229rules,10ordered externals and13default-strict-compiler blocker groups.
  Full TypeScript compilation/runtime is not enabled. Optional null word is
  treated as absent after a review correction; external-only metadata references
  remain an explicit frontend restriction outside this pinned grammar.
- `CompileExtended`/`grammar-gen -extended` compiles static integer syntactic
  PREC/PREC_LEFT/PREC_RIGHT with per-step metadata and scoped region restoration,
  adjacent-wrapper merging and upstream static LR resolution. Unsupported
  metadata is rejected even in unused rules. Default Compile/Decode stays strict;
  JSON tables remain byte-identical at SHAe328ffbe3497262a4161589df39bcd0922df803abaef48b8988fe9efe53eec1d.
- Production-edge aliases preserve adjacent-wrapper precedence and structural
  propagation from the pinned normalization algorithm. Optional aligned alias
  metadata uses table version 3 only when an alias survives normalization.
  Strict and recovered reductions use immutable aliased views; hidden symbols
  materialize a visible alias node. Version 3 publication removes unreachable
  replaced roots with the existing budgeted compaction. Version 2 JSON tables
  and the static-expression example remain byte-identical.
- Ordered named/symbol precedence follows the pin's original group scanning,
  numeric special cases and sequential reduction filtering. There is no global
  rank map or transitive closure. Completed reductions use the pinned item
  ordering; declared symbols compare by identity. Direct pair validation is
  bounded and rejects contradictory orderings, including in unused metadata.
  An explicit difference corrects the pin's mutated loop variable: `[z,a,b]`
  and `[b,z]` reject their reversed `z>b` relation instead of missing it.
- Extended compilation validates indirect cycles made entirely of single-symbol
  nonterminal productions after normalization. Iterative DFS checks all rules
  and auxiliaries, including unused ones, with bounded storage/work and concrete
  cycle paths. Direct self edges are excluded as in the pin; other unsupported
  conflicts still reject later. The strict compiler path is unchanged.
- Extended lexical patterns support exact, bounded and unbounded counted
  repetition through Go's syntax simplification. A conservative expansion bound
  checks arithmetic and remaining NFA/work budgets before simplification can
  allocate copies. Strict validation is unchanged. Go's count limit of 1000,
  including nested-product checks, remains an explicit compatibility restriction.

Build/vet/gofmt and source review passed. Manual repeated generator outputs were
stable. The checked-in [static expression example](examples/static-expression.json)
generates9symbols/6productions/11parse states/6lexer states in extended mode;
strict mode rejects its PREC_LEFT. Its generated-Go SHA is
e5f9b47fd678c1f406f7e2c6d4a999d407adc67e77a8fc10943b991f280ca9af
after the extended generated-source header was mapped to this task.
Earlier worker expression fixtures independently repeated
c1183ce91a7bac136c6f7afd2ba9039e6698ee24d702b037b83129765970d052
with the earlier header. Strict JSON's header/output is unchanged.

The [alias example](examples/production-edges.json) emits 8 symbols, 2 productions,
8 parse states and 6 lexer states. Repeated generation produced SHA256
d4fd28e05e3625959c6c65270006a8c7f802175cae66ff690a3fd36ae27f362c.
The worker's one-line input generated 8f848ca9…fbb1b; pretty-printing the checked-in
grammar changes its source digest and the generated header, not its tables.
Independent source review found no substantiated defect and build/vet passed.
This is compiler-output evidence, not runtime alias conformance. Aliases inside
lexical tokens or extras reject explicitly; hidden-terminal MISSING insertion
remains an existing runtime restriction. Incremental reuse remains JSON v2 only.

The [named expression example](examples/named-expression.json) generates the
same 9/6/11/6 dimensions as the integer example, with SHA256
4c64c78c965d4be2f5fee211494eb4557ae97c38efedfe7b9bee87da48b38abc.
Manual symbol-group reversal switched the selected reduction; separate unrelated
groups remained unresolved. Independent review found and closed two P2 defects:
generated-name collisions and insertion order affecting partial comparisons.
The corrected source passed independent build/vet/gofmt/diff checks. Named
lexical precedence still rejects, including in unused rules. These observations
do not establish broad compiler equivalence or runtime TypeScript coverage.

The [indirect-cycle example](examples/indirect-cycle.json) is productive but
contains `a -> b -> a`; extended compilation rejects it with that cycle and a
grammar path before table construction. Manual checks also covered a tail-entered
cycle and an acyclic input. Independent review and build/vet/gofmt/diff checks
passed. Deterministic symbol-ID traversal can choose a different first cycle
diagnostic from the pin's name-ordered traversal; validity is unchanged.

Fresh integrated review also found that EOF Accept bypassed the completed-item
precedence filter. The corrected compiler treats it as the augmented completion
with default metadata and a distinct identity. The [self-start example](examples/self-start.json)
compiles to 3 symbols, 2 productions, 3 parse states and 2 lexer states, eliminating
its negative-precedence self reduction in favor of Accept. Its generated SHA256 is
`9d5998611630fdcb1942eda4b29ac7f580d48e2d949a361ae601cce217f8fadf`.
Unresolved zero/default or unrelated named/default ties still reject. Independent
source re-review closed the finding; build/vet and all established generated
artifact digests passed unchanged.

The [counted-token example](examples/counted-tokens.json) combines `x{2}`,
`[0-9]{1,3}` and `z{2,}`. Extended compilation emits 5 symbols, 1 production,
5 parse states and 8 lexer states, SHA256
`04ffca77c2e96910f9594c55bdfa997be29b023e973363b3b98d0572efb4cc83`.
Strict mode rejects Repeat. Direct compiler observations also covered nesting,
zero-width rejection and oversized expansion rejection before simplification.
Independent source review checked nullable/empty/capture/nested bounds against
the installed Go implementation; no defect remained. Build/vet/gofmt/diff pass;
the established JSON and other extended-example digests remain unchanged.

Known blockers remain: dynamic precedence, declared conflicts and
GLR, scanners/externals, inline/word handling and remaining regex semantics.
No TypeScript tables, runtime registration or formatter is claimed. User
acceptance and automated protection remain pending. The
[guide](../../verification/overnight-2026-11-17.md) gives repeatable steps.

Before requesting acceptance, record exact manual commands/editor steps, expected results, the identifiable source snapshot, build/static-check evidence, and known limitations here. After explicit batch acceptance, add and run focused unit and functional tests for meaningful accepted behavior and failure cases; record results here.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
