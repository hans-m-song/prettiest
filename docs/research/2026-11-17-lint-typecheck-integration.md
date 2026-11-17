# Product lint/type-check integration — 2026-11-17

Status: source-only investigation complete; product implementation is not
approved. The user confirmed this concerns checks for users' projects, not
development checks for this repository. No tools were installed or executed.

## Recommendation — updated for D18

Propose one language-neutral `diagnostics` capability for explicit saved files
or project roots, with optional companion executables behind it. The user's
subsequent direction (D18) supersedes the earlier separate `lint`/`typecheck`
command proposal. The user approved `lint` as the public name for the shared
diagnostics capability. A Go linter and a TypeScript type checker supply
diagnostics through the same CLI/LSP contract; neither defines a language- or
provider-specific subcommand.

Keep diagnostic execution out of formatting requests and their LSP worker.
D19 supersedes the separate check command: report-only format itself returns 1
when changes would be made. Lint reports findings without source changes unless
`--fix` is explicitly supplied. Fix delivery needs its own provider/write-safety
contract; the first provider slice can remain reporting-only.
Proposed examples, not implemented:

```sh
prettiest lint file.go
prettiest lint --workspace ./project
prettiest lint --language typescript --workspace ./project
```

See the [capability-oriented CLI contract](../milestones/00-contracts/contracts.md#capability-oriented-direction--d18-2026-11-17).
Document diagnostics correspond to `textDocument/diagnostic`; workspace
diagnostics correspond to `workspace/diagnostic`. The current LSP publishes
syntax diagnostics and does not yet implement these pull requests. CLI and LSP
should share capability implementations, without requiring CLI-to-LSP process
communication.

This would extend the current self-contained product direction. The existing
[decisions](../decisions.md), [contracts](../milestones/00-contracts/contracts.md)
and [Go task](../milestones/07-language-support/M07-T01-go-format.md) define
built-in formatting, no formatter configuration discovery and no Go type
checking. Optional companions are a proposed explicit exception, not an already
approved dependency. The [TypeScript milestone](../milestones/03-typescript/README.md)
also remains incomplete; compiler integration would not establish our formatter's
TypeScript coverage.

## golangci-lint

Inspected snapshot: [`175a49c07008c643490a142b3b28b3eb52fba268`](https://github.com/golangci/golangci-lint/commit/175a49c07008c643490a142b3b28b3eb52fba268),
2026-11-15. Its root license is GPL v3; Prettiest's root license is Apache-2.0.
The module declares Go 1.26 and many analyzer dependencies. These are source
facts, not a legal conclusion. Embedding or bundling it needs a deliberate
license/distribution decision.
Sources: [upstream license](https://github.com/golangci/golangci-lint/blob/175a49c07008c643490a142b3b28b3eb52fba268/LICENSE),
[module](https://github.com/golangci/golangci-lint/blob/175a49c07008c643490a142b3b28b3eb52fba268/go.mod),
[our license](../../LICENSE).

The CLI accepts package/directory/file targets and supports JSON output. The
JSON envelope contains `Issues` and `Report`; issues include linter name, text,
severity, position and optional fixes. `run` reports diagnostics; `fmt` and
`run --fix` can modify files. A first diagnostics-only adapter should use `run`
without fixes and normalize diagnostics separately from formatter results.
Sources: [quick start](https://github.com/golangci/golangci-lint/blob/175a49c07008c643490a142b3b28b3eb52fba268/docs/content/docs/welcome/quick-start.md),
[CLI contract](https://github.com/golangci/golangci-lint/blob/175a49c07008c643490a142b3b28b3eb52fba268/docs/content/docs/configuration/cli.md),
[JSON printer](https://github.com/golangci/golangci-lint/blob/175a49c07008c643490a142b3b28b3eb52fba268/pkg/printers/json.go),
[issue records](https://github.com/golangci/golangci-lint/blob/175a49c07008c643490a142b3b28b3eb52fba268/pkg/result/issue.go).

There are exported Go packages, but a suitable stable embedding interface has
not been demonstrated. The command path can call `os.Exit`; package loading uses
`go/packages.Config` with an overlay TODO. Unsaved-buffer support is therefore
unproven. This makes direct embedding a poor first integration choice.
Sources: [commands](https://github.com/golangci/golangci-lint/blob/175a49c07008c643490a142b3b28b3eb52fba268/pkg/commands/run.go),
[package loading](https://github.com/golangci/golangci-lint/blob/175a49c07008c643490a142b3b28b3eb52fba268/pkg/lint/package.go).

If every feature must remain in one executable, a separate option is selected
public [`go/analysis`](https://pkg.go.dev/golang.org/x/tools/go/analysis)
analyzers with our own project loading and diagnostic mapping. That is more work
and does not imply full golangci-lint parity. No binary-size or performance
measurements were made.

## Native TypeScript (tsgo / TypeScript 7)

Current inspected snapshot: [`microsoft/TypeScript` at
`68672025cc6f01c845051d9f9b04200b0382942c`](https://github.com/microsoft/TypeScript/commit/68672025cc6f01c845051d9f9b04200b0382942c),
2026-11-16. The staging `microsoft/typescript-go` repository is archived. Its
final README directs development to TypeScript; preview builds used `tsgo`,
while TypeScript 7.0 RC and later use `tsc`. Its old API status is not evidence
about current protocol support.
Sources: [repository metadata](https://api.github.com/repos/microsoft/typescript-go),
[pinned staging README](https://github.com/microsoft/typescript-go/blob/89d5d5b2849a0db0957065889ca58536fa6d2e4a/README.md).

Current source has a `tsc/` Go module declaring Go 1.27 and module path
`github.com/microsoft/TypeScript/tsc`. Compiler packages are under `tsc/internal/`;
the command is `tsc/cmd/tsc`, a `main` package. These do not expose a directly
importable Go compiler library for Prettiest under Go's internal-package rule.
Sources: [module](https://github.com/microsoft/TypeScript/blob/68672025cc6f01c845051d9f9b04200b0382942c/tsc/go.mod),
[command](https://github.com/microsoft/TypeScript/blob/68672025cc6f01c845051d9f9b04200b0382942c/tsc/cmd/tsc/main.go),
[Go internal guidance](https://go.dev/doc/modules/layout#internal).

The command dispatches `--lsp` and `--api`. The latter exposes a stdio server
with filesystem callbacks; synchronous transport uses MessagePack and async mode
supports JSON-RPC. This demonstrates process interfaces, but no public stability
contract was established by this investigation. The compiler submodule license
is Apache-2.0.
Sources: [API command](https://github.com/microsoft/TypeScript/blob/68672025cc6f01c845051d9f9b04200b0382942c/tsc/cmd/tsc/api.go),
[API server](https://github.com/microsoft/TypeScript/blob/68672025cc6f01c845051d9f9b04200b0382942c/tsc/internal/api/server.go),
[license](https://github.com/microsoft/TypeScript/blob/68672025cc6f01c845051d9f9b04200b0382942c/tsc/LICENSE).

A proposed TypeScript diagnostics provider would invoke a pinned native compiler on an
explicit saved project with emission disabled. Project configuration, standard
libraries and module resolution are compiler concerns, distinct from formatting.
Unsaved-buffer/LSP/API integration requires a later protocol/lifecycle design;
it is not verified here. No compiler behavior or diagnostic protocol was run.

"Read-only" here is the proposed absence of source fixes, not a verified
zero-write process guarantee. `noEmit` suppresses compiler output, but
incremental TypeScript can still write `.tsbuildinfo`. Define cache/build-info
locations and verify the pinned native invocation before claiming no project
writes; disabling emission alone is insufficient.
Sources: [noEmit](https://www.typescriptlang.org/tsconfig/noEmit.html),
[incremental](https://www.typescriptlang.org/tsconfig/incremental.html),
[incremental with noEmit](https://www.typescriptlang.org/docs/handbook/release-notes/typescript-4-0.html#--incremental-with---noemit).

## Proposed delivery order and open decisions

1. Agree optional companions versus strict single-binary checks. Keep all
   formatting self-contained regardless of the choice.
2. Define one diagnostics CLI/LSP contract, tool versions/discovery,
   project roots/config handling, diagnostic mapping, the agreed D19 exit statuses and bounded
   process cancellation/output. Missing tools should produce actionable errors,
   without automatic installation.
3. Deliver saved-project Go linting, then native TypeScript type checking as
   independently verifiable providers of the same public `lint` operation. Use
   language ID or input/project context for selection. Do not add language/tool
   subcommands or apply fixes implicitly. D19's future `--fix` mode requires a
   separately scoped implementation after fix eligibility and write safety are
   defined; its interface approval does not install/execute upstream fix tools.
4. Only then design unsaved-buffer LSP integration: separate scheduling and
   diagnostic ownership, exact document versions, overlays, cancellation and
   stale-result suppression. Saved-file output must not be presented as current
   unsaved-buffer diagnostics.

Tool-specific project configuration (`golangci` configuration, `tsconfig.json`)
is distinct from deferred Prettiest style configuration, but discovery and
workspace-root policy still need approval. This report is a proposed design,
not new configuration support or authorization to execute tools against projects.
