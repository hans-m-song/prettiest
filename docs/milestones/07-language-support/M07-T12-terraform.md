# M07-T12 · Format Terraform configuration

- Candidate ready for user verification. Source batch approved on 21 November 2026 through 13:00 Brisbane.
- Outcome: format local `.tf`, `.tfvars` and `*.auto.tfvars` files and
  explicit stdin via `--language terraform`. Add LSP after CLI acceptance.
- Backend pin: HCL v2.25.0 at commit `00057cf06d7b38a3f89e6e54d622eee98322b314`. Comparison uses Terraform 1.15.8.

## Scope

Use `hclwrite.ParseConfig` for positioned syntax diagnostics and a
token-preserving file, then write through a bounded output buffer.
Return original bytes on parse diagnostics. Use HCL layout rules for indentation, spacing and
alignment, preserving comments, templates, heredocs, labels and expression
tokens. HCL's whitespace formatter can accept broken syntax and needs the
parse gate. Terraform CLI applies further rewrites. Use pinned
`terraform fmt` as the comparison oracle and record differences on label
quoting, type expressions and interpolation unwrapping. Additional rewrites
need their own compatibility slice.

The syntax path uses a Go dependency and requires no Terraform binary,
provider configuration, state or project initialization. Terraform also accepts
JSON variable files (`.tfvars.json`, including `.auto.tfvars.json`). They use
the current JSON formatter through their `.json` suffix. A follow-up can
recognize compound suffixes explicitly and check that the JSON root is an
object if Terraform-variable mode needs that contract. Keep syntax formatting
independent of variable value loading and evaluation. Defer
`.terraform.lock.hcl` and generic HCL discovery until their policies are
agreed. Review HCL's MPL-2.0 distribution obligations and
transitive notices before promoting a package.

Current behavior was verified with a synthetic JSON variable object on stdin
and `--stdin-filepath fixture.auto.tfvars.json`. The existing binary selected
JSON, printed the formatted object and returned exit 1 for changed output.

Start within the existing input and output limits. Check peak RSS on realistic
modules before selecting the HCL cap. Cooperatively cancel the CLI around
validation and printing, and document any calls that cannot be interrupted.

Start with explicitly named files and stdin. The CLI's recursive discovery
currently selects files via the same suffix resolver and excludes only
`.git` and `node_modules`. Gate Terraform discovery until a follow-up
defines how it skips downloaded modules under `.terraform`. Include an
acceptance fixture with an installed-module-shaped directory when enabling it.
[Current file discovery](../../../internal/files/expand.go)

## User verification

Format files from a Terraform module with nested blocks, variable types,
comprehensions, alignment, templates and heredocs, plus a `.tfvars` file,
an `.auto.tfvars` file and equivalent JSON variable input.
Compare the output against the pinned oracle and explicit expected differences.
Check idempotence, preserved literal values and comments, positioned diagnostics
for malformed input, and no rewrites of malformed files under `--write`.

## Candidate evidence

The verified macOS arm64 binary at `bin/prettiest` has SHA-256
`afc7a7c4deccaa8d0d8426ccf0e4eaa277306e460da28e4593f531c671a8774c`.
The package is under `bin/terraform-yaml-2026-11-21/prettiest-darwin-arm64`.
Go 1.27.1 build, vet, module verification, package checksums and all 136
source manifest hashes checked out with cgo disabled.

- The 59,651-byte VPC module matched Terraform 1.15.8 byte for byte.
  A fresh process observed 21.9 MiB peak RSS on that file.
- A variable block with a bare label and string-form type demonstrated the
  deliberate policy difference. HCL output retained both forms. Terraform
  CLI quoted the label and unwrapped the type.
- The packaged binary formatted `.auto.tfvars` with an empty `PATH`. It
  performed a valid `--write` and refused a malformed file, preserving
  report-only stdout and on-disk input bytes on the malformed case.
- HCL parsing and layout construction are synchronous. Cancellation is
  checked before and after those calls and during writes. The shared 64 MiB
  source and 128 MiB output limits apply.

[Manual verification guide](../../verification/terraform-yaml-2026-11-21.md) · [VPC module fixture](https://github.com/terraform-aws-modules/terraform-aws-vpc/blob/v5.19.0/main.tf) · [Notices and HCL source availability](../../../third_party/NOTICES.md)

Focused automated tests await user acceptance.

[HCL Go APIs](https://pkg.go.dev/github.com/hashicorp/hcl/v2/hclwrite) · [Terraform fmt docs](https://developer.hashicorp.com/terraform/cli/commands/fmt) · [Terraform fmt implementation](https://github.com/hashicorp/terraform/blob/v1.15.8/internal/command/fmt.go) · [Mozilla's MPL guidance](https://www.mozilla.org/en-US/MPL/2.0/FAQ/)

[Terraform variable definition files](https://developer.hashicorp.com/terraform/language/values/variables)

[Milestone](README.md) · [Roadmap](../../roadmap.md)
