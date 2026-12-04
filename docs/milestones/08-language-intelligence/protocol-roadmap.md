# Language parity delivery order · 4 December 2026

Complete Markdown, then TOML, JSON, Python and TypeScript. Each language owns its full cycle, from identifying its reference features through verifying them in the packaged extension. Shared native Go code can be extracted while delivering the active language. The next language starts after the current one closes or the user explicitly changes priority.

The starting package is 0.0.27. The [coverage matrix](README.md#editor-coverage) records the existing evidence. All slices below are planned. Other languages retain their existing milestone status.

## What closes a language

1. **Inventory both references.** At entry, pin the VS Code build, HashiCorp Terraform extension and language-specific extension versions. Inspect their manifests, registered providers, commands, settings and observed behavior in isolated profiles. Give each applicable feature a row with its reference, fixture, expected result, slice ID, implementation state, evidence and user acceptance. Include capabilities already present in Prettiest. Record the reason for genuinely language-specific exclusions, such as Terraform module inputs in Markdown. [Terraform reference extension](https://github.com/hashicorp/vscode-terraform)
2. **Verify a vertical slice.** Drive the shipped Go binary over stdio with initialize, didOpen and didChange. For each request or notification, compare the user-visible result against the pinned reference on identical files. Compare URI and UTF-16 ranges, completion labels and applied edits, diagnostic locations and clearance, as applicable. Exercise unsaved changes, a negative case and edits to another file where relevant. For references, compare the location set and check that positive CodeLens counts agree. Use an upstream adapter where the reference speaks another protocol.
3. **Verify the editor separately.** Run the same operation in the installed VSIX with competing providers disabled. For an editor-only feature, such as Markdown preview, specify a VS Code command or UI action and its observable result. Record which extension supplies it, including workflows that depend on a built-in extension. Verify promised SSH behavior in a remote workspace and record simulated checks separately.
4. **Close and advance.** Commit each verified slice and retain the comparison fixture. Before closing the language, review every inventory row, add slices for uncovered features, run an independent adversarial review and compare realistic upstream workloads. Record cold, warm and edited-buffer latency, peak memory and allocations where measurable. Record ratios above 2× alongside absolute times. Resource use takes priority when timings are in milliseconds; tuning remains a later focus. Open applicable rows, including unverified client workflows, keep full parity open. A user-approved deferral permits moving on with a recorded gap and a scoped completion claim.

The sequence below names the first independently checkable outcomes. The inventory and final review make it extensible when a pinned reference exposes additional behavior. Method names below use the LSP textDocument prefix unless otherwise indicated.

## Ordered slices

| ID | VS Code outcome | Protocol or editor acceptance fixture |
| --- | --- | --- |
| MD-01 | Follow a link into another Markdown file | From README.md, follow guide.md#install. Verify definition target URI and heading range with guide.md closed, then open and change the heading without saving. The old fragment loses its target. |
| MD-02 | Complete file paths and heading fragments | At guide.md#in, apply the completion textEdit. Only the fragment changes. Check duplicate headings, escaping and a missing target. |
| MD-03 | Find incoming links and rename a heading or linked file | Compare references and positive counts across two referring files. Apply rename and file-rename workspace edits; unrelated prose stays intact. |
| MD-04 | See and clear broken-link diagnostics | Enable the reference's link validation, remove an anchor and compare diagnostic range and severity. Restore it and confirm the diagnostic clears. |
| MD-05 | Finish Markdown editor and document workflows | Verify outline, workspace symbols, folding, selection and formatting against their assigned references. Exercise preview, preview navigation, link editing and image workflows in VS Code. Add and finish any missing inventory rows, then run the language closeout. |
| TOML-01 | Diagnose structural errors while editing | Duplicate a dotted key, compare diagnostic locations, then repair it. Exercise quoted keys and repeated array-table entries. |
| TOML-02 | Complete and document keys from an associated schema | Attach a local schema with a Taplo directive. Complete a key and an enum value inside the correct table. Compare replacement ranges and hover content. |
| TOML-03 | Validate values and update results after a schema edit | Change the schema for an array-table field. Check that the correct instance receives a diagnostic and that corrections clear it. Expand through the reference's associations, precedence and supported schema dialect. |
| TOML-04 | Finish structural navigation, formatting and extension commands | Compare applied format edits, repeated formatting, table navigation, symbols, folding and applicable extension commands. Complete remaining inventory rows and close TOML. |
| JSON-01 | Select the correct schema for a JSON instance | With two local schemas, use an explicit $schema and a competing file association. Compare observed precedence, then change the association and verify the new suggestions. |
| JSON-02 | Complete properties and values and read their descriptions | In a nested object, compare property and enum completion edits, descriptions on hover and handling of existing keys or a schema default. |
| JSON-03 | Receive schema diagnostics and follow external references | Follow a relative schema reference. Compare diagnostics and clearance after editing either the instance or referenced schema. Extend through the pinned dialects, composition, cycles and unresolved references. |
| JSON-04 | Finish JSON and related mode behavior | Compare strict JSON with the reference's JSON-with-comments mode, including comments, formatting, selection, folding and symbols. Qualify schema retrieval and cache behavior under trust and offline conditions. Complete remaining inventory rows and close JSON. |
| PY-01 | Navigate imports across a package | Resolve a relative import and re-export to the original declaration. Check definition, hover, references and counts across an unsaved file and an unopened file. |
| PY-02 | Complete inferred members and see call signatures | Compare completion and signatureHelp on a typed return value, including overloads, aliases and a shadowed name. |
| PY-03 | Diagnose, fix and refactor code | Compare live type diagnostics, native lint and formatting against the assigned references. Apply quick fixes and rename edits, then re-run diagnostics and confirm unrelated names stay unchanged. |
| PY-04 | Finish Python extension workflows | Qualify the pinned Python/Pylance feature inventory. Include interpreter selection, run, debug and test discovery as editor workflows, with an explicit ownership decision where another extension supplies them. Complete remaining rows and close Python. |
| TS-01 | Navigate a tsconfig project | Follow an imported and re-exported symbol through a path alias. Compare target ranges, references and counts after an unsaved edit. |
| TS-02 | Complete inferred members and imports | Compare completion edits and auto-import additional edits, generic hover and overload signatureHelp. Apply the suggestion and verify the resulting program. |
| TS-03 | Diagnose, fix, rename and refactor | Compare diagnostics, quick fixes, organize imports and cross-file rename. Apply the workspace edit and compare the resulting files and diagnostics. |
| TS-04 | Finish TypeScript extension workflows | Qualify document and range formatting, highlights, inlay hints, project commands and the pinned reference's file modes, including TSX. Resolve outstanding mode or runtime ownership decisions, complete remaining inventory rows and close TypeScript. |

## Reference profiles and first action

| Language | Existing starting point | Reference profile to pin at entry |
| --- | --- | --- |
| Markdown | Heading Outline and same-document fragment intelligence | [VS Code Markdown](https://code.visualstudio.com/docs/languages/markdown), its bundled language service and the project's Prettier formatting contract |
| TOML | Table Outline, parent-table navigation and value-type hover | Even Better TOML and Taplo, including [schema association](https://taplo.tamasfe.dev/configuration/using-schemas.html) and the [stdio language server](https://taplo.tamasfe.dev/cli/usage/language-server.html) |
| JSON | Document/range formatting, syntax diagnostics, Outline and same-resource schema pointers | [VS Code JSON and JSON Schema editing](https://code.visualstudio.com/docs/languages/json) |
| Python | Same-file lexical editing, docstrings, native lint and scoped formatting | [VS Code Python and Pylance](https://code.visualstudio.com/docs/python/editing), Pyright for comparable intelligence and Ruff for lint/format |
| TypeScript | Same-file type/value navigation, completions, JSDoc and scoped formatting | [VS Code TypeScript](https://code.visualstudio.com/docs/languages/typescript), its bundled tsserver and the project's formatting contract |

Start with the Markdown inventory and the two-file MD-01 fixture. Extend the [packaged editor harness](../../../scripts/verify-vscode-navigation.cjs) and reuse the stdio client used by the [existing comparisons](../../../scripts/compare-language-navigation.py). Version pins, fixture outputs and timings belong with the evidence for each slice.
