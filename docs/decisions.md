# Canonical project decisions

Updated: 2026-11-25. This file owns agreed product and architectural direction. Task files own delivery status; [open questions](open-questions.md) owns unresolved contracts. These decisions authorize planning, not unapproved source implementation or acceptance of an implementation.

## Native Go requirement, 25 November 2026

Implement Prettiest functionality in native Go. Import and use third-party libraries already written in Go. The standard library and project-owned packages are also appropriate. Ports or translations from other languages, embedded helper executables and external runtime providers remain outside the product implementation contract. Upstream tools may serve as independent behavioral and performance references during research. This clarification supersedes the earlier standard-library-only wording.

## Agreed direction

| ID | Decision | Meaning and limits |
| --- | --- | --- |
| D01 | Go is preferred | Use Go unless a concrete technical finding justifies reconsidering Rust or Zig. No performance advantage has been demonstrated. |
| D02 | Implement the parsing infrastructure here | The JSON parser uses the project’s Go grammar compiler and runtime, based on Tree-sitter’s grammars and implementation. Source provenance, attribution and translation details must be recorded. D21 records the TypeScript inspection backend. |
| D03 | Accept Tree-sitter-style grammar definitions | Tree-sitter's JSON definition or function-based approach is acceptable; a one-to-one translation is acceptable. Start with grammar.json under the delegated recommendation. Function-based authoring and EBNF are optional later frontends. |
| D04 | Build languages into the binary | Grammar inputs are supplied at build time. All language parsers, scanners and formatting rules ship in the executable. Adding languages requires rebuilding. No plugins, dynamic grammar loading or runtime grammar evaluation. |
| D05 | Deliver JSON first | TypeScript is the proposed next language for exercising the broader architecture. Python and Swift remain later candidates. TSX is explicitly deferred to separate coverage. A language's parser coverage does not establish its formatter coverage. |
| D06 | Begin with Prettier defaults | Start from Prettier's default formatting choices and adjust the style as the project evolves. Pin the initial reference to make the baseline reproducible. Exact perpetual output compatibility is not required. Individual style changes still need explicit acceptance. |
| D07 | Start with built-in defaults only | The user simplified initial scope: adjust defaults in source; defer .prettiest.json, other config files and style overrides. CLI/LSP share the same built-in policy. Preserve input selection, safe writes and built-in exclusions separately. A future config format has no Prettier compatibility requirement. |
| D08 | Tolerant parsing and conservative formatting | Follow Tree-sitter recovery for useful partial trees and diagnostics. For malformed input, return original bytes plus diagnostics, make no file writes or LSP edits, and never emit recovery insertions as repairs. This adopts the simpler recommendation and Prettier's conservative error-formatting principle; original-byte stdout is our wrapper behavior. Partial malformed-document formatting is explicitly deferred. |
| D09 | CLI first, then LSP over stdio | CLI must be independently usable. Follow with a generic stdio LSP server sharing the same engine. The VS Code extension is deferred and cannot gate CLI/LSP delivery. |
| D10 | Use prettier-vscode as the later editor reference | Target its formatting workflows for supported languages. General language intelligence is outside this formatter plan. Fixed defaults, built-in languages and no plugin loading are deliberate differences; full language coverage or exact output parity is not implied. |
| D11 | Keep documentation and tracking local | Maintain a roadmap index with milestone descriptions, priority, order and dependencies; each milestone has a folder containing individual Markdown task files. Use no external tracker. |
| D12 | Preserve the user's delivery gates | Agree bounded implementation batches; use build/static checks during implementation. User verifies each batch before focused automated tests are added or run. Agent review does not establish user acceptance. |
| D13 | Preserve the implementation principles in project instructions | [Root AGENTS.md](../AGENTS.md#implementation-principles) owns the guidance for translating upstream behavior idiomatically in Go, recording deliberate differences, verifying correctness before optimization, and explicitly scoping project extensions. Implementation tasks link there rather than duplicate the rules. |
| D14 | Resolve remaining policy choices by recommendation or upstream behavior | The user delegated open choices on 2026-11-16. Use RFC 8259 JSON validity diagnostics over the tolerant tree; defer query-language/public API compatibility outside the CLI/LSP release gate; measure baselines before choosing numerical performance targets; target macOS arm64 initially. Other platforms and VS Code distribution are later scope. These policy choices do not authorize source implementation or establish artifact/behavior acceptance. |

| D15 | Add the requested language coverage | TOML, YAML, Go, Swift, Markdown including fenced code, JSX, HTML and CSS are requested. The HTML scope includes embedded languages, starting with CSS in style elements. M07 tracks the host and embedded formatters as separate slices and keeps TSX outside the JSX scope. |
| D16 | Native Go formatting first | User approved an in-process Go standard-library formatter using canonical gofmt policy. It shares CLI/LSP results and guards; its private AST does not replace our own CST/parser direction. Go inspection and incremental syntax remain separate tasks. Release builds identify the actual pinned toolchain because formatter behavior can change. |
| D17 | Extend Go printing with positional struct-tag columns | User approved adjusting spaces between conventional tag entries in the existing private AST before native printing. Alignment follows entry position regardless of key names/order; ragged rows and repeated keys retain their entries. Remove existing separator spaces before the first and after the last entry, including standalone rows, without trimming quoted values or changing standalone internal gaps. CLI/LSP share the policy. This deliberately extends gofmt; raw tag strings change, while each row's key order and quoted values/escapes are retained. M07-T11 owns delivery and limits. |
| D18 | Organize the CLI by LSP capabilities with developer-friendly names | User requires a language-neutral CLI organized around LSP capabilities, with familiar public names. The user approved `lint` for the shared diagnostics operation: syntax, lint and type-check findings use the same command. Languages are selected by ID or input/project context; tool names are provider details. `inspect` remains a project-specific syntax tool. D19 supersedes the earlier separate `check` convenience; remaining output/provider contracts and source implementation need a bounded plan. |
| D19 | Require explicit source modifications and meaningful report-only exits | User approved `format` without `--write` returning 1 when formatting would change, and `lint` without `--fix` returning 1 for findings. `format --write` returns 0 after successful formatting; `lint --fix` returns 1 if findings remain after supported fixes. Usage/operational failures return 2; malformed input prevents formatting and returns 2. No separate `check` command or flag is needed in the target interface. Explicit flags authorize source modifications; this does not promise that companion processes never write caches. M06-T03 owns delivery status; source approval and user acceptance are separate. |
| D20 | Deliver verified builds under `./bin` | User requests all future verified builds in the repository's bin directory. Use `./bin/prettiest` for the current verified candidate; package/archive material also belongs under bin. Preserve the previous executable before promotion, and promote only bytes that passed the recorded checks. Verification does not imply user acceptance. Existing dist artifacts remain historical evidence. |
| D21 | Embed GoTreeSitter for TypeScript inspection | The user selected GoTreeSitter on 2026-11-20. Build its pinned TypeScript grammar and scanner into the Go executable with cgo disabled. Prioritize build and installation simplicity, then RAM, CPU and elapsed time. The first batch covers fresh non-TSX TypeScript inspection on macOS arm64. Formatting, LSP and incremental TypeScript each require a separate scope. [M03-T02](milestones/03-typescript/M03-T02-scanner-and-recovery.md) records delivery. |
| D22 | Deliver Terraform and plain YAML first | On 2026-11-21 the user approved the Terraform and plain YAML slices before large-file support, then Markdown and Swift. Templated YAML is a separate language scope from plain YAML. Future template slices must define Helmfile, general Go templates and Ansible/Jinja separately. Markdown code-fence formatting starts at the top level. Nested fences are deferred. |

## Interpretation and unresolved details

Incremental parsing remains part of the Tree-sitter-style direction. The [decision register](open-questions.md) records the adopted answers to Q01–Q09. Future measured performance and implementation evidence remain unknown; no numerical speedup or full upstream compatibility is promised.

The [M00 contract](milestones/00-contracts/contracts.md) defines the selected initial JSON/defaults/error behavior. Partial formatting and query compatibility are explicit deferrals. M00 documentation/design was accepted on 2026-11-16; source approval and acceptance are tracked per batch in the [roadmap](roadmap.md) and task records.

## Primary references

Verified during planning on 2026-11-16:

- [Tree-sitter introduction](https://tree-sitter.github.io/tree-sitter/): describes incremental concrete syntax trees and useful results despite syntax errors; it does not define a formatter.
- [Tree-sitter ERROR and MISSING nodes](https://tree-sitter.github.io/tree-sitter/using-parsers/queries/1-syntax.html): ERROR represents unrecognized text; MISSING marks zero-width recovery insertions in the tree.
- [Grammar generation](https://tree-sitter.github.io/tree-sitter/cli/generate.html): grammar.json represents grammar input without reevaluating grammar.js.
- [prettier-vscode](https://github.com/prettier/prettier-vscode): later editor workflow reference.

Upstream revisions must be pinned in M00 before claiming implementation compatibility.


## Project-installed Terraform provider schemas · 30 November 2026

The VS Code extension may invoke the workspace’s Terraform executable to export provider metadata in trusted projects. The native Go language server reads the resulting local JSON cache for provider hovers and argument completions. The extension package contains no provider executables or provider schema snapshots. Local modules and Terraform’s built-in meta-arguments continue to use the Go implementation. Remote SSH uses the existing VS Code connection and runs the export in the remote project directory.

Terraform hover and autocomplete infer each provider release within the active VS Code workspace folder. They honor a known root selection or agreement across all known callers. Otherwise they select the highest compatible available release. Version provenance is recorded with exported schemas. No manual context selection is required.
