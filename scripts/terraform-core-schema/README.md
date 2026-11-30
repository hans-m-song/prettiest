# Terraform core completion data

The generator extracts field names, types, block labels, cardinalities and
release ranges from the core module schema used by Terraform Language Server.
The isolated Go module pins the source revision. The table includes
Terraform's built-in backend fields and a few documented language fields
missing from the core schema. The generator records those sources.

From the repository root, download the pinned module and regenerate the table.

```sh
go -C scripts/terraform-core-schema mod download github.com/hashicorp/terraform-schema
schema_dir="$(go -C scripts/terraform-core-schema list -m -f '{{.Dir}}' github.com/hashicorp/terraform-schema)"
go -C scripts/terraform-core-schema run . \
  -versions "$schema_dir/schema/versions_gen.go" \
  -output ../../internal/terraformnav/core_schema_generated.go
```

The default completion model is Terraform 1.15.8. Constraints that require a
known Terraform 1.16 release also enable its resource lifecycle `destroy` and
action trigger `on_failure` fields. Provider-defined fields come from the
project's provider schema cache.
