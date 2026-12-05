# M07-T13 · Format YAML with Go or Jinja templates

- Status: explicit `--language ansible` and stdio LSP candidate for single-document YAML with quoted substitutions. The formatter leaves expression text opaque, rejects template delimiters outside quoted scalars or comments, and inherits the YAML formatter’s block-scalar limits. Manually observed a playbook retain the quoted Jinja expression while normalizing surrounding assignment spacing. Unquoted `{{ target }}` retained its source and reported a diagnostic. Block scalars, Jinja control flow, Helmfile and general Go templates remain open.
- Outcome: format supported YAML layout while preserving template syntax and
  the whitespace that controls its rendered output.
- Depends on: the source-preserving YAML formatter in [M07-T07](M07-T07-yaml.md).

Templated YAML is a separate language mode. Its syntax contract must select
a dialect explicitly or through an unambiguous compound suffix. Define
general Go templates, Helmfile's Go template integration and Ansible/Jinja
independently, including which action bodies each dialect can parse or format.

## Examples supplied by the user

A read-only structural scan of the supplied Helmfile found a standalone
Go-template variable assignment, pipelines that generate or indent YAML
fragments after sequence markers, inline interpolation and trim markers.
The Ansible sample has three quoted interpolations used as mapping values.
These examples require different handling. Their source and values are kept
outside the repository.

## A · Keep Ansible expressions intact while formatting YAML

Start with valid Ansible YAML playbooks. Use the YAML formatter for their
structure. Preserve templated scalar spelling and quotes exactly, including
standalone Jinja expressions and substitutions embedded in text. Preserve
block scalar bytes, including Jinja statements inside literal script bodies.
Keep implicit expression values such as `when` opaque as well. Ansible role
and inventory data, lookups, filters and plugins are outside the formatter.
Deliver this under an explicit Ansible language selector. Plain YAML can
preserve valid quoted scalar bytes using its ordinary scalar rules.

**User verification:** format the supplied playbook in report-only mode.
Compare its surrounding YAML spacing, exact quoted values and document
marker, and reparse the result. Use sanitized tests for filters, block scalars,
and malformed unquoted interpolation. Structured `.yaml.j2` templates with
branch or loop directives can follow with a pinned Jinja-compatible parser
and branch-aware layout. Their behavior needs its own approval.

[Ansible variable quoting](https://docs.ansible.com/projects/ansible-core/devel/playbook_guide/playbooks_variables.html#when-to-quote-variables-a-yaml-gotcha) · [Ansible conditional expressions](https://docs.ansible.com/projects/ansible-core/devel/reference_appendices/faq.html#when-should-i-use-also-how-to-interpolate-dynamic-variable-names)

## B · Inspect Go templates and format supported Helmfile layouts

Recognize compound `.yaml.gotmpl` and `.yml.gotmpl` suffixes. First deliver
syntax inspection for Go templates via an explicit language ID and for
`.gotmpl` inputs where that dialect is known. Use the standard library
`text/template/parse` with `SkipFuncCheck` for third-party function names.
Maintain source spans independently for action bytes, comments and whitespace,
because the parser interprets trimming. This path parses syntax without
rendering, loading associated files, or invoking functions.

Then add YAML-aware formatting for supported Helmfile constructs. Use a
quote-aware template span scanner plus the syntax parser. Protect action bytes,
trim-adjacent whitespace, the standalone assignment, and the sequence
containers affected by fragment-producing pipelines. Only mask a template
span for YAML parsing where the insertion is proven to be a single scalar
or a bounded opaque region. Preserve template-bearing sequence regions
as written when their emitted YAML structure is unknown. Format independent
YAML sections with stable indentation. If boundaries cannot be determined,
preserve the whole file and report the reason. Branches that create YAML keys
or blocks, arbitrary fragment insertion, and action-layout changes are
follow-up slices.

**User verification:** inspect and run report-only formatting on the supplied
Helmfile. Require a sanitized copy with an actual layout change outside protected
regions to demonstrate that formatting proceeds. Check byte-exact protected
spans and whitespace, parse validity, idempotence and unchanged output for
ambiguous input. Compare rendered YAML only for synthetic templates with
pure fixture functions and fixed data. The supplied files are inspected as
source text.

[Helmfile Go templating](https://helmfile.readthedocs.io/en/stable/templating/) · [Go template trimming rules](https://pkg.go.dev/text/template#hdr-Text_and_spaces) · [Go template syntax parser](https://pkg.go.dev/text/template/parse)

## Large files and Markdown fences

Enable YAML document streaming for plain YAML first. Template regions can
generate document markers, alter surrounding whitespace or depend on state
across documents. A template-aware stream requires its own boundary proof.
Use the same opaque-scalar policy in a Markdown YAML fence once that child
capability is accepted.

[Milestone](README.md) · [Roadmap](../../roadmap.md)

The 29 November CLI candidate also supports `inspect --language gotemplate` and inferred `.gotmpl` files. The Go standard-library syntax parser validates control flow without executing functions. The inspection tree reports original byte ranges for text, actions and comments, including trim markers and quoted delimiter text. A missing `end` produced a syntax diagnostic. Helmfile YAML formatting and rendered-output checks remain open.
