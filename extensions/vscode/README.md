# Prettiest for VS Code

Choose the VSIX for your desktop: `darwin-arm64` for Apple Silicon, `linux-arm64` for Linux AArch64, or `linux-x64` for Linux AMD64. Install it using **Extensions → Install from VSIX…**. The extension bundles the native Go language server.

## Formatting and live diagnostics

Open a saved or untitled document and choose **Format Document With… → Prettiest**. The package enables the language IDs advertised by its server, including Python, Go, Terraform and Terraform variables. Several formatters handle a subset of their language. **Format Selection** supports JSON values and supported TypeScript declarations. For format on save, set the default formatter for the language you use.

```json
{
  "[python]": {
    "editor.defaultFormatter": "prettiest-local.prettiest",
    "editor.formatOnSave": true
  }
}
```

Python syntax errors and bare `except` findings appear in **Problems** as you edit. Formatting can reuse the result for the current buffer version. Prettiest registers **Terraform** for `.tf` and **Terraform Variables** for `.tfvars`, including `.auto.tfvars`. Both use the bundled Terraform syntax highlighting. Terraform JSON files continue to use VS Code’s JSON mode.

## Document navigation

**Outline** and **Go to Symbol in Editor** work in local and untitled Go, JSON, Python, JavaScript, JSX, TypeScript, YAML, Ansible, TOML, Markdown, HTML, CSS and Swift documents. Results follow unsaved edits.

Use **Go to Definition** or **Find All References** on Python lexical names, YAML aliases, Markdown heading fragments, HTML fragment links, CSS custom properties, and local JSON Schema pointer references. Click a reference count to see its locations. A count appears only when the server finds a use.

Hover over a Python function call to see its declaration and literal docstring. Hover over a local JSON Schema reference to see the target’s title, type and description. In TOML, hovering over a key shows its qualified path and value type. In YAML and Ansible, use **Ctrl+Space** after `*` for visible anchor names. In Markdown, type `[link](#` and use **Ctrl+Space** to complete a heading fragment.

## Go navigation and type information

Go files and untitled Go documents support **Go to Symbol in Editor** and Outline. The server reads the open source, including unsaved edits. It lists declarations and nested type members. With both Prettiest and gopls providing document symbols, VS Code can display entries from both providers.

Use **Go to Definition** (F12) on a variable, constant, type, function, field or method declared in the open Go file. **Find All References** lists uses in the same open file, respecting shadowed names and unsaved changes. Hover shows declaration signatures and comments. Completion offers lexical names and members of same-file types, and the server highlights resolved identifiers. Counts cover the open file. Imports, definitions and uses in sibling files require package-aware navigation.

## Terraform Outline

Use **Go to Symbol in Editor** (⌘⇧O on macOS) or open **Outline** in Explorer to find declarations in the current Terraform document. Resources and data sources appear under their full addresses, for example `aws_vpc.main` and `data.aws_vpc.main`. The list also includes module calls, variables, outputs and each named local. It follows unsaved edits and works from the open buffer over Remote SSH. Provider installation and schema export are unnecessary for this command.

## Terraform completion

Inside an object passed to a local module input, press **Ctrl+Space** to list fields from the child variable’s object type. Suggestions include optional fields and omit keys already supplied in that object.

In the first quoted label of a `resource` or `data` declaration, type a prefix such as `aws_iam_` or press **Ctrl+Space** to list matching types from the selected provider schemas. Choosing a type replaces the first label’s text and preserves the instance name.

Press **Ctrl+Space** on a blank argument line, or start typing a name. In a module call with a local source, suggestions include child-module variables from the workspace and show their type and description. In a resource or data source, suggestions draw on the project’s cached provider schemas and include configurable attributes and nested blocks. Terraform meta-arguments depend on the containing block. Required inputs sort first, and selecting a block inserts a snippet.

Inside a `variable` block, try **Ctrl+Space** after the type declaration to insert `description`, `nullable`, or a `validation` block. Inside an `output`, the same shortcut offers `value`, `depends_on`, and other output fields. Core block completions use the module’s `required_version` when it matches a supported release, with Terraform 1.15.8 as the default.

In an expression, start typing a function such as `length` to see its signature and insert a call. In `type =`, completion offers type constraints such as `object` and `list`. Typing a dot after an object-typed variable such as `var.client_security_group.` offers the fields from its declaration, including nested object fields.

## Terraform provider schemas

In an expression such as `aws_directoryservicedata_group.management_rdp.`, type the dot or press **Ctrl+Space** to list the instance's readable top-level members. These include computed attributes exported by the selected provider. Data sources use the same lookup after `data.<type>.<name>.`. For resources using `count` or `for_each`, select an instance first, for example `aws_instance.web[0].`.

In a trusted Terraform project, opening a Terraform file triggers a background check. Prettiest runs `terraform providers schema -json` when the cache is missing or the lockfile or installed plugin metadata has changed. File watchers catch changes under `.terraform/providers`, and the extension checks again on save or window focus. A failed refresh preserves the last successful export.

Prettiest infers provider versions per provider address. A root’s locked selection takes precedence. Shared modules also use a selection that all known callers agree on. Where no single version is selected, completion and hover use the newest compatible provider schema available in the same workspace folder. This works in the background, including when opening a module directly. A missing matching schema leaves Terraform meta-arguments and module-derived suggestions available.

Terraform can contact its configured state backend during export. Set `prettiest.terraform.autoRefreshProviderSchemas` to `false` to reuse existing caches and run refreshes manually.

The JSON lives under `terraform-schemas-v1/` in the extension’s local global storage. Each project URI, including the SSH host alias, gets its own file. **Prettiest: Show Output** lists the cache directory. For a failed export, it shows the local or SSH execution context, project directory, command, and available status or recognized Terraform diagnostic. Choose **Show Output** on a manual refresh warning.

Prettiest expires inactive schemas after 30 days and removes the least recently used inactive schemas when the combined local and SSH cache exceeds 512 MiB. Schemas in use by open Prettiest windows can temporarily take the cache over budget. Cleanup runs in the background on activation, after a successful refresh and when a schema is released. It also clears abandoned temporary exports older than 24 hours. Opening an evicted project rebuilds its cache when automatic refresh is enabled.

Over Remote SSH, Terraform runs on the SSH host and the Go language server reads the cache on the client. Remote export requires VS Code 1.98 or newer with terminal shell integration. Use **Prettiest: Refresh Terraform Provider Schemas** to force a refresh, including after plugin changes in a custom Terraform data directory.

## Terraform hover and highlighting

Hover over the argument name in a local module call to read the child variable’s full type constraint, description, nullability, and whether the caller must supply it. Object constraints retain their field names and layout. F12 opens the child declaration.

Hover over the type in a resource or data source declaration to see its provider and open its Registry documentation. Hover over a provider argument name for its type, flags and available description. Provider documentation comes from the installed plugin. Public providers can also supply a resource or data-source Registry link when their source address is known. Prettiest uses the module’s provider requirements and, in trusted workspaces, its saved dependency lockfile to select the Registry link.

References such as `aws_vpc.this` in `aws_vpc.this.id` receive a single semantic token styled as a variable reference. Object values and direct assignments use the same member-access scope. Your theme controls its appearance. Use **Developer: Inspect Editor Tokens and Scopes** to check for the `terraformAddress` token.

## Terraform navigation

Hold **Cmd** and hover over a Terraform address such as `var.region`, `local.name`, `aws_vpc.main` or `data.aws_vpc.main` to underline the qualified address. In a `.tf` file, press **F12** on a local or variable name to open its declaration. For `module.network.vpc_id`, F12 on `network` opens the module block. F12 on `vpc_id` opens the output of a local child module inside the workspace. **Shift+F12** lists uses. Click the reference count above a declaration to show its uses in the editor. Enable `editor.codeLens` to see the counts.

In a local module call, hover over an input argument name to read the child variable’s description, or press **F12** to open its declaration. Caller arguments do not add to the variable’s reference count.

Press F12 inside a local module source such as `"./modules/network"` to open the child’s `main.tf`, or its alphabetically first indexed `.tf` file if it has no `main.tf`. VS Code applies your existing Explorer auto-reveal setting. Use **Shift+F12** on the source path to list callers of that directory.

F12 on `id` in `aws_vpc.main.id` or `data.aws_vpc.selected.id` opens the corresponding top-level resource or data declaration. Each traversal counts as one reference. A declaration displays a reference count once it has at least one indexed use. In `aws_subnet.app[var.zone].id`, `zone` still navigates to the variable.

Open the project folder to include saved sibling files and local child modules. Unsaved edits in open buffers take precedence. In Restricted Mode, navigation uses open files only.

## Terraform over Remote SSH

Install the VSIX for your local desktop in VS Code. Connect with **Remote-SSH: Connect to Host…** and open the remote project folder. Prettiest runs its bundled Go server on your client machine. Use **Developer: Show Running Extensions** to check where it runs.

Opening a Terraform file in a trusted SSH workspace starts a background scan. The scan reads eligible `.tf` files and module dependency lockfiles through VS Code’s SSH connection into a temporary local directory. VS Code file watcher events update the local copy. If watcher exclusions suppress an external edit, navigation can stay stale. Reload the window to rebuild the copy. Definitions, Cmd-hover and reference counts use the remote workspace, including unsaved edits; selecting a result opens its remote URI. Restricted Mode uses open documents only. Remote Terraform formatting uses the open buffer, and **Prettiest: Lint Saved File** checks the saved `.tf` or `.tfvars` file. Project-tool linting over SSH is outside this version’s scope.

While the mirror is updating, completion uses open Terraform buffers in the same workspace. Built-ins and visible declarations can appear immediately. Published provider schemas can supply type names while the mirror is still indexing. Suggestions that need unopened module files become available on subsequent completion requests after indexing.

Run **Prettiest: Show Output** to see startup, SSH scan activity, slow completions and failures. Set `"prettiest.trace.server": "messages"` in VS Code Settings to see protocol method names, response timings and completion result counts in that channel. Completion lines identify the `buffer` or `ready` path. Message tracing omits document text and suggestion payloads.

## Lint a saved file

Save the active file, then run **Prettiest: Lint Saved File** in the Command Palette. Inspect findings in **View → Problems**. **Prettiest: Show Output** shows details when a provider cannot finish. Saved-file results clear when you edit or close a document. The extension keeps results for up to 16 open files with findings.

| Saved file | Checks |
| --- | --- |
| Python | Built-in syntax and bare `except` (E722) |
| JSON | Built-in syntax |
| Terraform and Terraform variables | Built-in HCL checks |
| Go | Go vet and golangci-lint |
| JavaScript and TypeScript, including JSX and TSX | ESLint, plus the TypeScript checker for TypeScript |

Go, JavaScript and TypeScript use project tooling and require the file to be inside a trusted workspace. Open the folder containing the project's `go.mod`, ESLint flat configuration or `tsconfig.json` so Prettiest can discover it. Project configurations and tools can load their own dependencies. Built-in checks also work in Restricted Mode. The command reads the saved file and reports findings without applying fixes.

## Build

To build the CLI archives and extension on GitHub, select **Actions → release → Run workflow**. The preview artifact includes a CLI archive and a VSIX for each supported platform, and SHA-256 checksums. To publish those files to GitHub Releases, set the extension version in both npm manifests and push the matching tag (for example, `v0.0.18`). Both paths reuse successful branch checks for the same commit or run the checks before packaging.

GitHub Actions runs GoReleaser on Ubuntu. Each VSIX bundles the executable from its matching CLI archive. A host-native build supplies the capability list used to generate the extension manifest.

On macOS ARM64, run `extensions/vscode/package.sh` from the checkout. It builds the current server with the project candidate packager, verifies the payload checksums and writes the versioned VSIX under `bin/`. An optional argument selects an existing verified server package directory. Packaging requires the project Go toolchain and dependencies, Python 3, Node.js and npm.

## JSON Outline

Prettiest provides JSON properties and array entries in Outline and Go to Symbol in Editor for local and untitled JSON documents. The built-in JSON extension can contribute a second outline when both providers are enabled.
