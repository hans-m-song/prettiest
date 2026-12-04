# M08 · Cross-language LSP coverage

The [language-by-language roadmap](protocol-roadmap.md) owns delivery order and closure criteria. This page records existing capability evidence.

The reference experience is the Terraform provider in Prettiest 0.0.22. A language finishes M08 when its applicable editor features are implemented, independently verified, compared with its upstream tools on equivalent work, and committed. Each smaller verified feature can ship first. A formatter or grammar alone does not close a language row.

| Language or mode | Existing foundation | Upstream comparison target | Remaining intelligence scope |
| --- | --- | --- | --- |
| Go | Verified document symbols, accepted formatting and struct-tag alignment, saved-file checkers | gopls, gofmt | Package-aware completion, hover, definitions, references, counts and semantic tokens |
| Python | Native subset formatter and live lint | Ruff for lint/format, Pyright for intelligence | Scope/import-aware symbols and references, completions, hover, tokens and counts |
| TypeScript | Accepted syntax inspection and scalar-formatting candidate | TypeScript language service | Project-aware intelligence, semantic navigation and counts |
| JavaScript and JSX | Saved lint for JavaScript, JSX opening-tag formatter | TypeScript language service, ESLint, Prettier | Intelligent editing for both IDs and explicit JSX contexts |
| JSON | Accepted syntax, diagnostics, whole-document and range formatting | VS Code JSON language service | Property navigation, schema association, validation, completions and documentation |
| YAML and Ansible | Plain and templated formatting slices | YAML Language Server, Ansible Language Server | Keys, anchors and aliases, schemas and the separately scoped template dialect |
| TOML | Assignment formatter candidate | Taplo | Tables, keys, schema-aware editing and diagnostics |
| Markdown | Heading and JSON code-fence formatting candidate | VS Code Markdown language service | Headings, links, references and document navigation |
| HTML and CSS | Host/start-tag and flat ruleset formatting candidates | VS Code HTML and CSS language services | Elements, selectors, properties and references. CSS selection formatting is lower priority |
| Swift | Narrow single-property formatter candidate | SourceKit-LSP, swift-format | Declarations, module context and semantic navigation |
| Terraform and terraform-vars | Scoped reference implementation | terraform-ls | Baseline behavior depends on mode. M09 owns outstanding Terraform-specific parity |
| Go templates | CLI inspection only | Select a dialect-specific upstream before adding editor support | No standalone formatter/LSP commitment yet |

For every language, record applicable capabilities individually: formatting, live diagnostics, completion, hover, F12, references, reference-count CodeLens, document symbols and semantic tokens. Identify unsupported features and record a rationale for any language-specific exclusion. Track selection formatting where an upstream supports it. Scope SSH explicitly per language. Use native Go product code; upstream executables can be comparators.

## Verification and commit policy

- Test through the LSP and verify the VS Code registration for the language. Cover unsaved edits, non-ASCII positions and incorrect/partial inputs. Preserve the actual document URI, cancellation and file/workspace boundaries.
- Require an independent adversarial review. Correct material findings and repeat affected checks before marking the slice verified.
- Compare matching upstream versions on the same source and edit sequence. Record semantic differences, startup, warm and changed-buffer latency, peak memory, fixture scale and method. Keep semantic coverage and performance results separate.
- Give peak memory and allocations priority on millisecond work. Record absolute values and ratios. Per the December 3 sprint decision, the measured sub-100 ms interactions are acceptable for now. Defer optimization until the language features are in place. A benchmark for one feature cannot close a whole language. Repeat comparisons on representative projects before language completion.
- Commit each verified slice on the primary branch before the next slice. Record independent verification and user acceptance separately.

## Editor coverage

| Language | Formatting in VS Code | Outline | Definition | Completion and hover | References and counts | Semantic tokens |
| --- | --- | --- | --- | --- | --- | --- |
| Terraform source | Document | Yes | Module-aware | Yes | Yes | Yes |
| Terraform variables | Document | Open | Open | Scoped completion | Open | Open |
| Go | Document | Yes | Same file | Lexical and member suggestions, declaration documentation | Same-file references and counts | Resolved identifiers |
| Python | Scoped document | Declarations and class members | Same-file lexical bindings | Lexical completion, declaration signatures and literal docstrings | Same-file references and counts | Resolved classes, functions, methods, parameters and variables |
| JSON | Document and range | Properties and array entries | Local JSON Schema pointers | Local pointer completion, referenced schema title, type and description | Local pointer references and counts | Resolved schema names and pointers |
| YAML, Ansible | Scoped document | Mapping keys | Anchors within one YAML document | Alias completion and anchor hover | Alias references and counts | Resolved anchors and aliases |
| Markdown | Scoped document | Heading hierarchy | Same-document heading fragments | Heading-fragment completion and heading preview | Heading links and counts | Resolved link fragments |
| HTML | Scoped document | Elements | Same-document fragment links to unique IDs | Fragment completion and target element hover | Fragment links and counts | Resolved IDs and fragment links |
| CSS | Scoped document | Rulesets and keyframes | Unique custom properties in the file | Variable completion and declaration hover | CSS variable uses and counts | Resolved custom properties |
| TOML | Scoped document | Keys and table sections | Parent table headers | Key path and value type hover | Parent table references and counts | Table-header paths |
| JavaScript, JSX, TypeScript | JavaScript saved lint, scoped JSX and TypeScript document formatting, TypeScript range formatting | Named declarations | Same-file lexical names, including scoped JSX components and TypeScript type names | Scoped name completion, declaration and JSDoc hover | Same-file references and counts | Resolved lexical names |
| Swift | Scoped document | Named declarations and members | Same-file lexical names | Scoped name completion, declaration signatures and documentation comments | Same-file references and counts | Resolved lexical names |

The table describes Prettiest's own providers. VS Code and other installed extensions can offer additional features. Compare applicable behavior separately for each language before closing its row. For example, Python needs import-aware resolution and diagnostics, while JSON needs schema-aware completion, validation and descriptions. Diagnostics and saved-file checkers have distinct lifecycles. Go templates remain CLI inspection only.

The protocol reference for this sprint is the Terraform editing experience listed above. Additional LSP methods such as rename, signature help, workspace symbols, code actions, folding ranges and inlay hints require their own applicability and upstream checks. Track them separately from the Terraform-equivalent baseline.

## Verified slices

- Go document symbols matched all 385 declarations in the measured gopls fixture, including unsaved edits. [Comparison and resource measurements](../../verification/go-outline-parity.md)
- JSON document symbols matched all three lockfiles in both protocol response shapes before and after unsaved edits, including the 437,638-byte npm lockfile within the 4 MiB response budget. Large-input resource costs remain open. [Comparison and remaining gaps](../../verification/json-outline-parity.md)
- Go to Definition resolves same-file declarations for local and untitled Go buffers. All nine measured targets matched gopls before and after an unsaved edit. Package and imported declarations remain open. [Verification](../../verification/go-definition-parity.md)
- Go Find References matched all 52 locations for nine function-local targets before and after unsaved edits. The editor now labels Go counts as file-local. Package-level reference completeness remains open. [Comparison](../../verification/go-references-parity.md)

### Cross-language Outline

The packaged extension registers Outline and Go to Symbol independently from formatting. Local and untitled documents support both hierarchical and legacy LSP clients. JavaScript receives symbols without a Prettiest formatter.

| Mode | Symbols covered |
| --- | --- |
| Python | Scoped definitions and class members |
| JavaScript, JSX, TypeScript | Named classes, functions, methods, properties and variable declarations; TypeScript interfaces and named types |
| TOML | Keys in source order, table sections and distinct array-table instances |
| YAML, Ansible | Nested mapping keys; Ansible uses the YAML structure |
| Markdown | Heading hierarchy |
| HTML | Element hierarchy |
| Swift | Named types, functions, properties and enum entries |
| CSS | Ruleset selectors and named keyframes |

This slice covers document structure. Project-wide resolution, schema features, completion, hover and tokens remain tracked per language above.


### December 3 navigation and hover checks

- Go and Pyright/gopls comparisons use the actual upstream servers in a temporary project. Run `python3 scripts/compare-language-navigation.py --prettiest /path/to/prettiest --gopls /path/to/gopls --pyright-langserver /path/to/pyright-langserver`. With gopls v0.23.0 both servers returned the same two selector candidates and declaration documentation. With Pyright 1.1.407 both matched three Python definition positions, the reference queried from its declaration and a function docstring. On a separate request from a use with declarations excluded, Pyright returned the declaration, while Prettiest returned the use. The comparison fixture covers lexical bindings within one file.
- TypeScript 6.0.3 returned the same named outline paths on the TypeScript, JavaScript and JSX probes (10, 7 and 8 paths). VS Code CSS language service 6.3.8 and Prettiest selected the same declaration token for a unique custom property. These probes do not measure project-wide or framework behavior.
- JSON Schema navigation supports same-resource JSON Pointers, including escaped keys and array indices. It omits ambiguous targets and separate resource IDs. External schema association, instance validation, schema-based property and value suggestions, and external references are still open.
- YAML navigation respects document separators and nearest preceding anchors. The Ansible mode shares YAML navigation. Playbook/action schemas and template semantics remain open. Markdown, HTML and CSS navigation is local to the file. Go and Python do not follow package imports in this release.


A TypeScript language service 5.9.3 probe compared definition and reference ranges for two shadowed variables, a JSX component and parameter, and separate type and value uses of `T`. External re-export specifiers are deliberately outside Prettiest’s same-file resolver. TOML path navigation uses the current array-table element for nested table headers and preserves quoted key components. [TOML table semantics](https://toml.io/en/v1.0.0#array-of-tables)

The 0.0.25 macOS ARM64 package passed the VS Code harness in an isolated profile, including scoped JavaScript, TypeScript and Swift completions, HTML fragment and CSS custom-property completion on unfinished lines, and Swift and TOML navigation and reference counts. Swift compiler AST probes cross-checked local parameters, closure uses and explicit capture aliases. For shorthand captures such as `[item]`, Prettiest follows uses to the original declaration. Swift’s AST retains an intermediate capture binding. Imported symbols, member inference and overload resolution remain open.

On an Apple M4 the in-process 256-section HTML outline benchmark took 5.62 ms and allocated 2.49 MB per operation. Building bindings for a schema with 256 linked definitions took 8.19 ms and allocated 10.11 MB per operation. These numbers measure Go allocations and local computation. Editor round trips, peak RSS and equivalent upstream measurements require separate comparisons.
