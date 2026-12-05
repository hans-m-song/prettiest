# Terraform comment probe

Scratch evidence for the pinned HashiCorp HCL Go module v2.25.0. The runner
uses `hclsyntax.LexConfig`, `hclwrite.ParseConfig` and `File.WriteTo`; it does
not call Terraform or modify product code.

Run from the repository root:

```sh
go run ./docs/research/evidence/terraform-comment-probe > docs/research/evidence/terraform-comment-probe/tokens.txt
```

The command rewrites `output.tf` and `standalone-output.tf` from the two input
fixtures, and records non-newline lexer tokens with their source ranges in
`tokens.txt`.

## Observed behavior

- `#` and `//` comments, including end-of-line comments, are each one
  `TokenComment`. Single-line comment token bytes include the terminating LF;
  the reported end position is at column 1 of the next line.
- A `/* ... */` block is one `TokenComment`, including its internal newlines
  and delimiters; its token ends immediately after `*/`.
- Blank lines separate comment groups in the source ranges. The lexer exposes
  tokens and positions, not Markdown groups or an extracted comment model.
- `hclwrite.ParseConfig` accepts the comment-only `standalone.tf` fixture.
  `WriteTo` preserves its comment bytes and Markdown indentation in
  `standalone-output.tf`.
- `WriteTo` also preserves the comment and heredoc/string bytes in the main
  fixture. It changes expression spacing to align adjacent assignments; it
  does not reflow comment Markdown.
- Markers inside quoted strings are part of `TokenQuotedLit`. Heredoc content
  is emitted as `TokenStringLit`, including lines beginning with `#`, `//` or
  `/*`; the heredoc opener and terminator have separate token types.

`markdown.md` is the first leading `#` comment block with one `# ` prefix
removed from each line. Its nested list and fenced-code indentation are kept
as they appeared in `input.tf`; this is a fixture normalization, not a
Markdown parser result.

This only demonstrates these valid fixtures with HCL v2.25.0. It does not
establish behavior for malformed input or every possible comment placement.
