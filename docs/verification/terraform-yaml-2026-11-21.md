# Verify Terraform and plain YAML formatting

Use `./bin/prettiest` in the checkout or `./prettiest` in the extracted
macOS arm64 package. The binary builds in both formatters. The examples
below use explicit files or stdin.

## Terraform configuration and variable files

```sh
printf '%s\n' 'project="example"' 'regions=["a","b"]' |
  ./bin/prettiest format --stdin-filepath sandbox.auto.tfvars
```

Expect exit 1 and formatted HCL with spaces around the assignments and
after the comma. Reformatting the result exits 0 and prints identical
bytes. An explicit `.tf` or `.tfvars` file works without a language flag.
For stdin without a virtual path, supply `--language terraform`.
Terraform JSON inputs such as `.auto.tfvars.json` select the JSON formatter.

Compare a representative module with Terraform 1.15.8's `fmt` using
report-only stdout. The built-in formatter follows the pinned HCL writer
for layout. It preserves the source's expression shape, label spelling
and comments where Terraform CLI applies additional rewrites.

## Plain YAML

```sh
printf '%s\n' 'root:' '      enabled: true' '      names: [red,blue]' |
  ./bin/prettiest format --language yaml
```

Expect exit 1, with two-space block indentation and a space after the
comma. Reformatting the result exits 0 and prints identical bytes. Explicit
`.yaml` and `.yml` files select this formatter. Check comments and quoted
values against the original. The supported subset is block maps and
sequences, and single-line flow collections. The formatter returns the
source with a diagnostic for block scalars, anchors, aliases, tags, directives,
complex keys and multi-document YAML. Templated YAML has a separate delivery task.

## Malformed input and safe writes

```sh
printf '%s\n' 'regions = [ "a"' | ./bin/prettiest format --language terraform
printf '%s\n' 'names: [unfinished' | ./bin/prettiest format --language yaml
```

Each command should exit 2, write the original bytes to stdout and report
a physical position to stderr. On scratch copies of malformed files, verify
that `format --write scratch.tf` and `format --write scratch.yaml` leave their
contents unchanged. Valid explicitly named files can use `--write`.

Check `./bin/prettiest capabilities --json` for the `terraform` and `yaml`
formatter entries. The current task records list supported syntax and
known limits.

[Terraform task](../milestones/07-language-support/M07-T12-terraform.md) · [YAML task](../milestones/07-language-support/M07-T07-yaml.md)
