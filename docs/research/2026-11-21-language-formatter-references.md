# Language formatter references: Markdown, YAML, Terraform and Swift

Research snapshot: 21 November 2026. This note records source feasibility and
behavior risks for M07 planning. It does not approve implementation, establish
formatter acceptance, or extend the M00 architecture. Source edits, builds and
behavioral tests were not performed.

## Findings

| Target | In-process Go path | Reference behavior | Main boundary |
| --- | --- | --- | --- |
| Markdown/GFM | Goldmark is a pure-Go CommonMark parser with GFM extensions and retained source information; a Markdown printer still needs to be implemented. The GoTreeSitter cache also includes block and inline grammars with Go scanners. | The accepted Prettier 3.10.1 pin has Markdown printing and embedding code. | Define CommonMark/GFM scope. Keep front matter, raw HTML and unsupported GFM blocks opaque; format fenced children only after their formatter and fragment adapter are accepted. |
| YAML | A source-token printer over the available YAML grammar is the best fit for Prettier-like output and retained comments. `yamlfmt` is an alternative pure-Go formatter/library, but its default is a parse/serialize/encode pipeline with a different style contract. | The accepted Prettier 3.10.1 pin has a separate YAML printer. | Scalar spelling, schema resolution, comments, block scalar content, tags, anchors and document separators can be changed by a value-level round trip. Start with a deliberately small syntax scope. |
| Terraform `.tf` / `.tfvars` | HashiCorp `hclwrite.Format` is an in-process Go formatter and a direct candidate for a built-in formatter. | Terraform `fmt` defines the canonical Terraform style; the pinned Prettier core reference does not establish an HCL style. | Keep `.tfvars.json` and `.tf.json` in JSON mode. Preserve heredoc/template text and validate syntax before formatting. |
| Swift | A Go printer over the candidate Swift CST is possible, but there is no established pure-Go Swift formatter to bundle. | Apple’s `swift-format` is a Swift package/tool and its README explicitly says its style is one possible style, not an official Swift style standard. | Pin Swift syntax/tool versions and approve a behavior baseline. Operator fixity, multiline/raw strings, conditional compilation and macros need explicit support limits. |

The current formatter defaults and Prettier pins are recorded in [M00 source
pins](../milestones/00-contracts/upstream-sources.md). M00's own compiler/runtime
direction still applies. The local GoTreeSitter artifact inventory below proves
that its module contains candidate grammar artifacts; it does not prove their
compatibility with Prettiest's compiler/runtime or accept using that runtime
outside the TypeScript-inspection scope in D21.

## Local grammar and scanner preflight

Inspected the existing read-only module cache at
`/Volumes/Data/tmp/prettiest-parser-spike.zoMD3x/modcache/github.com/odvcencio/gotreesitter@v0.57.0`.
Its `grammars/languages.lock`, `grammars/grammar_blobs`, and
`grammars/runtime` include:

| Syntax | Locked grammar source | Cache extension | External-scanner fact |
| --- | --- | --- | --- |
| Markdown blocks | `tree-sitter-grammars/tree-sitter-markdown` `a0a00f817d02412bd92c54d316f164d827b57b5c` | `.md` | Go scanner has block/list/fence and pipe-table tokens. |
| Markdown inline | same repository, `f969cd3ae3f9fbd4e43205431d0ae286014c05b5` | separate grammar | Separate inline scanner and grammar. |
| YAML | `tree-sitter-grammars/tree-sitter-yaml` `a1c4812a73ec5e089de8e441fdea3a921e8d5079` | `.yaml`, `.yml` | Go scanner tracks indentation and parser context. |
| HCL | `tree-sitter-grammars/tree-sitter-hcl` `64ad62785d442eb4d45df3a1764962dafd5bc98b` | `.hcl`, `.tf`, `.tfvars` | Go external scanner is present. |
| Swift | `alex-pinkus/tree-sitter-swift` `00bbb0a2550f8bc0023a2a4992922d51ae045626` | `.swift` | Go external scanner is present. |

The upstream lock and scanner implementations are available at the cited
commits: [Markdown](https://github.com/tree-sitter-grammars/tree-sitter-markdown/tree/a0a00f817d02412bd92c54d316f164d827b57b5c),
[Markdown inline](https://github.com/tree-sitter-grammars/tree-sitter-markdown/tree/f969cd3ae3f9fbd4e43205431d0ae286014c05b5),
[YAML](https://github.com/tree-sitter-grammars/tree-sitter-yaml/tree/a1c4812a73ec5e089de8e441fdea3a921e8d5079),
[HCL](https://github.com/tree-sitter-grammars/tree-sitter-hcl/tree/64ad62785d442eb4d45df3a1764962dafd5bc98b),
and [Swift](https://github.com/alex-pinkus/tree-sitter-swift/tree/00bbb0a2550f8bc0023a2a4992922d51ae045626).

The module's `docs/external-scanners.md` marks Markdown block reuse as
certified, while Markdown inline, HCL, Swift and YAML are fallback/uncertified
for incremental reuse. This describes the module's incremental path, not fresh
parse validity or formatter correctness. The cache contains generated blobs and
ported scanners that are coupled to GoTreeSitter's runtime; importing them
directly is a separate architecture choice from compiling pinned grammar inputs
with Prettiest. No parser or formatter behavior was exercised in this audit.

The cache's `licenses/grammars.json` records MIT for both Markdown grammars,
MIT for YAML, Apache-2.0 for HCL, and MIT for Swift. The pinned grammar notice
files are [Markdown](https://github.com/tree-sitter-grammars/tree-sitter-markdown/blob/a0a00f817d02412bd92c54d316f164d827b57b5c/LICENSE),
[YAML](https://github.com/tree-sitter-grammars/tree-sitter-yaml/blob/a1c4812a73ec5e089de8e441fdea3a921e8d5079/LICENSE),
[HCL](https://github.com/tree-sitter-grammars/tree-sitter-hcl/blob/64ad62785d442eb4d45df3a1764962dafd5bc98b/LICENSE),
and [Swift](https://github.com/alex-pinkus/tree-sitter-swift/blob/00bbb0a2550f8bc0023a2a4992922d51ae045626/LICENSE).
Retain per-grammar and scanner provenance if copying or deriving artifacts; the
module's summary is not a complete transitive notice audit. `hclwrite` is a
separate dependency under MPL-2.0 ([v2.25.0 package metadata](https://pkg.go.dev/github.com/hashicorp/hcl/v2@v2.25.0/hclwrite)).

## Markdown/GFM and fenced code

The approved [Prettier 3.10.1 source pin](../milestones/00-contracts/upstream-sources.md#immutable-references)
includes [Markdown language code](https://github.com/prettier/prettier/tree/deda65fd47c285b974e2a4397f26a33cfc1746b8/src/language-markdown).
Prettier's plugin contract exposes an `embed` hook that asks the child parser
to create a document for code inside another language; its documentation uses
Markdown fences as an example ([plugin embedding](https://prettier.io/docs/plugins#embed)).
This is a useful algorithm reference, not a runtime dependency or automatic
fragment contract for Prettiest.

[Goldmark](https://github.com/yuin/goldmark) is a feasible Go host parser:
its README claims CommonMark 0.31.2 compliance, GFM extensions for tables,
strikethrough, autolinks and task lists, and source-retaining syntax metadata.
It lists GitHub alerts as a separate extension, so “GFM” should mean the
declared specification/features rather than all GitHub rendering behavior.
The project currently labels Goldmark v2 early-stage; pin a v1 or v2 release
and verify the needed source positions before choosing it. The alternative
GoTreeSitter block/inline pair has committed parser assets and Go scanner ports,
but separate grammars mean span/source-ownership checks are part of the
preflight.

Prettier's pinned printer is the formatting reference; Goldmark provides a
parser, not a Markdown formatter. Formatting can affect list tightness, nested
container indentation, reference-definition resolution, inline escaping, hard
breaks, and whether a line becomes an indented code block. Keep source spans
and opaque-node boundaries. Front matter is not part of CommonMark/GFM, and
raw HTML can carry semantics that a Markdown host printer should not rewrite.

Fenced code is a second layer. Initially keep unknown, unlabeled and unclosed
fences verbatim. For supported children, define alias resolution, dedent and
prefix restoration, CRLF/non-ASCII source offsets, size/depth budgets and
delimiter growth. A child formatter's complete-file parser is not automatically
a snippet formatter; for example, Go function-body fragments need a separate
adapter. The current M07-T06 proposal preserves an invalid child fence while
formatting valid host Markdown around it, and preserves a malformed host in
full. The partial-child behavior extends the agreed whole-document malformed
input policy, so it requires explicit approval and must not be presented as an
upstream requirement. The proposed first `json` fence reuses the complete JSON
formatter; add YAML, Terraform and Swift labels only after each child formatter
and adapter has its own accepted scope ([M07-T06](../milestones/07-language-support/M07-T06-markdown-fences.md)).

## YAML

The pinned [Prettier YAML source](https://github.com/prettier/prettier/tree/deda65fd47c285b974e2a4397f26a33cfc1746b8/src/language-yaml)
is the printer baseline. A source-aware Go printer over the pinned Tree-sitter
grammar can keep source tokens, comments, key ordering and raw scalar spellings
available. If supported-node layout is built using a parsed value tree, use the
tree only for layout decisions and preserve source syntax where the formatter
does not have a complete semantic equivalence rule.

YAML 1.2.2 distinguishes presentation from data-model semantics: literal `|`
and folded `>` block scalars differ; indentation/chomping headers affect scalar
content; schemas resolve plain scalar spellings; tags identify node types; and
anchors/aliases form graph references. Comments are presentation-only but often
carry human or tool conventions. The [YAML 1.2.2 specification](https://yaml.org/spec/1.2.2/)
and [core schema](https://yaml.org/spec/1.2.2/ext/glossary/) support these
boundaries. Reparse-and-encode can normalize quotes, scalar forms, comments,
document markers or ordering in ways users observe, even when a selected schema
would consider two scalar forms equivalent.

[`yamlfmt`](https://github.com/google/yamlfmt) is a pure-Go formatter and
exports a library interface, so it is a possible alternative implementation
if its style is explicitly selected. Its documented default formatter parses
and re-encodes through a fork of `yaml.v3` ([formatter documentation](https://github.com/google/yamlfmt/blob/main/docs/config-file.md));
it is not a Prettier-output substitute. Keep it development-only unless the
project accepts its own output contract and auditing confirms comment/order and
scalar behavior for the selected YAML scope. Do not load the library and claim
the pinned Prettier behavior without comparison evidence.

A conservative first syntax slice is one UTF-8 document with supported block
or flow mappings/sequences, preserving key order and comments. Retain or refuse
block scalars, tags, aliases, directives and multi-document streams until
their source movement is proven safe. Explicitly distinguish whole-file
malformed-input preservation from any extension that would format around a
bad region.

## Terraform `.tf` and `.tfvars`

Terraform's official [`fmt` command](https://developer.hashicorp.com/terraform/cli/commands/fmt)
defines an opinionated canonical style and formats standard input or selected
files. The HCL Go module exposes [`hclwrite.ParseConfig`](https://pkg.go.dev/github.com/hashicorp/hcl/v2@v2.25.0/hclwrite#ParseConfig)
to obtain positioned diagnostics and a token-preserving file, then emit
`File.Bytes()` for the built-in path. HCL's [`Format(src)`](https://pkg.go.dev/github.com/hashicorp/hcl/v2@v2.25.0/hclwrite#Format)
and [`hclfmt` command](https://github.com/hashicorp/hcl/blob/main/cmd/hclfmt/main.go)
are useful comparison points; the direct `Format` API returns bytes without
diagnostics and can format broken syntax, so it needs a parse gate. The current
[M07-T12 proposal](../milestones/07-language-support/M07-T12-terraform.md)
records Terraform CLI rewrites to compare around label quoting, type
expressions and interpolation unwrapping. Treat those as expected differences
to verify against the pinned CLI, not facts about an unpinned release. Pin the
exact HCL module and Terraform reference version before source approval.

The local HCL grammar lock already lists `.tf` and `.tfvars`. Terraform defines
`.tfvars` as variable assignments in Terraform/HCL syntax. A `.tfvars.json`
file is a JSON object; `.tf.json` is also Terraform's JSON-based configuration
variant ([Terraform files](https://developer.hashicorp.com/terraform/language/files),
[variable files](https://developer.hashicorp.com/terraform/language/values/variables)).
Route `.tf` and `.tfvars` to HCL, and JSON variants to JSON using exact suffix
rules. Do not match `.tfvars.json` as HCL simply because its name contains
`.tfvars`.

Source-sensitive HCL cases are heredocs including `<<-` indentation, template
interpolation (`${...}` and `%{...}`), comments around attributes, nested
blocks, and object/tuple expressions. `hclwrite.Format` is a strong reference
path for Terraform-compatible layout, but lock the HCL/CLI versions and check
those cases before claiming parity. It formats syntax; it does not evaluate
provider schemas or validate a deployment.

## Swift

Swift has no accepted Prettier formatter in the M00 source set. Apple's
[`swift-format`](https://github.com/swiftlang/swift-format) supplies a primary
comparison implementation and can be used during development. Its README says
the current output style is one possibility rather than an official Swift
standard; its package uses SwiftSyntax modules and is itself written for the
Swift toolchain ([package manifest](https://github.com/swiftlang/swift-format/blob/main/Package.swift)).
That makes the executable/package a development-only reference for a Go
product. Do not spawn it as a hidden runtime dependency or imply that its output
is Prettier-compatible. Pin SwiftSyntax, swift-format and Swift language
versions, then approve which defaults become built-in.

The GoTreeSitter cache's Swift grammar is from the actively maintained
`alex-pinkus/tree-sitter-swift` fork. The scanner makes a parse path available,
but a parser alone cannot choose Swift style. Operator whitespace is
fixity-sensitive; multiline and raw strings have exact content boundaries;
conditional compilation can contain inactive or incomplete branches; and
macro syntax evolves with the language. Begin with inspection and supported
whole-file formatting only. A Go printer should leave unsupported constructs
unchanged at the whole-document gate rather than guess a spacing rule.

## Templated YAML: Helmfile and Ansible

The `.yaml` extension does not guarantee plain YAML source. Helmfile documents
Go `text/template` in `helmfile.yaml` and `values.yaml.gotmpl`; plain
`values.yaml` is used verbatim. Helmfile adds Sprig and its own functions,
including `env`, `exec`, `readFile` and `fetchSecretValue`
([Helmfile templating](https://helmfile.readthedocs.io/en/latest/templating/)).
Go's [`text/template`](https://pkg.go.dev/text/template) also has whitespace
trim actions (`{{-` and `-}}`) that deliberately remove adjacent source
whitespace. The standard library's [`text/template/parse`](https://pkg.go.dev/text/template/parse)
can inspect action syntax with function checking skipped, without executing
functions. Rendering during format would evaluate data, environment, files,
commands or secrets. Never render user templates as part of formatting; do not
read template inputs to discover their values.

Ansible uses Jinja2 in playbooks and templates, and evaluates templates on the
control node ([Ansible templating](https://docs.ansible.com/projects/ansible-core/devel/playbook_guide/playbooks_templating.html)).
Jinja has expression (`{{ }}`), statement (`{% %}`) and comment (`{# #}`)
forms, plus whitespace-trimming controls that change generated output
([Jinja template syntax](https://jinja.palletsprojects.com/en/stable/templates/)).
Jinja control flow can emit or remove YAML structure; ordinary YAML parsing
does not resolve it. Jinja is implemented in Python and Ansible adds its own
filters and context, so this is not a native Go formatter path.

The sanitized structural findings recorded in [M07-T13](../milestones/07-language-support/M07-T13-yaml-templates.md)
were supplied by the main agent; this audit did not open the underlying user
files. The Helmfile sample has a standalone Go-template assignment, pipelines
that generate or indent YAML fragments after sequence markers, inline
interpolation and trim markers. The Ansible sample has three quoted Jinja
interpolations as mapping values. These require separate handling: preserve
Ansible template-bearing scalar bytes and quotes while formatting surrounding
valid YAML; for Helmfile protect action bytes, trim-adjacent whitespace,
standalone assignments and sequence containers where fragment output changes
shape. Keep Jinja statements in block scalars and implicit Ansible expressions
such as `when` opaque. Branches or arbitrary fragment insertion need their own
parser/layout contract.

For both systems, treat template constructs as an additional language layer.
The safest initial behavior is to preserve files containing unsupported
template statements or unbounded YAML effects as a whole. Later support can
format only syntactically verified YAML spans while preserving every template
delimiter/action and its whitespace trim behavior. Never run Helmfile or
Ansible to get a rendered document for formatting. The proposed T13 behavior
is a project extension and awaits source approval and user verification.

## Development references versus bundled product code

| Tool/source | Role in this project |
| --- | --- |
| Pinned Prettier 3.10.1 | Development comparison for Markdown and YAML printers; its JS package is not a bundled runtime. |
| Goldmark | Possible Go parser dependency for Markdown; custom printer remains project code. |
| GoTreeSitter v0.57.0 cache | Candidate grammar/scanner source evidence only; blobs require GoTreeSitter runtime and do not establish own-runtime compatibility. |
| HCL `hclwrite` | Candidate bundled Go formatter for `.tf`/`.tfvars`, subject to source/license approval and syntax-validation contract. |
| `yamlfmt` | Development comparison unless a distinct built-in style/output contract is accepted. |
| `terraform fmt`, `swift-format` | Development-only canonical/style comparisons. Do not shell out in CLI/LSP. |
| Helmfile, Ansible/Jinja | Their renderers are not format dependencies; never execute templates during formatting. |

No generated output or runtime behavior was checked for this report. Each
language task still needs its own accepted syntax scope, source/notice map,
manual output checks and acceptance; grammar availability alone does not
complete a formatter.
