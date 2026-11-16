# B01 implementation scope

B01 implements M01-T01's grammar-to-tree path. Its task record owns delivery
status and acceptance evidence. Recovery (B02) and formatting (B03) remain later
slices; this is not a completed tolerant parser or a performance claim.

This document records the accepted B01 scope. The current
[B02 recovery extension](recovery.md) adds table version 2 and tolerant inspection
without changing the ordinary JSON parse/lex tables. Its task owns separate
acceptance.

```text
grammars/json/grammar.json
       | grammar-gen (build time)
       v
internal/languages/json/tables_generated.go
       | Go build
       v
prettiest inspect -> contextual DFA lexer -> LR reductions -> source-backed tree
```

## Inputs and artifact manifest

[JSON provenance](../../../grammars/json/provenance.json) is the artifact-associated
manifest: upstream pin/blob, grammar digest, local exponent-sign delta, generated
artifact path, compiler format version and supported feature set. The generated
Go definition repeats the input digest and format version. No generation step
downloads source or evaluates JavaScript; the executable reads no grammar files.
Required source notices live in [third_party](../../../third_party/NOTICES.md).

The initial toolchain is Go 1.27.1 on macOS arm64, recorded in go.mod. The module
has no third-party Go dependencies and builds with CGO_ENABLED=0.

## Translation map

Tree-sitter reference: `3fb7be49145acfb07e33b61ed5689e2b6771b2e9` (v0.27.2).

| Local code | Pinned upstream responsibility |
| --- | --- |
| `internal/grammar/decode.go` | `crates/generate/src/parse_grammar.rs`: ordered tagged rules and metadata |
| `internal/generate/compile.go` | `prepare_grammar/{extract_tokens,expand_repeats,flatten_grammar}.rs`: lexical symbols, binary repetitions and production/field expansion |
| `internal/generate/parser.go` | `build_tables/{item,item_set_builder,build_parse_table}.rs`: FIRST sets, LR lookahead closure, transitions and conflict detection |
| `internal/generate/lexer.go` | `prepare_grammar/expand_tokens.rs`, `nfa.rs`, `build_tables/build_lex_table.rs`: character sets, epsilon NFA and subset DFA |
| `internal/parse` | `lib/src/{parser,lexer,language}.c`: contextual tokens and a single shift/reduce stack; `stack.c` candidate branching is deferred |
| `internal/syntax` | `lib/src/{subtree,node}.c`: source-associated visible nodes, flattened hidden symbols, fields and byte/point ranges; Go snapshot ownership replaces C storage |
| `cmd/grammar-gen`, `internal/table`, `internal/languages` | Internal Go table emission/registration instead of generated C ABI |
| `cmd/prettiest` | Project CLI: inspection and serialization; no Prettier printer is implemented yet |

[Compiler notes](../../../internal/generate/README.md) record the detailed subset
and deliberate algorithm/representation differences. Unicode classes come from
regex-syntax 0.8.11's Unicode 16 data, selected by the pinned Tree-sitter lockfile.

## Observable boundaries

- All 12 forms observed in the JSON grammar are handled in their required
  positions. `PREC` is lexical only. Unsupported syntax/metadata fails explicitly
  with rule paths, including in unused rules. This is not general grammar support.
- Tables use canonical LR(1) states without upstream minimization. A narrow
  auxiliary binary-repeat conflict is grouped deterministically and flattened;
  other unresolved conflicts are errors. General GLR is deferred.
- A global DFA retains eligible completions and reachable-token sets; each
  parser state prunes irrelevant lexical paths. Selection compares precedence,
  length, literal specificity and rule order. There is no runtime regex engine.
- Published parser snapshots retain the complete source, expose protected node
  storage and copy child slices for readers. These internal types are not a
  stable public API. Incremental sharing/relative subtree storage is deferred.
- Visible spans are half-open UTF-8 byte ranges. Points use zero-based rows and
  byte columns. The inspection document root deliberately covers the entire
  retained source, including leading/trailing whitespace. Named comment extras
  are attached to the deepest containing visible node after parsing; exact
  upstream extra-parent placement is not claimed for this slice.
- The pinned grammar accepts comments, empty/multiple documents and broader
  Unicode numbers/whitespace. Inspection is a grammar view, not RFC 8259
  validation. The separate validity pass belongs to B03.
- Syntax failure returns a location and expected symbols with an explicit
  "recovery not implemented in B01" message. It produces no successful tree dump.
  Incomplete work is discarded; no recovery tree, formatting or file write exists.
- Source, nodes, depth, table dimensions, logical work and tree-dump size have
  explicit guards. Cancellation is checked during construction and processing.
  These are logical limits, not a hard memory or wall-clock guarantee.

Reproducible build and acceptance commands belong to
[M01-T01](M01-T01-grammar-compilation.md).
