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
- Syntactic precedence, nested lexical precedence, regex flags, counted regex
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
