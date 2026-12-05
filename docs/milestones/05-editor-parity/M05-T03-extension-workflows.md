# M05-T03: Complete VS Code commands and parity review

- Status: standalone Terraform highlighting confirmed by the user. The 0.0.6 extension batch adds module source, resource and data-source navigation with corresponding reference counts. Candidate 0.0.8 shows only positive declaration reference counts and removes the module source count. The user reported the annotation change working. The user reported client-side Terraform over Remote SSH working in 0.0.10. Provider documentation hover, persistent address coloring and local module input navigation are the 0.0.11 batch.
- Priority: P2.
- Dependencies: M05-T01, M05-T02; also subject to the milestone gates.
- Implementation approval: user requested the extension update and explicitly approved saved-file lint with external checkers restricted to trusted workspaces on 29 November 2026. The user also selected both module-call and local child-output navigation, alongside variable and local definitions and reference counts. On 30 November the user approved client-side Terraform support for Remote SSH.
- User acceptance: Terraform highlighting, the 0.0.8 count display and 0.0.9 qualified Cmd-hover confirmed. Other workflows await verification.
- Focused Terraform count, navigation and definition-link protocol tests passed.

## Outcome

The extension supplies the agreed Prettier-like workflow, with every baseline feature accounted for.

## Scope

Add format code actions on save, force-format commands, status/error visibility, and the supported remote-workspace behavior. A create-config command applies only if a later configuration feature is explicitly approved; it is not required by the initial fixed-defaults product. Review the pinned extension manifest and documentation feature by feature. Explicitly record differences for configuration features, npm modules/plugins, executable config, unsupported languages, browser-only environments, or other unapproved items.

## Terraform document symbols, 3 December 2026

Version 0.0.22 adds document symbols for Terraform Outline and Go to Symbol in Editor. This batch covers managed resources, data sources, module calls, variables, outputs and individual locals in one open Terraform document.

The local macOS ARM64 installation reports 0.0.22. Build and vet passed across the release grammar set. In a manual stdio session with the bundled binary, an untitled buffer returned all six declaration kinds. The resource and data source named main had distinct label ranges. A local following a non-BMP character had the expected UTF-16 offset, and renaming it in an unsaved change updated the result. VSIX SHA-256 is `a4d09b66d85b0b381221788c91cb2f717d452e4d258d9585ec23b92ee5be3bea`.

Syntax errors can limit what the native HCL parser recovers. For example, a repeated local name in the same block can yield just the first entry. Distinct resource and data declarations retain their individual addresses.

To verify, open a file declaring both `resource "aws_vpc" "main"` and `data "aws_vpc" "main"`. In the Outline or ⌘⇧O picker, select each address and check its destination. Rename a local without saving and check that its new name appears. The user confirmed Outline was working on 3 December 2026 with 0.0.22 installed. The editor environment was unspecified. Explicit Remote SSH verification remains open. Automated extraction and stdio regressions cover declaration identities, label ranges, UTF-16 coordinates, both LSP response formats and an unsaved rename.

## User verification

User verifies command palette actions, default formatter selection, format-on-save/code actions without duplicate edits, and the approved workspace environments. The final parity matrix marks each feature accepted, deferred, or intentionally different; it does not claim unrestricted parity.

The 0.0.8 count regression uses a managed resource, two data sources and a module call sharing the name `main`. The focused Go test checks that only referenced declarations get counts and that F12 resolves the intended declarations.

## Provider type and member completion in 0.0.19–0.0.20

The user reported that 0.0.19 member completion works. Version 0.0.20 adds a separate completion site for the first quoted type label. To verify it, place the cursor after `aws_iam_` in `resource "aws_iam_" "name" {}` in a workspace with an AWS schema. Select a resource type and check that the quotes and second label survive the edit. Repeat in a `data` declaration to check the data-source namespace. Editor acceptance of 0.0.20 is pending.

## Terraform language completion and module input hover in 0.0.18

Darwin ARM64 VSIX SHA-256 is `1197181b1b9531f0676496f91bddbe6f2f3e348bd9ae8c7a0bc93dd05a3d34a4`. Release build, Go vet and isolated VS Code installation passed. The installed server checksum matches the packaged server.

The user reported that module input hover and Terraform autocomplete were working in 0.0.18. The verification environment was unspecified. Remote SSH verification for this batch remains open. The comparison baseline is Terraform 1.15.8. The Go server reads the child module's variable declaration for hover, uses versioned Terraform core schemas for block editing, and uses the project provider export for provider-specific arguments. The [core schema generator](../../../scripts/terraform-core-schema/README.md) records the upstream pin and how to regenerate the core table.

Post-acceptance regression checks passed in `internal/lsp` and `internal/terraformnav`. They cover a protocol hover over a caller argument backed by an unopened child variable file, the blank line after a multiline object type, validation and output fields, function prefixes, type constraints, and boolean flag values.

1. Hover over an object-valued argument name in a local module call. Compare its fields, nullability, required status and description with the variable reached by F12. Try a variable with an explicit default and `nullable = false`.
2. In that variable declaration, invoke completion on the blank line after the closing parenthesis of `object({...})`. Insert `validation`, then complete its `condition` and `error_message`. Already-declared attributes should be absent when adding a new key.
3. Compare an output body with a variable body. The output offers `value`, `depends_on` and `precondition`. Check prefix replacement in an existing assignment preserves its value.
4. In an output value, complete a built-in function such as `length` and a traversal such as `var.client_security_group.`. Compare those suggestions with the ones inside a variable type constraint. Repeat in a Remote SSH window to exercise the client-side mirror.

## Automatic Terraform provider selection in 0.0.17

Darwin ARM64 preview SHA-256 is 344b881ac168c8051fb91b1c8878695f36f20cefd51ccb094c132cec21ef7bf1. Release build, Go vet, syntax checks and isolated installation passed. The packaged client, inventory and cache sources match the checkout. Local and Remote SSH editor verification remains pending.

Open a shared module used by two initialized roots directly. Hover and request completion on a provider resource. When both roots lock the same provider release, that release should supply documentation and fields. If their selections differ, the highest compatible release available in the workspace folder should supply them. Open a file directly in each root to check that its own locked release wins. Check the same workflow in a trusted Remote SSH folder. No editor context selection is required.

## Schema cache retention in 0.0.14

Darwin ARM64 candidate SHA-256 is 7b3852e8bfcfdb2c0f944311aede41df90c8a4ded1c5c5727117d368a17cd800. The release build, static checks, independent source review, isolated extension installation and installed-byte checks passed. Multi-window editor verification and post-acceptance tests remain pending. Reload all windows on 0.0.14 to enable cross-window protection.

Approved on 30 November 2026. Cleanup covers the local and SSH projects sharing the extension storage directory. The limits are 30 days since last use, 512 MiB across schema files, and 24 hours for abandoned temporary exports. Open schemas remain available when their combined size exceeds the budget.

For editor verification, open the same initialized project in two updated VS Code windows. Close the Terraform documents in one window and confirm a provider-specific hover and completion still work in the other. Use the cache directory reported in Prettiest Output to check cleanup, and verify that reopening an evicted project regenerates its JSON when automatic refresh is enabled.

## Project provider schemas in 0.0.13

Darwin ARM64 candidate SHA-256 is a3f14b5f17783d9ff834ded0ae6188cd2c52757fa7acaf9c255eca2891e5e1b8. The VSIX shrank from 15,622,440 to 14,133,149 bytes. Release build, targeted Go vet, JavaScript and shell syntax checks, package inspection and isolated VS Code installation passed. Interactive local and SSH export, cache reuse and automatic invalidation await user verification.

Open a Terraform file in a trusted, initialized project. Choose a resource from an installed provider and request argument completion, then hover over an attribute. Check the cache directory printed by **Prettiest: Show Output** for the project JSON. Reopen the folder and check the existing cache is reused. After changing the installed provider version, check that the same JSON file is replaced and that completion reflects the new version. Repeat over Remote SSH from a local extension installation. A project-specific provider with a distinctive attribute makes the source of the documentation easier to verify.

## Terraform argument completion and reference colors in 0.0.12

With only the caller open, place the cursor beneath a local module’s source argument and invoke Ctrl+Space. Check the child’s required and optional variables, insert an input, then check its hover and F12 destination. With count set, check that for_each is omitted. Compare AWS resource arguments, data-source arguments, nested provider blocks, and lifecycle rules. Repeat in a trusted Remote SSH window. Compare the styling of the same module output reference inside a locals map and as a direct argument value.

The Darwin ARM64 VSIX has SHA-256 38d547cb1ba236091841c0ccfff908e849b354b14241dda66703203022ab4bdb. The release build, Go vet, JavaScript syntax checks and isolated VS Code installation passed. The installed grammar and client match the checkout. Editor verification is pending locally and over Remote SSH.

## Provider hover cards and semantic address coloring in 0.0.11

The user approved ordinary hover cards, theme-aware coloring for qualified references, and F12 plus description hover on local module input names. The module input feature excludes references and CodeLens changes. Verify a plain hover over `aws_flow_log` in a resource declaration and over its `traffic_type` attribute. In `aws_vpc.this.id`, check that the resource type and name share a token style and the attribute keeps its syntax styling. Compare a remote file with the same file opened locally. In a caller with a local module source, hover over an input argument to read the child variable’s description. F12 should open its declaration, even in an unopened file. Check that this new link leaves Shift+F12 and the variable’s reference count unchanged. Check the resource versus data source Registry destinations and a provider declared in an unopened sibling.

The 0.0.11 Darwin ARM64 VSIX has SHA-256 a936c5b909d866778de203675933767523c5abb097886e2776f9099cf6634096. Release build, Go vet, source checks and isolated VS Code installation passed. Editor acceptance is pending for local and Remote SSH hover, persistent address coloring and F12 on local module arguments. Module arguments are definition targets only.

## Client-side Terraform over Remote SSH in 0.0.10

Install the VSIX locally on an Apple Silicon Mac, connect to an SSH workspace in desktop VS Code and open a caller `.tf` file. Use F12 on a reference into an unopened sibling and on a local module output. Check that both destinations are on the SSH host. Edit a reference without saving and check the new count, then change a saved, unopened `.tf` file and check that navigation updates. Verify formatting and native saved-file lint on remote Terraform. In Restricted Mode only open buffers should contribute to navigation. The Darwin ARM64 VSIX has SHA-256 `9dc60f961232bb8a49f7745558c7734de26499982617771abb323785c35a9e54`. The release build, Go vet, JavaScript syntax checks and isolated VS Code installation passed. The installed extension entry point, mirror and lint sources matched the checkout. The user subsequently reported that the Remote SSH extension was working in their editor.

## Terraform Cmd-hover in 0.0.9

In VS Code, hold Cmd and move between the parts of a qualified address. Verify the underline spans the address for `var.region`, `local.name`, `aws_vpc.main`, and `data.aws_vpc.main`. In `module.network.vpc_id`, check that the module address and the child output offer their respective destinations. In `aws_subnet.app[var.zone].id`, the index variable has its own link. The Darwin ARM64 VSIX has SHA-256 `fcee5ddfcdb7448990f8d4b36d6b1a8a79b3fbdede49e6515baa0c61f9b95f73`. Release-tag build and vet passed, and VS Code installed the package in an isolated profile. On 30 November 2026 the user confirmed that Cmd-hover works in their editor. Focused regression tests passed for qualified address spans, distinct module and output targets, an indexed variable, UTF-16 protocol ranges and the legacy Location response.

## Terraform resource annotations in 0.0.7

The Darwin ARM64 package has SHA-256 `94e6c7b9f56bcea715beec31f559a16711c2fffcf42becc43446170705d57ca3`. Release-tag build, vet and isolated profile installation passed. Verify an unused managed resource has no CodeLens and referencing it produces a clickable count. Semantic reference highlighting remains open.

## Terraform source and attribute navigation in 0.0.6

The 0.0.6 Darwin ARM64 VSIX has SHA-256 `ad0595bafdccc4076d10e9dd098ec388be4e5295a4da3a1e5a793685486e70b1`. Build and vet passed with the release grammar tags. VS Code installed the VSIX in an isolated profile. The bundled server matched the package build checksum. Editor interaction and post-acceptance regression tests are pending.

With Prettiest as the Terraform navigation provider, use F12 on the source string in a local module call. It should open the child directory’s `main.tf`, falling back to its alphabetically first indexed `.tf` file. Verify Explorer follows your existing auto-reveal preference. In 0.0.8, use Shift+F12 on the source path to inspect callers of that directory.

Press F12 on `id` in `aws_subnet.app[var.zone].id` and `data.aws_vpc.selected.id`. Confirm each opens the owning declaration and that F12 on `zone` opens the variable. Click each declaration’s count and compare it with the listed use locations. One traversal contributes one reference, including when several attribute names navigate to the same declaration.

## Evidence and completion

After the user disabled the HashiCorp extension, Terraform files lost highlighting. Version 0.0.3 had activation selectors but no language or grammar contributions. Version 0.0.4 registers `.tf` and `.tfvars` and packages the Terraform TextMate grammar from hashicorp/syntax v0.7.1. VS Code installed the new VSIX in a profile with only Prettiest. Using VS Code’s own tokenizer and the installed package, a resource declaration in `main.tf` received block and label scopes, and `prod.auto.tfvars` received assignment, boolean and comment scopes. The user subsequently confirmed highlighting in their editor.

The Darwin ARM64 0.0.5 VSIX has SHA-256 `8ca8d73453fb420cd589290e8fb4e637fdda6038b0bfa3667390ab6d3a00ed1b`. VS Code installed it in an isolated profile. Its server resolved a local and a variable in an unopened sibling file, a module name in the calling file, and its output in an unopened child directory. A manual stdio session exercised offsets after an emoji, compared each declaration’s count to its reference locations, and observed the local count fall from one to zero after an unsaved edit. A saved sibling rename with preserved length and modification time invalidated the old definition and triggered a CodeLens refresh. Verify F12 and click the count in VS Code with only Prettiest enabled. After acceptance, add focused regression coverage for the requests and extension workflow.

The 0.0.3 Darwin ARM64 VSIX has SHA-256 `7a7874d8b3e28f0bc97bdff813059eced6dd756bcc6edbe53530f50ded75f766`. VS Code 1.148.0 installed it into an isolated profile and listed `prettiest-local.prettiest@0.0.3`. Its installed server matched the independently rebuilt Go executable, SHA-256 `73e0054a120a3865fdc0072dd4948945243d40d44b1bf40ba60f40530433916e`. Both extension JavaScript files matched source. JavaScript and shell syntax checks, Go build and vet passed. Interactive editor verification remains pending.

The package derives formatting activation from the bundled binary’s inventory for file and untitled documents. Selection formatting is separately registered for JSON and the TypeScript declaration subset. The command palette also exposes **Prettiest: Lint Saved File** for supported saved files. The extension uses explicit native providers in Restricted Mode. Companion tooling requires a saved file in a trusted workspace folder. Provider failures are reported in Output and surfaced to the user even when a partial result contains findings.

Install `bin/prettiest-local-0.0.10-darwin-arm64.vsix` using **Extensions → Install from VSIX…**. In a Python buffer, format `value=1` and verify `value = 1`. Save a bare `except` clause containing `pass`, run **Prettiest: Lint Saved File**, and verify E722 appears once in Problems. Edit the buffer and confirm the command asks you to save. In Restricted Mode the built-in checks are available and companion checks are disabled. [User guide](../../../extensions/vscode/README.md)

[Milestone](README.md) · [Roadmap](../../roadmap.md)
