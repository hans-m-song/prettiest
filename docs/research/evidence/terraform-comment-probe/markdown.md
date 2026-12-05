## Deployment notes: [network runbook](https://example.invalid/network)

- Check the [runbook](https://example.invalid/apply) before applying.
  - Confirm the workspace is correct.
    - Review the diff before approving.
  - Run `terraform plan` and inspect the output.

    ```hcl
    module "network" {
      source = "example.invalid/network/aws"
    }
    ```
