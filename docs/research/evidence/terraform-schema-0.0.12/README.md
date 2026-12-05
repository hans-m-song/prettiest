# Historical AWS schema fixture

The AWS Terraform documentation catalog in extension 0.0.12 packaged schema data from HashiCorp
terraform-ls v0.39.0 (commit
40b6758355e8d8c255787ba7b4ad788c0b119cd7), which generates embedded schemas
with `terraform providers schema -json`. The selected AWS provider schema is
v6.56.0 (commit
36e90d7720952d07c6fd023ac34fac5e2c05e742). Only AWS resource and data-source
blocks are retained in a compact, per-type ZIP archive; no Terraform LS or AWS
provider implementation code is copied.

This fixture and its accompanying LICENSE are retained for historical provenance. Current packages load schemas from installed providers.
