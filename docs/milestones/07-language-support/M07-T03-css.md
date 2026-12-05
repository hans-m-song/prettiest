# M07-T03: Format CSS

- Status: partial native Go CLI formatter candidate. The initial supported slice prints flat rulesets with scalar values using the GoTreeSitter CSS grammar. Comments, custom properties, at-rules, nested rules and other unsupported forms preserve the entire source. CLI and LSP dispatch are implemented. The [incremental editor candidate](../04-incremental-syntax/M04-T01-incremental-parsing.md) can reuse a prior CSS parse. Wider CSS syntax and user acceptance remain open.
- Outcome: format a declared CSS syntax scope through CLI and LSP.
- Dependencies: shared compiler/runtime preflight; pin CSS grammar and formatter references with notices before source approval.

## Scope

Use GoTreeSitter v0.57.0's built-in CSS grammar and scanner, with the upstream input and license recorded in [the grammar provenance note](../../../third_party/tree-sitter-css/README.md). Use the pinned Prettier 3.10.1 CSS printer as the initial style reference. The first supported slice accepts flat rulesets with scalar values, preserves selector text, and prints one declaration per indented line with a trailing semicolon. Comments, custom properties, nested rules, at-rules, multi-part values and unsupported value nodes are preserved as a whole document. Do not claim browser validation or semantic CSS equivalence from formatting alone.

Keep fixed built-in policy, no plugins/config discovery, and whole-document preservation for malformed input. Unsupported grammar constructs fail explicitly.

## Manual verification and status

Manual verification used `bin/features-2026-11-29/prettiest format --language css FILE` on macOS ARM64. A two-rule sample matched the locally cached Prettier CSS output byte for byte. That cached reference was Prettier 3.9.10, so this observation does not establish a direct run against the pinned 3.10.1 reference. Files with a comment, a custom property, a multi-part value, or parser errors were byte-identical after formatting; the malformed file reported a syntax diagnostic at the recovery node. Build and vet passed with `grammar_subset,grammar_subset_css,grammar_subset_python,grammar_subset_typescript,grammar_subset_yaml`. Repeated-run and CLI/LSP parity checks remain pending. No tests were run.

[Milestone](README.md) · [Roadmap](../../roadmap.md)

A further CLI comparison on 29 November used upstream Prettier 3.10.1. A class selector with two scalar declarations produced byte-identical output.
