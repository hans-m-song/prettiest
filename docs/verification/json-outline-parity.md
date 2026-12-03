# JSON document symbols

On Darwin arm64 on 3 December 2026 the installed Prettiest 0.0.23 VSIX and VS Code 1.149.0's bundled JSON server (Node 24.19.0) returned matching canonical symbols for three lockfiles in both response shapes. The comparison checked every location, range, name, kind, hierarchy and scalar detail before and after an unsaved edit renaming a key. It normalized omitted empty children and detail fields. [Per-fixture hashes, counts and measurements](json-outline-0.0.23.jsonl)

| Fixture and response shape | Symbols | First outline, ms | Warm, ms | Edit and outline, ms | Peak RSS, MiB |
| --- | ---: | ---: | ---: | ---: | ---: |
| extension, 3,495 B, hierarchical | 74 | 1.56 / 2.45 | 0.27 / 1.08 | 1.24 / 2.46 | 17.67 / 62.11 |
| extension, 3,495 B, flat | 74 | 1.00 / 1.94 | 0.20 / 1.03 | 1.22 / 2.30 | 17.55 / 62.30 |
| tree-sitter, 124,947 B, hierarchical | 2,873 | 22.77 / 14.93 | 9.28 / 9.92 | 21.80 / 14.75 | 53.25 / 87.97 |
| tree-sitter, 124,947 B, flat | 2,765 | 20.99 / 11.56 | 6.95 / 6.68 | 19.03 / 11.75 | 53.27 / 86.36 |
| npm, 437,638 B, hierarchical | 11,970 | 95.02 / 57.26 | 40.96 / 41.34 | 84.95 / 49.84 | 174.08 / 126.22 |
| npm, 437,638 B, flat | 11,760 | 82.96 / 41.97 | 31.67 / 28.79 | 74.65 / 37.27 | 163.69 / 133.39 |

Cells give Prettiest followed by VS Code. RSS is the direct server process's peak. The extension and Tree-sitter fixtures used five fresh sessions with ten warm calls each. The npm fixture used three sessions with four warm calls each.

## Resource findings

The initial implementation ran the recovery parser on valid uncached documents. Trying the strict parser first reduced the Tree-sitter hierarchical edited request from 27.91 to 18.92 ms in the development comparison. The first response-size estimate also rejected the entire npm lockfile. The final implementation bounds symbol and string construction, accounts for JSON escaping and shared URIs, and checks the encoded length near the 4 MiB boundary. The flat npm result was 2,766,813 bytes with the benchmark URI and 3,578,253 with a 105-byte file URI. Both fit.

Warm and changed-buffer costs diverge on large inputs. A warm request can reuse the analyzed tree. On an open or changed document the outline can parse its own snapshot while background diagnostics are still processing that generation. This is a candidate for eliminating duplicate parse work. Its contribution to time and RSS has not been isolated. Profile both workers together before changing scheduling. Large JSON remains open for performance qualification.

## Scope

- Six of seven small differential fixtures matched in both shapes. On a truncated nested object, Prettiest omitted an unfinished property that VS Code kept. Special handling for VS Code keybindings documents remains open.
- The extension and built-in JSON language provider can both contribute an outline. The VS Code integration check disabled the built-in provider. [Editor verification](vscode-navigation-0.0.23.md)
- The normal release-tagged Go suite and vet passed. The focused race-instrumented navigation tests passed. The full race-instrumented LSP suite timed out on the pre-existing nested JSON range-format test's five-second frame deadline. The same timeout reproduced on the pre-sprint commit.

Run from the checkout using the installed extension's binary and the JSON server supplied by VS Code.

    python3 scripts/benchmark-json-document-symbols.py --prettiest /path/to/prettiest --json-server /path/to/jsonServerMain.js
