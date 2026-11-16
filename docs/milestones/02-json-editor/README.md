# M02: Deliver JSON over LSP stdio

Expose the JSON engine to generic LSP clients over stdio, including unsaved documents. A dedicated VS Code extension is not required.

- Priority: P0.
- Proposed order: 3.
- Milestone dependencies: M01.
- Status: B04 implementation and source review complete; user verification/protection pending. User authorized M02 on2026-11-17 and then an unsupervised run through M03/M04/M06; this authorizes source progression without claiming acceptance.
- Completion: all included tasks user accepted, focused protection tests completed, and any deferrals explicitly reconciled.

## Tasks

- [M02-T01: Serve JSON formatting and diagnostics over LSP](M02-T01-lsp-server.md)
- [M02-T03: Share built-in defaults consistently](M02-T03-shared-defaults.md)

M02-T02 retains its ID but moves to [deferred M05](../05-editor-parity/M02-T02-vscode-extension.md). It does not block this milestone.

Apply the [batch gates](../../roadmap.md#ordering-and-gates). Task files own detailed status and evidence.

[Back to roadmap](../../roadmap.md)
