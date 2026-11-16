# Grammar frontend

`Decode` remains the strict B01/B02 compiler frontend. `generate.Compile` uses it;
new frontend forms cannot silently reach table generation or application runtime.
Existing JSON input and generated tables remain unchanged.

`DecodeExtended` is the explicit M03 frontend. It retains rule order/start rule,
all rules (including unused inherited rules), fields, alias spelling/namedness,
integer or named precedence, left/right associativity, signed 32-bit dynamic
precedence, extras, ordered external IDs, conflict sets, ordered precedence
groups, inline names, word token and supertypes. Precedence names remain separate
from integers. Pattern text and flags are preserved without regex evaluation.
`$schema` and `inherits` remain informational strings, with no fetching or
JavaScript evaluation.

The source map is Tree-sitter v0.27.2, commit
`3fb7be49145acfb07e33b61ed5689e2b6771b2e9`:
`crates/generate/src/parse_grammar.rs` supplies the tagged forms and metadata;
`prepare_grammar/intern_symbols.rs` supplies symbol lookup semantics, including
external names that overlap internal rules. The existing MIT notice is retained
in [third_party/tree-sitter/LICENSE](../../third_party/tree-sitter/LICENSE).

The full non-TSX grammar is unmodified at
[grammars/typescript/grammar.json](../../grammars/typescript/grammar.json).
[Its provenance](../../grammars/typescript/provenance.json) records immutable
source/blob/digest identities, inherited JavaScript notices and unbuilt scanner
inputs. The inherited JSX declarations, `jsx_text` external and inlines are
retained in this non-TSX input; no TSX language is imported or registered.

## Development preflight

Build `./cmd/grammar-gen`, then run:

```sh
grammar-gen -grammar grammars/typescript/grammar.json -check
grammar-gen -grammar grammars/typescript/grammar.json -check -json
```

Preflight decodes the entire input and inventories rule forms and metadata.
The human report gives counts and sample paths; deterministic JSON includes all
feature/blocker paths, grammar digest and ordered external IDs. It exits 2 when
known blockers remain or decoding fails. `-check` rejects `-out` and `-package`;
it emits no tables, writes no artifact, and never invokes a scanner. Exit 0 means
no known frontend inventory blockers, **not verified grammar compilation**.
Invalid/unknown syntax is a path-bearing error, not an abbreviated grammar.

The initial pinned report has 229 rules and 13 blocker groups: aliases,
associativity, declared conflicts, dynamic precedence, external scanners, inline
rules, named precedence, precedence groups, counted regex repetition, Unicode
escapes, Unicode properties, syntactic precedence and word-token lexing.
Feature/blocker counts can overlap; a named associative precedence expression
has more than one compiler requirement. Every rule is visited, including unused
rules. Regex gap inventory tracks escapes/classes, but does not compile patterns
or establish lexical equivalence.

## Deliberate frontend boundaries

Unlike upstream normalization, this frontend preserves unused rules and all
metadata for inspection. Unlike upstream's silent skipping of unknown inline
names, it rejects them explicitly. Unknown keys and duplicate properties remain
errors. Empty alias/precedence names are rejected; aliases require a boolean
`named`; precedence integers must fit signed 32 bits; dynamic precedence cannot
be named. Named precedence references must be declared by a STRING in a
precedence group. Precedence entries must be STRING or SYMBOL. Symbol references,
conflicts, word, inline and supertype names are checked without pruning unused
rules. External entries are scoped to STRING/SYMBOL; more general external rule
forms are explicitly unsupported. Optional null word means absent. Null pattern
flags decode to empty text but their metadata presence is retained, so compiler
paths reject flag metadata including null/empty rather than claim support.
Symbols inside token wrappers are rejected as
in `parse_grammar.rs`.

Inline, supertype and word references currently require internal rules rather
than external-only names. Upstream lookup also admits externals in those paths;
this explicit frontend restriction does not affect the pinned TypeScript input.

Regex flags are retained, including flags the pin would diagnose or discard;
strict generation still rejects flag metadata. No flags are silently interpreted
as supported. Source/depth/symbol/logical-work guards and cancellation remain in
effect. These are logical guards, not hard process memory/wall-clock limits.

## Next boundary

Full M03-T01 remains blocked on declared conflicts/GLR, dynamic precedence,
inline processing, keyword extraction and remaining upstream lexical semantics.
The extended compiler slices below cover only part of normalization/precedence.
The existing table/runtime selects a single parse action per token; declared
conflicts and dynamic precedence require table and branch-selection changes.
M03-T02 additionally needs external valid-symbol modes, Go scanner dispatch,
cursor/state rollback, recovery and later scanner-aware incremental reuse.
After those changes, the full grammar must still satisfy compiler dimensions and
work limits. This slice does not produce TypeScript tables, runtime trees or
formatting support. The existing strict generator rejects this input; no reduced
grammar, generated C parser table or external runtime is substituted.

## Extended compiler slices

`generate.CompileExtended` and `grammar-gen -extended` opt into integer and named
syntactic PREC/PREC_LEFT/PREC_RIGHT, ordered name/symbol groups and production-edge
aliases. Precedence metadata is generator-private; aliases use optional aligned
table metadata with version 3. Grammars without aliases retain version 2.
Flattening preserves previous-step precedence,
region-tail restoration and adjacent metadata merging from the pinned rules and
flattening modules; static conflict resolution follows the pinned parse-table
builder. Deferred forms fail throughout the grammar, including unused rules.
The default `Compile` remains strict and JSON table bytes remain unchanged.
Ordered groups are compared in their original order, without global ranks or
transitive closure. Completed reductions follow the pinned item ordering before
sequential filtering. Symbol entries use declared identity, so generated display
names cannot collide with user rules. Direct contradictory pairs reject; fresh
pair values deliberately correct the pin's mutable-loop-variable validation bug.

`-check` reports the default strict compiler's blockers. It is deliberately
incompatible with `-extended`; the report does not certify extended compilation.
Scanners, GLR, dynamic precedence and other TypeScript blockers remain.
Compilation of the complete
pinned TypeScript grammar remains unfinished.

Extended lexical compilation additionally accepts counted repetitions within
Go's parser restrictions and the generator's pre-allocation NFA/work bounds.
The strict compiler and its preflight report are unchanged. Regex flags,
properties and other unsupported lexical semantics remain separate blockers.
