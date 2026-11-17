# M07-T05: Format Markdown host documents

- Status: proposed; no source approval or parser feasibility evidence.
- Outcome: format Markdown block/inline structure through CLI and LSP, without formatting fenced code.
- Dependencies: shared compiler/runtime preflight, M07-T03 CSS and M07-T04 HTML for declared embedded host constructs; pin dialect and formatter reference first.

## Scope

Define the supported Markdown dialect and behavior for headings, paragraphs, lists, block quotes, tables, links, raw HTML, and fenced blocks. Host formatting owns Markdown structure only; fenced child formatting is M07-T06. Do not infer full CommonMark/GFM compatibility without grammar and behavior evidence. Preserve malformed whole-document policy.

## Manual verification and status

Verify representative block/inline structures, nested lists, raw HTML, fences left untouched, malformed input, and CLI/LSP parity. Record pins, exact cases, checks, and limits before acceptance. No implementation or acceptance evidence exists; tests follow only after acceptance.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
