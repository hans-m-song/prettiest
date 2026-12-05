# Prettiest

A formatter and fault-tolerant parsing engine being built in Go, following Prettier and Tree-sitter with languages built into a single binary.

## Features

**Implemented:**

- Build-time JSON grammar compilation into Go tables.
- CLI syntax-tree inspection with fields, byte spans and retained source.
- Recovered JSON trees with ERROR/MISSING markers and diagnostics.
- JSON formatting with built-in Prettier-style defaults.
- Bounded formatting for large JSON objects through the CLI and LSP.
- Stdin/stdout, formatting checks, safe writes and built-in exclusions.
- Malformed formatting preserves the input with diagnostics.
- JSON LSP over stdio: unsaved buffers, formatting, diagnostics and UTF-16 synchronization.
- Conservative JSON subtree reuse and parser-work inspection.
- TypeScript syntax-tree inspection and recovery using built-in GoTreeSitter.
- Go CLI/LSP formatting using Go's printer, with positional struct-tag alignment.
- Terraform configuration and variable-file formatting for explicit files and stdin.
- Plain YAML formatting for explicit files and stdin.
- [Python CLI lint and formatting](docs/milestones/07-language-support/M07-T14-python.md) for .py and .pyi sources.
- A local [VS Code extension](extensions/vscode/README.md) for formatting, live diagnostics, explicit saved-file linting and Terraform language features. The user reported member completion working in 0.0.19; 0.0.20 is a preview candidate for provider type-label completion, pending editor verification.
- Built-in JSON and Terraform checks and saved-project linting with go vet,
  golangci-lint, ESLint and native TypeScript.

The 0.0.21 preview includes the [cross-language incremental syntax candidate](docs/milestones/04-incremental-syntax/M04-T01-incremental-parsing.md), with CLI inspection across edits and bounded editor syntax reuse. Earlier feature coverage and manual verification are recorded in [the 29 November feature batch](docs/verification/features-2026-11-29.md).

**Planned:**

- Broader TypeScript printing, incremental editor parsing and language-specific editor features.
- Broader language coverage, including template-aware YAML layout and CSS embedded in HTML.
- Scanner-aware fresh-versus-incremental equivalence across supported languages.
- Broader VS Code language and workflow parity; the 0.0.20 provider type-label completion preview also needs editor verification.

## Releases

Pushing a version tag such as `v1.2.3` runs golangci-lint and, after it passes, GoReleaser publishes archives for macOS ARM64, Linux AMD64 and Linux ARM64. Each archive contains the standalone executable and its license notices. Verify downloads against the accompanying SHA-256 checksum file with `shasum -a 256 -c` on macOS or `sha256sum -c` on Linux.

## Quickstart

The verified macOS arm64 executable is `./bin/prettiest`. To build a separate
development copy with Go 1.27.1, run `CGO_ENABLED=0 go build -o bin/prettiest-dev ./cmd/prettiest`
and use `./bin/prettiest-dev` in the examples.

```sh
printf '%s\n' '{"a":1,"b":[2,3]}' | ./bin/prettiest format --language json
./bin/prettiest format file.json
./bin/prettiest format --write file.json
```

Put flags before operands. `--stdin-filepath name.json` selects JSON for stdin;
`format file.json` writes to stdout. Multiple files or a directory report files
needing formatting on stderr. Without `--write`, format exits 1 if changes are
needed, including for stdin; otherwise it exits 0. Successful `--write` exits 0.
Invalid input or operational errors exit 2. Invalid files are never rewritten.
Use `inspect file.json` for a syntax tree. Formatting uses built-in defaults.
See the [roadmap](docs/roadmap.md) and [B03 verification steps](docs/milestones/01-json-cli/M01-T03-formatting-cli.md).

Use `./bin/prettiest format --stream package-lock.json` to format a supported
large JSON object to stdout. The LSP server uses the same engine for large
JSON documents. See [large JSON verification](docs/verification/json-stream-2026-11-21.md)
for the supported shapes and editor steps.

Use `inspect file.ts` for a TypeScript syntax tree, `inspect --json file.ts`
for structured output, or `inspect --summary file.ts` for counts. Pass
`--language typescript` when reading stdin. See the
[TypeScript inspection guide](docs/verification/typescript-inspect-2026-11-20.md).

For Go, use `format file.go` or `format --language go` on stdin. The
[format CLI guide](docs/verification/cli-contract-2026-11-17.md) covers exit
codes and file selection. The [tag column guide](docs/verification/go-tag-columns-2026-11-17.md)
and [tag whitespace guide](docs/verification/go-tag-whitespace-2026-11-17.md)
cover struct-tag alignment and separator spaces.

For a large Go project, `format --workers 3 --language go ./` checks multiple
files concurrently and reports changes in file order. The default is serial.

```sh
./bin/prettiest format main.tf
./bin/prettiest format example.auto.tfvars
./bin/prettiest format deployment.yaml
```

Terraform uses the built-in HCL writer. Plain YAML covers common single-document
maps, sequences and single-line flow collections. Templated YAML has a separate
delivery scope. See the [Terraform and YAML guide](docs/verification/terraform-yaml-2026-11-21.md)
for stdin, writes and syntax limits.

## Lint a saved project

```sh
./bin/prettiest capabilities
./bin/prettiest lint --workspace .
./bin/prettiest lint --provider govet path/to/file.go
./bin/prettiest lint --language typescript --json --workspace ./frontend
```

JSON syntax and Terraform HCL checks run inside Prettiest. Terraform workspace
lint checks one module directory for syntax and duplicate variable and output declarations.
The [Terraform lint candidate](docs/milestones/06-release/M06-T03-cli-contract.md#terraform-integration-candidate-25-november-2026)
uses HashiCorp’s native Go HCL library. Its separate Terraform CLI adapter is a
research reference. Run other
checks on trusted projects with the corresponding companion tools installed.
Go uses `go vet` and golangci-lint v2. JavaScript uses ESLint. TypeScript uses
ESLint and the native compiler. Use `--provider` to select one. The command
reports findings on stdout and provider failures on stderr. Exit 0 means clean,
1 means findings, and 2 means a check could not complete. Use `--json` for
per-target results. The [lint guide](docs/verification/lint-2026-11-19.md)
covers provider discovery, file scope and diagnostic positions.

The [Go tag guide](docs/verification/go-tags-2026-11-17.md) and
[original Go guide](docs/verification/go-format-2026-11-17.md) describe retained
candidates using their earlier CLI contract.

The [overnight verification guide](docs/verification/overnight-2026-11-17.md)
covers the new candidate slices. The [delivery record](docs/verification/delivery-2026-11-17.md)
links the local package, measurements and current limits.
