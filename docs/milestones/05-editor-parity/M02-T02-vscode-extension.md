# M02-T02: Connect VS Code to the built-in formatter

- Status: local macOS arm64 VSIX accepted.
- Priority: P2.
- Dependencies: M02-T01, M06-T02; also subject to the milestone gates.
- Implementation approval: local installation slice requested on 22 November 2026.
- User acceptance: user confirmed installation and testing on 22 November 2026.

Task ID M02-T02 is preserved from the original plan; delivery now belongs to deferred M05.

## Outcome

A thin local VS Code extension launches the server and participates in normal formatting workflows.

## Scope

The local slice activates for JSON files and untitled JSON buffers. It
launches the bundled Prettiest executable over stdio and registers its format
providers through `vscode-languageclient`. VS Code supplies the formatter
selection and format-on-save settings. The Prettiest output channel shows
launch errors. Binary discovery, additional commands and broader editor
parity remain follow-up scope.

## User verification

From the repository, install with
`code --install-extension ./bin/prettiest-local-darwin-arm64.vsix`.
Use **Format Document With… → Prettiest** on saved and untitled JSON buffers.
Select `[1,2,3]` inside a valid JSON document and use **Format Selection**
after setting Prettiest as the default JSON formatter. Confirm it changes
to `[1, 2, 3]` and adjacent bytes stay unchanged. Enable format on save
for JSON and verify it on a saved file.

## Evidence and completion

Version `prettiest-local.prettiest@0.0.1` installed into isolated VS Code
1.147.0 user-data and extension directories on macOS arm64. The extracted
package resolves its LSP client dependency and contains an executable copy
of the verified JSON stream binary. JavaScript and shell syntax checks and
VSIX integrity checks passed.

The VSIX SHA-256 is
`3a176f7c517d013a61a920719369e7329e921d3368c16e9cf03bc1d16db493ea`.
The user confirmed installing and testing this VSIX on 22 November 2026.
The editor profiling pass verified exact JSON Format Document output
through the installed extension on three workload sizes up to 24.8 MB.
[VS Code profile](../../research/2026-11-22-vscode-formatter-profile.md)

The local 0.0.2 validation-only candidate is
`bin/prettiest-local-0.0.2-darwin-arm64.vsix` with SHA-256
`ce993d4f75237166d2754e47c0be5dbf0582bdf2f693af529cea3db6c8b8bff9`.
It installed in an isolated profile and returned byte-exact Format Document
results on 2.3 MB and 24.8 MB workloads. User verification of 0.0.2 is pending.

[Extension setup and build](../../../extensions/vscode/README.md)

[Milestone](README.md) · [Roadmap](../../roadmap.md)
