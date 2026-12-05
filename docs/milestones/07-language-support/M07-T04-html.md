# M07-T04: Format HTML

- Status: partial native Go candidate for document-level start-tag whitespace. The initial formatter scope does not yet format HTML contents, nested tags, or embedded stylesheets. CLI/LSP integration and user acceptance remain open.
- Outcome: format HTML through the CLI and LSP, including CSS embedded in HTML.
- Dependencies: shared compiler/runtime preflight; pin HTML grammar and formatter references with notices before source approval.

## A · Format the HTML host

Use the built-in GoTreeSitter HTML grammar and scanner with provenance in
[third_party/tree-sitter-html](../../../third_party/tree-sitter-html/README.md).
Start from the pinned Prettier HTML defaults. The initial candidate only adjusts
horizontal whitespace in the document-level opening tag. It leaves all text,
attributes values, comments and descendants byte-for-byte intact. A tag with
comments or unsupported unquoted self-closing values is preserved.

On macOS ARM64, a one-element HTML document's opening tag matched pinned
Prettier 3.10.1 byte for byte using `prettiest format --language html FILE`
and `prettier --parser html FILE`. The text and closing tag remained intact.
A comment in the body remained unchanged while the root opening tag was
formatted. An incomplete tag retained its original bytes and reported the
first parser error. An unquoted URL ending in `/` retained the slash in its
value. The current formatter only visits a single document-level element's
opening tag; nested tags, `<pre>`, `<textarea>`, void-element conventions,
optional tags, and raw-text layout have no printer support yet. Build and vet
pass with `grammar_subset_html` and `grammar_subset_javascript`. No tests were
run.

## B · Format CSS in style elements

Depends on the accepted HTML host and [standalone CSS](M07-T03-css.md) slices.
Delegate recognized stylesheet bodies in `<style>` to the built-in CSS
formatter. Let the host manage indentation, element boundaries, and the final
edit. Establish handling of unknown types and malformed child contents before
allowing changes. Use the same host/child boundary for later embedded languages
where their syntax and error policies fit.

Verify several style elements in one file, nested HTML, declarations and at-rules,
CSS strings and comments near raw-text boundaries, malformed CSS, and repeated
formatting. Compare child output with standalone CSS under equivalent indentation.
Exercise both the explicit CLI and LSP paths on the same static fixtures.

## Follow-ups

Scope CSS `style` attributes separately. They need a declaration-list entry
point and HTML entity and quote handling. Embedded script blocks depend on an
accepted formatter for the identified JavaScript or TypeScript syntax. Consider
other embedded languages once they have a built-in formatter and a clearly
identifiable boundary in the host.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
