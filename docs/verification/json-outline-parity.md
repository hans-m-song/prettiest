# JSON document symbols

Prettiest and VS Code 1.149.0's bundled JSON language server received the same open buffers and incremental edit over stdio on Darwin arm64 on 3 December 2026. The comparator ran with Node 24.19.0. The edit renamed the first `"version"` key to `"revision"`. Both servers returned identical canonical symbols before and after the edit on the two fixtures below, including names, kinds, hierarchy, both ranges and scalar details. The comparison normalized omitted empty children and detail fields.

| Hierarchical outline | Symbols | Open and request, ms | Warm request, ms | Edit and request, ms | Peak RSS, MiB |
| --- | ---: | ---: | ---: | ---: | ---: |
| Extension lockfile, Prettiest | 74 | 0.99 | 0.25 | 1.09 | 17.5 |
| Extension lockfile, VS Code | 74 | 1.81 | 0.90 | 2.60 | 62.2 |
| Tree-sitter lockfile, Prettiest | 2,873 | 21.01 | 8.04 | 18.72 | 51.0 |
| Tree-sitter lockfile, VS Code | 2,873 | 13.18 | 7.98 | 11.91 | 87.5 |

Results are medians over five fresh sessions with ten warm requests each. Peak RSS is the direct child high-water mark in a separate measurement process for each session. The small fixture was 3,495 bytes and the medium fixture was 124,947 bytes. The flat legacy response also matched, with 2,765 symbols on the medium fixture. Flat open/edit times on that fixture were 18.22/16.59 ms for Prettiest and 10.34/9.98 ms for VS Code.

The first candidate ran the recovery parser on every uncached request. It took 32.01 ms to open the medium fixture and 27.91 ms after an edit. Using the strict parser on valid snapshots and invoking recovery on incomplete syntax reduced both costs. The final candidate was measured in a separate run using the same fixtures and host.

## Scope and gaps

- On the 437,638-byte npm CLI lockfile Prettiest rejected the projected response at its 4 MiB bound. VS Code returned 11,970 hierarchical or 11,760 flat symbols. These outcomes are functionally different, so a timing ratio would be misleading.
- Both response modes matched on six of seven small differential fixtures. On one truncated nested object, Prettiest returned the completed sibling and omitted the unfinished property. VS Code retained that property's partially parsed structure.
- The implementation covers ordinary JSON documents. VS Code has special behavior for its keybindings documents. The two extensions may both contribute outlines when enabled. [VS Code JSON language service](https://github.com/microsoft/vscode-json-languageservice/blob/main/src/services/jsonDocumentSymbols.ts)
- Test fixtures are in [the formatter corpus](../../internal/format/testdata/json-fixtures/) and [the extension lockfile](../../extensions/vscode/package-lock.json). The native extraction and protocol regression cases are in [the JSON outline tests](../../internal/lsp/json_outline_test.go).

Run the comparison from the repository root with a release-tagged binary and the JSON server supplied by your VS Code installation.

    python3 scripts/benchmark-json-document-symbols.py --prettiest /path/to/prettiest --json-server /path/to/jsonServerMain.js
