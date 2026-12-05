# ## Deployment notes: [network runbook](https://example.invalid/network)
#
# - Check the [runbook](https://example.invalid/apply) before applying.
#   - Confirm the workspace is correct.
#     - Review the diff before approving.
#   - Run `terraform plan` and inspect the output.
#
#     ```hcl
#     module "network" {
#       source = "example.invalid/network/aws"
#     }
#     ```

terraform {
  required_version = ">= 1.5.0" # trailing hash comment with [link](https://example.invalid/version)
}

# Separated comment group one.
# Its second line stays in the same group.

# Separated comment group two, with `inline code`.

// Slash comment with a Markdown [link](https://example.invalid/slash).
// - first list item
// - second list item

/* Block comment with Markdown:
 * - first item
 *   - nested item
 * ```hcl
 * locals { enabled = true }
 * ```
 */
variable "description" {
  type    = string // trailing slash comment with `code`
  default = "literal # hash, // slashes, /* markers */, [link](https://example.invalid/string)"
}

locals {
  comment_like  = "url=https://example.invalid/#fragment and /*text*/ //text"
  here_document = <<-DOC
    # Markdown-looking heading, not an HCL comment
    - list item with [link](https://example.invalid/heredoc)

      ```hcl
      // This is heredoc text, not a comment token.
      /* This is heredoc text too. */
      ```
  DOC
}
