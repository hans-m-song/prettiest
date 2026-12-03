# Packaged VS Code navigation

The macOS ARM64 extension was exercised in VS Code 1.149.0 using a fresh user profile and extensions directory. The test disabled the built-in JSON language extension. The Go and JSON documents were untitled and contained unsaved text.

| VS Code command | Observed |
| --- | --- |
| Go to Symbol in Editor, Go | Returned `chosen`, `value` and `next` |
| Go to Definition on the use of `chosen` | Returned the constant declaration in the same untitled document |
| Find All References on `chosen` | Returned the declaration and both uses |
| Go to Symbol in Editor, JSON | Returned `outer` with child `child` |

The [editor-host smoke test](../../scripts/verify-vscode-navigation.cjs) uses VS Code's command API. To repeat, install the packaged VSIX into a temporary extensions directory, create an empty user-data directory and create a test-driver extension directory with a minimal VS Code extension manifest. Pass that driver to `--extensionDevelopmentPath` and the script's absolute path to `--extensionTestsPath`. Supply the same `--extensions-dir` and `--user-data-dir` during installation and verification, and pass `--disable-extension vscode.json-language-features` during verification. This check covers desktop macOS ARM64. The M08 Go and JSON selectors cover local and untitled buffers. Remote SSH coverage remains open.
