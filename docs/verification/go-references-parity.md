# Go Find References in the open document

Prettiest and gopls v0.23.0 returned the same 52 locations for nine function-local symbols across three Go 1.27.1 fixtures. The sets matched again after an unsaved edit. Unit and stdio cases cover nested scopes, the LSP `includeDeclaration` option, Unicode, cancellation, edits and sibling-file boundaries. The reported set covers the open document. Uses in other files remain outside this slice.

| Fixture | First request, ms | Warm, ms | Edit and request, ms | Peak RSS, MiB |
| --- | ---: | ---: | ---: | ---: |
| syntax/tree.go, 2,907 bytes | 0.46 / 100.95 | 0.047 / 0.096 | 0.57 / 0.59 | 16.5 / 37.2 |
| textdoc/document.go, 8,123 bytes | 1.25 / 121.56 | 0.063 / 0.129 | 0.61 / 0.86 | 16.5 / 38.1 |
| net/http/server.go, 139,414 bytes | 7.57 / 524.34 | 0.055 / 0.223 | 6.13 / 5.43 | 22.3 / 88.8 |

Cells give Prettiest followed by gopls. Measurements on Darwin arm64 on 3 December 2026 used five processes per server with 25 warm requests per process. The gopls first request includes loading the package. Memory is the direct server's peak RSS. Prettiest scans its generation-cached definition table and retains no second index. It caps each result at 4,096 locations, 4 MiB of estimated serialized content and 16 MiB of cumulative UTF-16 position scanning.

Run the comparison from this checkout.

    python3 scripts/benchmark-go-definitions.py --operation references --binary /path/to/prettiest --gopls /path/to/gopls --go-root /path/to/go/toolchain
