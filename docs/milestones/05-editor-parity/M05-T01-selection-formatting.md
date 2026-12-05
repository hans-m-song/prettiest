# M05-T01: Format selected syntax safely

- Status: JSON selection and bounded large-object range formatting accepted under M06-T04. A TypeScript candidate now expands the request to intersected, supported scalar declarations. Broader TypeScript selection behavior and user acceptance remain open.
- Priority: P2.
- Dependencies: M03-T03, M02-T02; also subject to the milestone gates.
- Implementation approval: pending.
- User acceptance: pending.
- Automated tests: the user authorized the scoped upstream comparison suite on 29 November 2026.

## Outcome

Format Selection works for JSON and supported TypeScript syntax.

## Scope

Add LSP range formatting with syntax-aware expansion and documented edit scope. Work on the full document context rather than parsing an arbitrary substring as a standalone program. Formatting on save for modified ranges depends on client support.

## User verification

User selects partial expressions, object members, nested blocks, and comment-adjacent regions. Necessary expansion is predictable; surrounding content and cursor/selection behavior remain usable.

## Evidence and completion

See [JSON range evidence](../../verification/json-lsp-range.md) for the accepted JSON slice.

## TypeScript candidate

The LSP range path parses the complete document with the shared strict TypeScript parser. It returns no edit if parsing reports recovery nodes, if the range is empty or too large, or if the selection does not intersect a supported declaration. For the current formatter slice, a supported unit is one variable declarator with an optional type annotation and a scalar literal initializer. The edit replaces only the selected declarator span and applies the same whitespace rules as full-document formatting. UTF-16 positions are converted through the existing document mapper. Other new language IDs remain excluded from range formatting.

Manual stdio verification used `bin/features-2026-11-29/prettiest lsp` with a same-line astral Unicode character before the selected `const value:number=1;` declarator and an adjacent unselected declaration. Selecting the line through the semicolon returned one edit at UTF-16 characters 26–40 with replacement `value: number = 1`; the Unicode position and adjacent declaration were preserved. Initialize advertised UTF-16 positions and range formatting. Separate range requests for CSS and malformed TypeScript returned empty edit lists. Build and vet passed for `internal/format` and `internal/lsp`. Broader selection shapes and user acceptance remain pending. Focused automated tests follow acceptance.

Before requesting acceptance, record exact manual commands/editor steps, expected results, the identifiable source snapshot, build/static-check evidence, and known limitations here. After explicit batch acceptance, add and run focused unit and functional tests for meaningful accepted behavior and failure cases; record results here.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
