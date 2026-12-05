# M07-T07: Format YAML

- Candidate ready for user verification. Source batch approved on 21 November 2026 through 13:00 Brisbane.
- Outcome: format explicit `.yaml` and `.yml` files and plain YAML stdin in the CLI. LSP and directory discovery are follow-up slices.
- Dependencies: check source-span, scanner, and recovery behavior of GoTreeSitter v0.57.0's YAML grammar against the YAML specification and pinned Prettier.

## Scope

Use the bundled GoTreeSitter v0.57.0 YAML grammar and scanner. The first
printer rewrites trivia between concrete source tokens for single-document
UTF-8 block maps, block sequences and single-line flow collections.
It uses two-space indentation and Prettier-style spacing. It preserves
scalar spelling, quoting, mapping order and comment text. Reparse the
result and compare its token structure before emitting a formatting edit.

The initial slice has no width-based wrapping. Block scalars, multiple
documents, directives, tags, anchors, aliases and complex mapping keys
preserve the entire source with a diagnostic. Later slices can add these
constructs after verifying their syntax and movement rules.

The follow-up adds multi-document formatting, including separator ownership,
directive scope and comments between documents, within current memory limits.
Expand block-scalar, tag and alias coverage with independently checked YAML
semantics. This supplies the accepted per-document formatter for
[large-file streaming](../06-release/M06-T04-large-input.md).
Quoted expressions and embedded template source need the byte-preserving
policy in [M07-T13](M07-T13-yaml-templates.md).

Keep fixed built-in policy, no plugins/config discovery, and whole-document preservation for malformed input.

## Manual verification and status

Compare Kubernetes manifests and GitHub Actions workflows with the pinned
Prettier output for supported constructs. Reparse before and after and check
scalar values, key order, anchors, aliases, tags and comments. Include a
malformed tail, significant trailing blank lines in a block scalar and
separator-like text inside a scalar. Check idempotence and unchanged input
when formatting is refused.

## Candidate evidence

The shared [Terraform and YAML candidate](M07-T12-terraform.md#candidate-evidence)
is built with the TypeScript and YAML grammar subset tags. Manual checks
on the packaged binary produced these results.

- The public nginx Deployment and Prometheus manifest outputs matched
  Prettier 3.10.1 byte for byte. The Deployment rerun exited 0 and matched
  its first formatted output. A single fresh-process run on the 1,301-byte
  Prometheus manifest observed 21.8 MiB peak RSS.
- A single explicit document marker and literal brace text inside a quoted
  scalar were preserved while their containing YAML was formatted.
- Malformed and unsupported anchor input exited 2 with original stdout
  bytes. A malformed file kept its bytes after `--write`. A valid explicit
  `.yml` file was safely rewritten. Compound `.yaml.gotmpl` selection
  returned a usage error.
- The parser uses a configured 512 MiB parser budget. The shared 64 MiB input
  and 128 MiB output limits and a separate formatting-work budget apply.

[Manual verification guide](../../verification/terraform-yaml-2026-11-21.md) · [nginx Deployment fixture](https://github.com/kubernetes/website/blob/542bad2ab92dd6ee7916b2b916d84cda64c77f6c/content/en/examples/application/nginx/nginx-deployment.yaml) · [Prometheus fixture](https://github.com/prometheus-operator/kube-prometheus/blob/v0.14.0/manifests/prometheus-prometheus.yaml)

Focused automated tests await user acceptance.

[YAML 1.2.2](https://yaml.org/spec/1.2.2/) · [Pinned Prettier YAML source](https://github.com/prettier/prettier/tree/deda65fd47c285b974e2a4397f26a33cfc1746b8/src/language-yaml)

[Milestone](README.md) · [Roadmap](../../roadmap.md)
