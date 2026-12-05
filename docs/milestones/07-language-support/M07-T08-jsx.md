# M07-T08: Format JavaScript with JSX

- Status: partial native Go candidate for JSX opening-tag attribute whitespace. It reuses GoTreeSitter's JavaScript grammar with JSX. General JavaScript printing and user acceptance remain open.
- Outcome: format a declared JavaScript-with-JSX syntax subset through CLI and LSP.
- Dependencies: shared compiler/runtime preflight and supported JavaScript syntax/printer; pin JSX grammar and formatter references with notices first.

## Scope

The initial formatter slice normalizes horizontal spacing between JSX attributes and around attribute equals signs. It preserves quoted values, JSX expression contents, tag text, and all surrounding JavaScript source. Multiline opening tags with line breaks between attributes are preserved. This work does not imply complete JavaScript support, TypeScript support, TSX, or `.tsx` selection. The formatter uses the existing GoTreeSitter JavaScript grammar and scanner, with upstream JavaScript license retained in `third_party/tree-sitter-javascript/LICENSE`.

Keep fixed built-in policy, no plugins/config discovery, and whole-document preservation for malformed input.

## Manual verification and status

On macOS ARM64, a JSX self-closing tag with quoted and expression values
matched pinned Prettier 3.10.1 byte for byte using
`prettiest format --language javascriptreact FILE` and
`prettier --parser babel FILE`. A string and template literal containing
tag-like text remained unchanged. A JSX expression comment was preserved while
spacing around its attribute was normalized. An unclosed element retained its
original bytes and produced a parser diagnostic. Multiline opening tags remain
unchanged when their attributes span lines. General JavaScript spacing,
expression formatting, quote normalization, fragments, and complete syntax
coverage remain unsupported. Build and vet pass with
`grammar_subset_javascript`. No tests were run.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
