# B01 compiler translation

`Compile` consumes build-time grammar JSON and produces the internal Go table
format. It does not evaluate grammar JavaScript or load application-time grammars.

The source reference is Tree-sitter commit
`3fb7be49145acfb07e33b61ed5689e2b6771b2e9`, under `crates/generate/src`:

| Local module | Upstream source and retained algorithm |
| --- | --- |
| `../grammar/decode.go` | `parse_grammar.rs`: tagged rules, source rule order/start rule, metadata validation |
| `compile.go` | `prepare_grammar/{extract_tokens,expand_repeats,flatten_grammar}.rs`: named lexical variables, anonymous literals, binary repetition, production alternatives and fields |
| `parser.go` | `build_tables/{item,item_set_builder,build_parse_table}.rs`: production/dot/lookahead items, FIRST sets, lookahead closure, shift/reduce transitions |
| `lexer.go` | `prepare_grammar/expand_tokens.rs`, `nfa.rs`, `build_tables/build_lex_table.rs`: lexical character sets, epsilon NFA, subset DFA and contextual token eligibility |
| `unicode.go` | Pinned `regex-syntax` 0.8.11 Unicode 16.0.0 classes, selected by Tree-sitter's `Cargo.lock` |

The supported slice covers the 12 forms observed in the JSON input, including
lexical `PREC`, named/anonymous symbols, hidden rules, fields, terminal extras,
and supertype metadata. Unsupported forms and behavior-bearing metadata produce
errors with rule paths, including in unused rules. `$schema` and `inherits` are
informational strings and trigger no fetching or inheritance.

Deliberate representation and scope differences:

- Canonical LR(1) states retain full lookahead identity. Upstream compact-state
  merging and table minimization are not translated or claimed equivalent.
- Binary repeat expansion is retained. Only a shift/reduce conflict whose
  conflicting kernels share one auxiliary parent and whose reduction is exactly
  `R -> R R` is grouped deterministically by reduction. The runtime flattens these
  hidden nodes. Upstream retains this ambiguity with `is_repetition` for GLR.
  Every other unresolved conflict is rejected.
- The global DFA retains all accept candidates and sorted `Live` token sets.
  `Live` comes from NFA paths to completion; runtime parser-state filtering can
  prune scans immediately when no eligible token remains. There are no generated
  per-parser-state lexer entry points, keyword tables, or external scanners.
- Go `regexp/syntax` supplies supported lexical HIR and epsilon instructions,
  never runtime matching. Unicode digit/whitespace classes use explicit pinned
  ranges rather than Go's Unicode version. Optimized exact rune alternatives
  such as `e|E` have their factored case sets materialized as DFA edges.
  The Unicode shorthand expansion is an accepted local behavior difference:
  pinned `expand_tokens.rs` rewrites these shorthands to ASCII before regex
  parsing. The original design incorrectly inferred equivalence from its regex
  library; that premise was corrected on 2026-11-17. JSON tables remain unchanged.
- The default strict compiler rejects syntactic precedence; the opt-in extended
  compiler adds integer/named ordered precedence and production-edge aliases.
  The extended compiler also adds budgeted counted repetition; the strict
  compiler retains its prior rejection. Nested lexical precedence, regex flags,
  repetition, word/property classes, class set operations, anchors and lookaround
  are rejected. The JSON input needs none of these. Ordinary captures,
  alternation, concatenation, character classes and `?`, `*`, `+` are supported.
- Equivalent productions/repeat expressions are not structurally interned;
  grammars requiring conflict disambiguation remain outside this slice.
- The source-input, grammar-depth, symbol, state, entry and logical-work guards
  are project-specific. Context cancellation returns an error with no partial
  language. Recovery and incremental reuse belong to later batches.

The table schema and toolchain are internal contracts. Source/build/static
inspection is implementation evidence, not user acceptance or upstream parity.
Focused automated protection follows explicit batch acceptance.

## B02 recovery eligibility

`recovery_context.go` translates `build_tables.rs::get_following_tokens` and
`build_tables/coincident_tokens.rs`: FIRST/LAST-derived following tokens and
terminal coincidence, including separately stored extra actions.
`recovery_tokens.go` translates `build_tables/token_conflicts.rs` and
`build_tables.rs::populate_error_state`, using separator-prefix NFA copies from
`prepare_grammar/expand_tokens.rs`. Only inline extras become separator prefixes;
named comment extras remain tokens. Implicit precedence distinguishes immediate
and literal rules.

Pairwise NFA state sets retain directional same-string, prefix, continuation and
separator conflict status. Go uses exact state-set keys rather than the pin's
64-bit probabilistic visited keys. Character intervals may remain split instead
of unioning disjoint ranges with the same successors; their ORed conflict status
is unchanged. Context/work limits cover the analysis and cancellable sorting.

Table version 2 adds sorted `RecoveryTokens`, kept separate from normal state
zero. For the pinned JSON input, eligibility excludes string_content but includes
escape_sequence; ordinary lexer/parser table data is unchanged. Word-token,
keyword and external-scanner behavior is still unsupported by this compiler
slice. [Recovery notes](../../docs/milestones/01-json-cli/recovery.md) describe
runtime dispatch and candidate behavior. B02 remains subject to its own acceptance
and post-acceptance protection gate.

## M03 extended preparation

`precedence.go` maps the pinned rules/flattening metadata to per-step precedence,
associativity, fields and aliases. `precedence_order.go` maps `prepare_grammar.rs`
and `build_tables/{item,build_parse_table}.rs`: direct pair validation, original
ordered name/symbol comparisons, completed-item ordering and sequential action
filtering, including augmented Accept. Its validation deliberately corrects the
pin's mutated inner-loop pair value; see M03-T01 for the counterexample.

`recursion.go` maps `prepare_grammar.rs`'s indirect single-nonterminal cycle check
to a bounded iterative DFS over symbol IDs. Direct self edges are excluded;
other unresolved conflicts still reject. ID ordering can select a different
first diagnostic cycle from the pin's name ordering without changing validity.

These opt-in compiler slices do not enable full TypeScript parsing/formatting,
GLR, scanners, inline/word handling, dynamic precedence or full regex semantics.
Strict JSON generation remains unchanged. Optional production aliases use
version 3 tables; alias-free tables retain version 2.

`lexer.go`'s extended counted-repetition bound accounts for Go 1.27.1
`regexp/syntax.Simplify`'s copies and optional/loop branches before allocation.
It guards multiplication/addition and charges expanded work. Count/product
limits imposed by Go's parser remain explicit; this does not claim complete
Rust regex-syntax compatibility or change accepted JSON's shorthand behavior.
