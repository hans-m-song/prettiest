# Terraform highlighting

`terraform.tmGrammar.json` is adapted from the TextMate grammar in [hashicorp/syntax v0.7.1](https://github.com/hashicorp/syntax/blob/v0.7.1/syntaxes/terraform.tmGrammar.json), distributed under the [Mozilla Public License 2.0](LICENSE.txt). This upstream version is bundled by HashiCorp Terraform for VS Code 2.40.1. The grammar is included in the VSIX and is read directly by VS Code.

Prettiest applies the existing member-access and splat rules inside object values so references use the same scopes as direct assignments.
