# M02-T03: Share built-in defaults consistently

- Status: complete for the accepted JSON scope; focused protection passed.
- Priority: P0.
- Dependencies: M02-T01; also subject to the milestone gates.
- Implementation approval: user authorized M02 on 2026-11-17 with "Go ahead"; part of [B04](first-source-batch.md) using M01's established shared engine.
- User acceptance: implemented overnight scope accepted on 2026-11-17 at `6c616f0`; unfinished parent scope remains open.
- Protection: focused tests for accepted parser/LSP/compiler behavior pass; see [acceptance record](../../verification/acceptance-2026-11-17.md).

## Outcome

CLI and generic LSP clients produce the same output from the shared built-in formatting policy; VS Code can reuse it later.

## Scope

Reuse M01-T03's built-in defaults and exclusion checks. No project-config discovery, settings precedence, config watchers or custom ignore patterns. Accept the protocol-required FormattingOptions fields but use the documented fixed policy instead of client style overrides. Keep file/language/exclusion context per document across multiple workspace roots.

## User verification

User formats identical JSON through CLI and LSP from different workspace directories. Output agrees even when client tab/space preferences differ. Built-in exclusions remain effective, and nearby .prettiest.json/.prettierrc files have no effect as configuration. No custom VS Code extension is required.

## Evidence and completion

LSP uses the same `internal/format` policy and RFC validator as CLI. Required
protocol options are validated, then the fixed policy is applied. No config,
EditorConfig, ignore file, workspace settings or filesystem document load occurs.
URI context is decoded lexically independently of server CWD; local file and
custom unsaved URIs share exclusions. Workspace folders do not change defaults.

Manual verification showed CLI-identical output with tabSize8/99 and tabs
requested; expanded objects still use two spaces/LF. Excluded node_modules URI
returns[] and clears diagnostics. Unicode and CRLF synchronization examples
are in [M02-T01](M02-T01-lsp-server.md) and the
[verification guide](../../verification/overnight-2026-11-17.md). Build/vet and
independent source review passed. User acceptance/tests remain pending.

Before requesting acceptance, record exact manual commands/editor steps, expected results, the identifiable source snapshot, build/static-check evidence, and known limitations here. After explicit batch acceptance, add and run focused unit and functional tests for meaningful accepted behavior and failure cases; record results here.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
