# M07: Expand built-in language support

**Reconciled status, 3 December 2026.** Closed for the accepted Go formatting and struct-tag alignment baseline (T01 and T11). Remaining formatter and lint slices continue in M09. Cross-language editor intelligence belongs to M08. [Follow-up register](../09-follow-ups/README.md)

## Original scope and evidence

Add the requested built-in formatters while retaining the accepted parser, CLI, LSP, and malformed-input policies. The user approved the Terraform and plain YAML CLI batch on 21 November 2026 through 13:00 Brisbane.

- Priority: P1 (requested language expansion; release-order relative to M04/M06 remains unresolved).
- The active feature batch extends CLI, stdio LSP and syntax inspection before final benchmark and release work. Terraform, plain YAML and large-file candidates have separate verification records. Templated YAML has a separate scope.
- Go formatting and tag alignment are accepted and protected. Terraform and plain YAML have a candidate ready for user verification.
- Shared constraints: one Go executable with cgo disabled. Existing JSON and Go paths remain covered by their accepted contracts. Evaluate a backend per language and bundle only selected grammar and scanner artifacts. Prettier defaults apply to its supported languages. Pin separate references for Terraform and Swift. Verify the CLI first, with the same built-in policy exposed to LSP in scoped follow-ups. Formatting support requires both a syntax path and a printer.
- Completion: each scoped task is implemented, manually verified, user accepted, and protected after acceptance under the project's batch gates. No complete TypeScript or TSX support is implied.

## Proposed task order

| Order | Task | Dependency | Status |
| --- | --- | --- | --- |
| 1 | [T01 Go formatting](M07-T01-go-format.md) | M02 | Complete for scoped formatter |
| 1a | [T11 Go struct-tag alignment](M07-T11-go-tag-alignment.md) | T01 | Complete for scoped columns/cleanup |
| Current batch | [T14 Python CLI lint and formatting](M07-T14-python.md) | Native Python grammar | Awaiting acceptance |
| Initial batch | [T12 Terraform](M07-T12-terraform.md) | HCL pin and distribution review | Awaiting acceptance |
| Initial batch | [T07 Plain YAML](M07-T07-yaml.md) | YAML grammar and presentation preflight | Awaiting acceptance |
| Current batch | [M06-T04 Large files](../06-release/M06-T04-large-input.md) | Per-slice validation and output contracts | Large JSON candidate awaiting verification |
| Current batch | [T05 Markdown host](M07-T05-markdown-host.md) | Goldmark host slice | Awaiting acceptance |
| Current batch | [T06 Markdown fenced code](M07-T06-markdown-fences.md) | T05 and built-in JSON formatter | Awaiting acceptance |
| Current batch | [T09 Swift](M07-T09-swift.md) | Native Swift grammar | Narrow single-property CLI/LSP formatting candidate awaiting acceptance |
| Separate scope | [T13 Templated YAML](M07-T13-yaml-templates.md) | Plain YAML formatting plus dialect-specific behavior | Quoted Ansible expressions and Go-template inspection candidates |
| Later | [T02 TOML](M07-T02-toml.md) | Native TOML parser | Assignment-spacing candidate |
| Later | [T03 CSS](M07-T03-css.md) | Native CSS parser | Flat ruleset candidate |
| Later | [T04 A HTML host](M07-T04-html.md#a--format-the-html-host) | Native HTML parser | Document element opening-tag candidate |
| After T04 A and T03 | [T04 B CSS in HTML](M07-T04-html.md#b--format-css-in-style-elements) | Accepted HTML host and standalone CSS | Proposed |
| Later | [T08 JSX](M07-T08-jsx.md) | Native JavaScript grammar | JSX opening-tag candidate |
| Later | [T10 Go CST](M07-T10-go-cst.md) | Native Go grammar, separate from T01 | CLI inspection candidate |

Confirm format defaults, parser fidelity, resource limits and pinned
sources per slice. In the first batch,
keep language selection separate from formatter dispatch and retain the
existing JSON snapshot cache. Reuse that same formatter in a later LSP
slice and expose capabilities only where implemented. Add grammar subset
tags and notices when a slice links new GoTreeSitter grammars. Check the
artifact's linked tables and scanner data because shared metadata can
remain in a subset build.

The first CLI batch uses explicit files and stdin. Directory discovery
and LSP selection retain their existing language scope. Reuse the shared
formatting result and diagnostic types,
with fresh formatting for a new LSP language until measured editor usage
justifies a syntax cache. Check a clean build, inspect the dependency list
and smoke-check the packaged output with an empty `PATH` for each slice.

[Language resolution](../../../internal/languages/languages.go) · [Shared formatter](../../../internal/format/format.go) · [LSP document selection](../../../internal/lsp/documents.go)

Markdown and YAML start with scoped host formatting, with code fences and
multi-document YAML layered on after verification. [M06-T04](../06-release/M06-T04-large-input.md)
tracks explicit large-file modes. T08 targets JavaScript with JSX. TSX
remains deferred.

See the [formatter reference investigation](../../research/2026-11-21-language-formatter-references.md)
for upstream parsers, printers, grammar pins and embedding constraints.

## Gates and references

Use the [roadmap batch gates](../../roadmap.md#ordering-and-gates) and [upstream-port principles](../../../AGENTS.md#implementation-principles). Maintain source pins and notices before substantial translation. Where no accepted Prettier formatter exists for a requested syntax, define and approve a behavior baseline rather than inventing an upstream style claim. Record source evidence and manual observations per task; only user acceptance advances its status.

[Back to roadmap](../../roadmap.md)
