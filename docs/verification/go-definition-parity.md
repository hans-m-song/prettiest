# Go to Definition in the open document

On Darwin arm64 on 3 December 2026, Prettiest and gopls v0.23.0 agreed on all nine target URIs and identifier ranges across three source files, including after an unsaved line insertion. Tests also exercise shadowing, constants, fields, methods, CRLF, Unicode, stale generations and both negotiated LSP result shapes.

| Fixture | Bytes | First F12, ms | Warm F12, ms | Edit and F12, ms | Peak RSS, MiB |
| --- | ---: | ---: | ---: | ---: | ---: |
| syntax/tree.go | 2,907 | 0.42 / 91.77 | 0.042 / 0.073 | 0.48 / 0.56 | 16.5 / 132.0 |
| lsp/textdoc/document.go | 8,123 | 0.78 / 89.17 | 0.039 / 0.075 | 0.45 / 0.75 | 16.5 / 37.9 |
| net/http/server.go | 139,414 | 6.90 / 483.45 | 0.039 / 0.201 | 5.24 / 4.74 | 22.8 / 80.6 |

Each cell gives Prettiest followed by gopls. Measurements are medians over five processes per server, each with 25 warm lookups. Peak RSS covers the direct server process. gopls loads the package for its first lookup. Prettiest uses the open file only and caches one generation of identifier offsets. Package and import loading, syntax recovery during incomplete edits, and resolution across files remain open. Cancellation is checked around the synchronous Go type checker. It can occupy the navigation worker until the current file's check returns.

To repeat with the repository and Go toolchain fixtures, run [the benchmark](../../scripts/benchmark-go-definitions.py) from the checkout.

    python3 scripts/benchmark-go-definitions.py --binary /path/to/prettiest --gopls /path/to/gopls --go-root /path/to/go/toolchain
