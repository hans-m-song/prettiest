# M07-T05: Format Markdown host documents

- Status: implemented candidate awaiting user verification.
- Outcome: format a conservative Markdown host slice in the CLI and LSP.
- Dependencies: Goldmark v1.7.16, GFM parser extensions, and the built-in JSON formatter.

## Implemented scope

The candidate formats whitespace on top-level ATX headings and closed top-level fenced blocks labeled `json`. It preserves paragraph text and wrapping, raw HTML, front matter, block quotes, indented code, nested fences, unknown fences, unclosed fences, and malformed JSON fences. JSON output is indented for the fence and uses the host document newline convention. The formatter lengthens a fence delimiter if formatted content could close it early. It preserves optional closing hashes on ATX headings, while Prettier removes them.

This is a source-preserving host slice, not a Markdown pretty printer. It does not reflow prose or rewrite links, lists, tables, inline markup, or raw HTML. Goldmark parses GFM constructs so recognized top-level blocks can be selected safely; unsupported blocks remain byte-for-byte intact.

## Scope

Use a source-aware CommonMark parser with GFM extensions. Evaluate Goldmark
first for document-wide reference resolution and compare it with GoTreeSitter's
separate block and inline grammars on source-span fidelity. Select one parser.
Build the Markdown printer over the existing layout engine with the pinned
Prettier Markdown defaults, including preserved prose wrapping. Start with
headings, paragraphs, quotes, lists and standard links. Preserve GFM constructs
whose printers are pending as opaque blocks when their source spans and container
indentation are reliable. If the formatter cannot safely preserve a region,
return the original file with a diagnostic. Leave front matter and raw HTML
opaque. Preflight semantic render equivalence for hard line breaks, list
tightness, reference definitions and inline escaping. Child formatting is T06.

## Manual verification and status

The CLI was exercised with top-level ATX headings, valid and invalid JSON fences, unknown and unclosed fences, tilde fences, quoted and indented examples, front matter, and CRLF input. A second formatting pass produced byte-identical output. Build, vet, and diff checks passed. Automated tests and user acceptance are pending.

`prettiest format README.md` selects this formatter. Use `prettiest format --language markdown FILE.md` to select it explicitly. Markdown LSP formatting uses the same host path. JSON range formatting remains JSON-only.

[Prettier options](https://prettier.io/docs/options) · [GFM syntax and parsing strategy](https://github.github.com/gfm/) · [Goldmark parser](https://github.com/yuin/goldmark)

[Milestone](README.md) · [Roadmap](../../roadmap.md)
