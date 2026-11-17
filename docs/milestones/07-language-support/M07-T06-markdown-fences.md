# M07-T06: Format Markdown fenced code

- Status: proposed; host and child formatter policies are unresolved.
- Outcome: delegate eligible fenced code blocks to already-supported built-in formatters under bounded shared formatting policy.
- Dependencies: M07-T05 and each explicitly supported child formatter; a shared fragment-adapter contract is required before implementation approval.

## Scope

Define label resolution, indentation removal/restoration, source positions, delimiter safety, nesting/depth and work budgets, and which fragments may be passed to child formatters. Unknown and unlabeled fences remain unchanged. A child parse failure conservatively preserves the whole host document under proposed D08; confirm this policy before source approval. Formatting snippets must use an explicit fragment adapter contract: a complete-file parser gate cannot silently be treated as fragment support. Go fenced snippets require their own approved adapter behavior.

Do not introduce partial formatting inside malformed host documents, unbounded recursion, dynamic plugins, or new language aliases without evidence.

## Manual verification and status

Verify known, unknown, and unlabeled fences; nested delimiters, indentation, positions, budgets, child failure, and host malformed-input behavior. Record exact cases and checks before acceptance. No implementation or acceptance evidence exists; tests follow only after acceptance.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
