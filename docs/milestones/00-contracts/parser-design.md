# M00-T02 — Go parser and formatter design

Status: **accepted on 2026-11-16 as part of completed M00**. Prepared 2026-11-16. This is a source-backed translation design, not an implemented parser or a performance result. [Product contracts](contracts.md) specify emitted behavior; [source pins](upstream-sources.md) identify the reference set.

## Strategy and staged coverage

Translate the selected Tree-sitter generator/runtime behavior into idiomatic Go, with a recorded upstream-to-local module map and explicit deltas. Do not embed its C runtime, reuse generated C parser tables as our executable representation, or require Node at application runtime.

JSON's valid-parse path is a useful first slice, but error recovery is not equivalent to a simple deterministic parser that aborts or picks the first repair. Retain the pinned runtime's candidate-stack/recovery approach in M01. Full grammar-conflict support and the TypeScript scanner arrive in M03. If the JSON slice cannot preserve the agreed recovery approach, record the limitation and revise its acceptance scope rather than advertise Tree-sitter parity.

The pinned JSON C parser has 32 states and no external scanner. Its two-action entries include a repeat-shift action that the runtime skips; this is not evidence that JSON requires TypeScript's grammar ambiguity machinery. These are facts about the upstream generated reference, not the state count our generator must produce. Recovery still explores alternatives. [JSON constants](https://github.com/tree-sitter/tree-sitter-json/blob/ee35a6ebefcef0c5c416c0d1ccec7370cfca5a24/src/parser.c#L8-L13), [actions](https://github.com/tree-sitter/tree-sitter-json/blob/ee35a6ebefcef0c5c416c0d1ccec7370cfca5a24/src/parser.c#L970-L1011), [runtime dispatch](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/parser.c#L1654-L1700).

## Build-time seam

Input: a pinned, local Tree-sitter grammar JSON plus the language's Go scanner implementation and formatting rules. Grammar compilation consumes the JSON; the Go build compiles the generated tables, scanner and printer. Formatting rules are Go code producing documents, not another input language the grammar compiler must interpret.

Output: deterministic Go tables, lex modes, symbol/field metadata, and a manifest identifying the upstream pin, grammar-input digest, local deltas, compiler format version and supported feature set. Registration is generated at build time. The application reads no grammar files.

Decode grammar JSON with a tagged rule representation and typed metadata. Treat declared unsupported constructs as errors even if they occur in an unexercised rule. Errors identify the language, rule, JSON location and missing feature. Unknown metadata is rejected unless explicitly classified as informational; do not silently ignore behavior-bearing fields.

Do not translate grammar patterns by passing them verbatim to Go regexp. The generator must translate their supported lexical semantics into a character-set/NFA/DFA model, then perform parser-state-aware token selection. Unicode classes, lexical precedence, maximal match, immediate tokens and keyword behavior have different roles from parse precedence.

## Compiler translation map and staged grammar support

The selected generator is Rust and normally emits C. Retain the semantic pipeline, replacing the C renderer with deterministic Go table emission.

| Phase | Pinned upstream source | Proposed Go responsibility |
| --- | --- | --- |
| Read input | [generate.rs](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/crates/generate/src/generate.rs#L327-L420), [JSON/JS handling](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/crates/generate/src/generate.rs#L588-L603) | Local JSON only; no JavaScript evaluation |
| Decode IR | [parse_grammar.rs](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/crates/generate/src/parse_grammar.rs#L15-L84), [construction](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/crates/generate/src/parse_grammar.rs#L249-L334) | Tagged rule model, metadata validation and rule-local diagnostics |
| Normalize | [prepare_grammar.rs](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/crates/generate/src/prepare_grammar.rs#L112-L145) and its subpasses | Precedence validation, symbol interning, token extraction, repeat expansion, production flattening, lexical expansion, inline processing |
| Lexical automata | [pattern.rs](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/crates/generate/src/prepare_grammar/pattern.rs#L68-L94), [nfa.rs](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/crates/generate/src/nfa.rs), [lex tables](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/crates/generate/src/build_tables/build_lex_table.rs) | Pattern lowering into character sets/NFA and state-specific lexer tables |
| Parse tables | [build_tables.rs](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/crates/generate/src/build_tables.rs#L47-L135) | Parse states, token conflicts, keywords, minimization and external-lexer states |
| Metadata/output | [node_types.rs](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/crates/generate/src/node_types.rs#L613-L679), [orchestration](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/crates/generate/src/generate.rs#L488-L520) | Fields, supertypes, Go tables and manifest; no C renderer dependency |

Read-only structural inventories of the complete pinned grammar.json and node-types.json files found:

| Feature | JSON v0.24.8 | TypeScript v0.23.2, typescript grammar |
| --- | --- | --- |
| Rules | 14 | 229 |
| Expression forms | BLANK, STRING, PATTERN, SYMBOL, CHOICE, SEQ, REPEAT, REPEAT1, FIELD, PREC, TOKEN, IMMEDIATE_TOKEN | JSON forms plus ALIAS, PREC_LEFT, PREC_RIGHT, PREC_DYNAMIC; no RESERVED or EOF used |
| Node-type entries | 20: 13 named, 7 anonymous | 324: 183 named, 141 anonymous |
| Fields | key, value | 43 |
| Aliases | None | 69 expressions |
| Extras | Whitespace and comment | Three |
| Externals | None | 10: nine symbols and literal `||` |
| Conflict/precedence groups | None | 48 conflicts, 44 precedence groups |
| Other metadata | One supertype; no word token/inlines | Seven supertypes, 14 inlines, word identifier, informational inherits javascript |

References: [JSON grammar](https://github.com/tree-sitter/tree-sitter-json/blob/ee35a6ebefcef0c5c416c0d1ccec7370cfca5a24/src/grammar.json), [JSON node types](https://github.com/tree-sitter/tree-sitter-json/blob/ee35a6ebefcef0c5c416c0d1ccec7370cfca5a24/src/node-types.json), [TypeScript grammar](https://github.com/tree-sitter/tree-sitter-typescript/blob/f975a621f4e7f532fe322e13c4f79495e0a7b2e7/typescript/src/grammar.json), [TypeScript node types](https://github.com/tree-sitter/tree-sitter-typescript/blob/f975a621f4e7f532fe322e13c4f79495e0a7b2e7/typescript/src/node-types.json). Counts describe inspected data, not implemented support.

M01 supports all 12 observed JSON forms plus its fields, extras and supertype. Reject unsupported forms/metadata explicitly until M03: aliases, dynamic/left/right precedence, nonempty external/conflict/named-precedence/inline lists, and word-token behavior. Classify `$schema` and the expanded TypeScript file's `inherits` as informational; neither causes remote fetching or implicit inheritance.

The TypeScript JSON is expanded: all symbol references resolve within its rules and externals. Its JavaScript dependency is needed to regenerate JSON from grammar.js, not to consume that JSON directly. Lockfiles pin CLI 0.24.4 and inherited JavaScript grammar 0.23.1, whereas our translation reference is 0.27.2. The generic schema URL has no version promise. Preserve input/provenance and demonstrate compatibility, rather than infer it from the URL or old generated C ABI. [TypeScript lockfile](https://github.com/tree-sitter/tree-sitter-typescript/blob/f975a621f4e7f532fe322e13c4f79495e0a7b2e7/package-lock.json#L1402-L1418).

Regex semantics require an explicit correction to the original design premise.
The pinned generator rewrites `\w`, `\s`, `\d` and their complements to ASCII
classes before parsing the regex; selecting a Unicode-capable regex library does
not make those shorthand classes Unicode. It also applies its own case folding.
The accepted JSON implementation instead expands digit/whitespace shorthands
using pinned Unicode ranges. That is an existing local behavior difference,
retained during this overnight run so accepted JSON output/tables do not change.
RFC 8259 validation still diagnoses non-JSON digits/whitespace before formatting.
Future regex work must explicitly reconcile this difference and flag behavior;
full upstream lexical equivalence is not established. The exponent-plus grammar
correction remains separate. [Pinned token expansion](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/crates/generate/src/prepare_grammar/expand_tokens.rs#L217-L235),
[flag decoding](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/crates/generate/src/parse_grammar.rs#L368-L385).

## Runtime translation map

All source paths below are at Tree-sitter commit `3fb7be49145acfb07e33b61ed5689e2b6771b2e9`.

| Upstream implementation | Proposed Go module / responsibility |
| --- | --- |
| [lib/src/language.c](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/language.c#L162-L195) | Compiled language metadata and table access; use our versioned Go representation, not C ABI layout |
| [lib/src/parser.c parse loop](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/parser.c#L2124-L2252), [shift/reduce](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/parser.c#L914-L1048) | Parser state machine, reductions, tree construction and candidate versions |
| [lib/src/stack.c](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/stack.c#L21-L71), [merging](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/stack.c#L697-L732) | Shared stack paths/versions and compatibility-aware merging; source position, state, error cost and scanner context participate |
| [parser.c recovery reductions](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/parser.c#L1107-L1223), [recovery paths](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/parser.c#L1291-L1576), [pruning](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/parser.c#L1814-L1913) | Error-cost ordering, missing-token insertion, skip/recover paths and bounded candidate pruning; recovery never mutates source |
| [lib/src/lexer.c decoding](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/lexer.c#L89-L160), [cursor/mark-end/column](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/lexer.c#L207-L355), [parser.c lex dispatch](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/parser.c#L505-L701) | Source cursor, decoding, state-specific lex modes, keyword/external token dispatch and unrecognized-input handling |
| [lib/src/subtree.h](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/subtree.h#L105-L153), [subtree.c creation](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/subtree.c#L492-L608), [editing](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/subtree.c#L646-L798) | Immutable relative node extents, children, flags, lookahead dependencies and editable view construction |
| [lib/src/tree.c](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/tree.c#L97-L105), [reuse eligibility](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/parser.c#L753-L835), [reusable_node.h](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/reusable_node.h#L3-L79), [get_changed_ranges.c](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/get_changed_ranges.c#L413-L558) | M04 edit mapping, conservative node reuse and changed-range reporting |

C allocation/refcount mechanics are not copied literally. Go uses compact slices/IDs and immutable storage blocks managed by Go ownership/GC. This is a representation change, not permission to change grammar or recovery semantics.

## Scanner contract and TypeScript scope

A scanner receives a source cursor and the current valid-external-symbol set. It can advance/skip, mark token end, inspect column/range boundaries, and return either a token or no match. Its persistent state has explicit save/restore operations so speculative branches can restore the right context.

Preserve the source contract's bounded serialized state (1024 bytes in this pin); scanner failure must not leak an altered cursor or mutable state into another branch. [Callbacks and limit](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/parser.h#L14), [scanner callbacks](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/parser.h#L133-L142), [restore/serialize use](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/parser.c#L390-L469).

JSON declares no external symbols. The pinned TypeScript wrapper returns a null payload, serializes zero bytes, and has a no-op deserialize: it is stateless in that sense. Its shared scanner still depends on local source lookahead and parser-valid symbols; “stateless” does not mean context-independent. Port its automatic semicolon, template, ternary, comment and other declared branches, including their lexical-class behavior. C wide-character predicates must receive a specified Unicode translation rather than an accidental host-locale-dependent replacement.

Sources: [TypeScript wrapper](https://github.com/tree-sitter/tree-sitter-typescript/blob/f975a621f4e7f532fe322e13c4f79495e0a7b2e7/typescript/src/scanner.c#L1-L13), [common scanner](https://github.com/tree-sitter/tree-sitter-typescript/blob/f975a621f4e7f532fe322e13c4f79495e0a7b2e7/common/scanner.h#L22-L43), [semicolon handling](https://github.com/tree-sitter/tree-sitter-typescript/blob/f975a621f4e7f532fe322e13c4f79495e0a7b2e7/common/scanner.h#L82-L193), [ternary handling](https://github.com/tree-sitter/tree-sitter-typescript/blob/f975a621f4e7f532fe322e13c4f79495e0a7b2e7/common/scanner.h#L195-L237).

The TypeScript grammar includes jsx_text in its externals and JSX names in its separate inline list even though this project defers TSX. Keep the declared symbol IDs and shared scanner behavior needed to compile that grammar. This does not register the separate tsx grammar, .tsx files, or JSX formatting support. If an unsupported JSX-shaped construct reaches the formatter, report it and preserve the whole document; do not claim it is formatted because the parser recognized it. [Pinned externals and inlines](https://github.com/tree-sitter/tree-sitter-typescript/blob/f975a621f4e7f532fe322e13c4f79495e0a7b2e7/typescript/src/grammar.json#L11903-L11967).

## Tree and snapshot interface

Proposed internal interface, not a stable public Go API:

- Parse a language and immutable source snapshot with context/budget; return tree, diagnostics, completion status and optional counters.
- A node view belongs to one tree snapshot. Expose symbol, named/anonymous status, field association, children, ERROR/MISSING/extra flags, byte range and point range.
- Byte ranges are half-open. Parser points use zero-based rows and byte columns; LSP adapters convert to UTF-16 characters. A position inside a UTF-8 sequence or invalid edit range is an explicit request error.
- Retain the original source string. Reconstruct gaps/extras from source spans; a syntax tree need not make whitespace into ordinary named nodes.
- Store relative subtree widths/padding and row/column deltas, not mutable absolute spans in reused storage. Derive positions with snapshot-aware cursors.
- Nodes do not retain pointers into a different version's source. A node view combines reusable structural storage with the owning snapshot's source and cumulative position.
- Branching recovery trees and published snapshots are immutable. Builders own mutable staging storage until publication; callers cannot mutate it.
- A later parse may share immutable blocks but may not modify older snapshots. Keep only live document/request snapshots; release obsolete request references for GC.
- No promise of stable node identity across edits or a public API is made in M00.

## Completion, cancellation and limits

Distinguish:

| Result | Meaning | Consumer behavior |
| --- | --- | --- |
| Complete | The request finished, possibly with recovered syntax or dialect errors | Inspect tree; formatter emits no changes if diagnostics identify invalid source |
| Cancelled | Context cancellation stopped work | No formatter edits/write; partial tree is explicitly incomplete if available |
| BudgetExceeded | A deterministic logical guard stopped work | Diagnostic names the limit; no formatter edits/write |
| OperationalError | Invalid language/table/input setup or internal invariant failure | Explicit error; no successful result or file replacement |

A syntax error is not an operational error. The JSON validity pass can add diagnostics to a complete tree without altering its recovery flags.

Preserve the pinned runtime's internal candidate controls initially: six active versions, four overflow versions, summary depth 16 and eight stack links. Its callback interval is 100 operations. These are upstream algorithm controls, not a memory guarantee. [Parser constants](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/parser.c#L77-L81), [stack constants](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/src/stack.c#L11-L13).

Proposed initial external guards, to be exercised and adjusted from evidence during the accepted implementation:

| Guard | Candidate default |
| --- | --- |
| Source size | 64 MiB |
| Tree depth | 1024 |
| Allocated syntax nodes | 4 million |
| Total parser transitions/reductions | 32 million |
| Recovery transitions | 1 million within the total budget |
| Rendered output | 128 MiB |
| Serialized scanner state | 1024 bytes |

Candidate M01 generation guards: grammar input 16 MiB, 4096 parse states, 4096 lex states, 4096 symbols, one million table entries and 32 million construction steps. Count before allocating oversized tables and check index arithmetic. These bound the initial JSON proposal; M03 must inspect its actual generator dimensions and record any changed caps. They are not claims that all TypeScript tables fit those initial bounds.

Track budgets across the full request, including JSON validation and rendering. Check cancellation periodically in compilation, lexing, parsing, balancing, validation and rendering; a long scanner/token loop must also poll. Reject table dimensions that overflow index arithmetic before allocation. Generation uses explicit state/entry/work guards as part of its compiler contract; future cap changes must be recorded rather than promise arbitrary grammar sizes.

The pinned C API can resume a cancelled parse unless reset. Our request-oriented Go adapter deliberately discards unfinished mutable state before the next request; pooling requires reset. This avoids treating cancellation as a reusable completed snapshot. [Upstream cancellation/reset](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/include/tree_sitter/api.h#L311-L317), [resume note](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/include/tree_sitter/api.h#L375-L381).

Logical guards reduce uncontrolled work; they do not make Go's process-level out-of-memory behavior recoverable. No hard wall-clock or memory bound is established by this design.

## Incremental and recovery traces

These are design traces, not executed outcomes:

1. Valid JSON object: grammar lex mode chooses eligible tokens; shifts/reductions build relative nodes; the independent validator confirms the chosen dialect; the printer produces a layout document; the renderer emits the result.
2. Malformed `[1 2]`: recovery explores insertion/skip candidates according to the grammar actions and error costs. A missing comma may appear in the tree, but the source remains unchanged. The formatter returns the original document with diagnostics and never prints recovery punctuation.
3. Unterminated string: lexing/recovery retains unrecognized text. The formatter preserves the whole document and reports the error; inspection still exposes the recovered tree.
4. TypeScript `a < b` versus generic/type contexts: the generated parse states, declared conflicts and precedence must determine the interpretation; a formatting heuristic cannot substitute for the parser/scanner. No exact tree is claimed before M03 evidence.
5. Changing `1` to `10` in `[{"a":1},{"b":2}]`: create a new source snapshot; update the edit view and relative extents; reject changed/fragile/error or incompatible reuse; compute absolute positions from the new view. The second object's offsets change even if its structural block is reused.
6. Undo and successive edits: each published snapshot retains its original source/positions. Incremental results must equal fresh parsing in symbols, fields, flags, byte/point spans, source slices, diagnostics and formatting output. Whole reparse remains a correctness fallback.

## Attribution and deliberate deltas

Pinned Tree-sitter, JSON and TypeScript repositories carry MIT notices naming Max Brunsfeld (2018, 2014 and 2017 respectively). Preserve the notices for translated/copied material, and inventory inherited grammar/shared helper provenance before source import: [runtime license](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/LICENSE), [JSON license](https://github.com/tree-sitter/tree-sitter-json/blob/ee35a6ebefcef0c5c416c0d1ccec7370cfca5a24/LICENSE), [TypeScript license](https://github.com/tree-sitter/tree-sitter-typescript/blob/f975a621f4e7f532fe322e13c4f79495e0a7b2e7/LICENSE).

Record initial intentional differences: Go table/storage representation; request-oriented cancellation/reset; explicit logical budgets; JSON validity diagnostics separate from grammar recovery; positive-exponent grammar correction; built-in formatting defaults; independent formatting contracts. Do not treat these as proof of equivalent trees or editor behavior.

## Readiness

The source inspection supports a concrete translation plan. It does not demonstrate correctness, throughput, memory use or parity of a working Go engine. The user accepted the product contract, pins, compiler/runtime map, staged support and stated limitations as the M00 design baseline on 2026-11-16. Source implementation requires separate batch approval.
