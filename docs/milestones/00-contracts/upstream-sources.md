# M00 source pins and provenance

Status: reference set accepted as part of M00 on 2026-11-16. Retrieved on 2026-11-16 through the GitHub connector. No source was vendored into this project, and no upstream program was built or executed during M00.

## Immutable references

| Role | Repository / version | Commit | Selection |
| --- | --- | --- | --- |
| Grammar compiler and parser runtime | tree-sitter/tree-sitter v0.27.2 | `3fb7be49145acfb07e33b61ed5689e2b6771b2e9` | Stable release published 2026-11-07; primary translation reference |
| JSON grammar | tree-sitter/tree-sitter-json v0.24.8 | `ee35a6ebefcef0c5c416c0d1ccec7370cfca5a24` | Released grammar input; local positive-exponent correction required |
| TypeScript grammar and scanner | tree-sitter/tree-sitter-typescript v0.23.2 | `f975a621f4e7f532fe322e13c4f79495e0a7b2e7` | Released non-TSX grammar target |
| Inherited grammar provenance | tree-sitter/tree-sitter-javascript v0.23.1 | `3a837b6f3658ca3618f2022f8707e29739c91364` | Transitive source/notice reference from TypeScript's locked grammar dependency; expanded JSON does not need it at runtime |
| Formatting defaults and printing reference | prettier/prettier 3.10.1 | `deda65fd47c285b974e2a4397f26a33cfc1746b8` | Stable release published 2026-11-12 |
| Deferred editor workflow reference | prettier/prettier-vscode 12.4.0 | `b3d5ea136fadf5a4cac835df074dc12fcb398b0c` | Observed repository head; only the later integration reference |

The M00 pins identify the inspected reference set. The in-house compiler
consumes grammar JSON and generates Go tables. Later CLI backends have
their own pins and test evidence in the task records below.

| Later scoped backend | Source pin | Task |
| --- | --- | --- |
| TypeScript CLI inspection | GoTreeSitter v0.57.0, commit `d8f15566820622a62ab33c035814c76497b695ea` | [M03-T02](../03-typescript/M03-T02-scanner-and-recovery.md) |
| Plain YAML CLI formatting | GoTreeSitter v0.57.0 with tree-sitter-yaml input `a1c4812a73ec5e089de8e441fdea3a921e8d5079`; Prettier 3.10.1 style reference | [M07-T07](../07-language-support/M07-T07-yaml.md) |
| Terraform CLI formatting | HCL Go module v2.25.0, commit `00057cf06d7b38a3f89e6e54d622eee98322b314`; Terraform 1.15.8 comparison | [M07-T12](../07-language-support/M07-T12-terraform.md) |

Release metadata and tag dereferencing:

- [Tree-sitter release](https://github.com/tree-sitter/tree-sitter/releases/tag/v0.27.2) and [tag reference](https://api.github.com/repos/tree-sitter/tree-sitter/git/ref/tags/v0.27.2).
- [JSON tag reference](https://api.github.com/repos/tree-sitter/tree-sitter-json/git/ref/tags/v0.24.8).
- [TypeScript tag reference](https://api.github.com/repos/tree-sitter/tree-sitter-typescript/git/ref/tags/v0.23.2).
- [Prettier release](https://github.com/prettier/prettier/releases/tag/3.10.1) and [tag reference](https://api.github.com/repos/prettier/prettier/git/ref/tags/3.10.1).
- [VS Code reference commit](https://github.com/prettier/prettier-vscode/commit/b3d5ea136fadf5a4cac835df074dc12fcb398b0c).

## Product-contract evidence

| Source | Inspected fact / relevance |
| --- | --- |
| [JSON grammar.js](https://github.com/tree-sitter/tree-sitter-json/blob/ee35a6ebefcef0c5c416c0d1ccec7370cfca5a24/grammar.js) | The root repeats values, comments are extras, numbers/strings are more permissive than the proposed standards-validity contract. Exponent sign permits minus but omits plus in this pin. |
| [JSON grammar.json](https://github.com/tree-sitter/tree-sitter-json/blob/ee35a6ebefcef0c5c416c0d1ccec7370cfca5a24/src/grammar.json) | Build-input reference; no external scanner symbols are declared. |
| [Prettier core options](https://github.com/prettier/prettier/blob/deda65fd47c285b974e2a4397f26a33cfc1746b8/src/main/core-options.evaluate.js) | Default width 80, indentation width 2, spaces, LF. |
| [Prettier common options](https://github.com/prettier/prettier/blob/deda65fd47c285b974e2a4397f26a33cfc1746b8/src/common/common-options.evaluate.js) | Default object wrapping preserves the opening-brace newline hint; bracket spacing is enabled. |
| [Prettier JSON language selection](https://github.com/prettier/prettier/blob/deda65fd47c285b974e2a4397f26a33cfc1746b8/src/language-json/languages.evaluate.js) and [printers](https://github.com/prettier/prettier/blob/deda65fd47c285b974e2a4397f26a33cfc1746b8/src/language-json/printers.js) | Ordinary json uses the ESTree printing path; json-stringify is a separate printer and is automatically selected for some filenames. Our first mode explicitly follows json instead of copying those filename heuristics. |
| [Object printer](https://github.com/prettier/prettier/blob/deda65fd47c285b974e2a4397f26a33cfc1746b8/src/language-js/print/object.js) and [array printer](https://github.com/prettier/prettier/blob/deda65fd47c285b974e2a4397f26a33cfc1746b8/src/language-js/print/array.js) | Reference grouping, break hints and numeric-array filling; a generic “every collection is flat or one item per line” printer is not automatically Prettier-equivalent. |
| [Literal printer](https://github.com/prettier/prettier/blob/deda65fd47c285b974e2a4397f26a33cfc1746b8/src/language-js/print/literal.js), [number utility](https://github.com/prettier/prettier/blob/deda65fd47c285b974e2a4397f26a33cfc1746b8/src/utilities/print-number.js), [string utility](https://github.com/prettier/prettier/blob/deda65fd47c285b974e2a4397f26a33cfc1746b8/src/utilities/print-string.js) | Normalization operates on original literal spellings; valid double-quoted strings can retain their raw content. Translate behavior, not JavaScript regex syntax directly into Go regex calls. |
| [Width utility](https://github.com/prettier/prettier/blob/deda65fd47c285b974e2a4397f26a33cfc1746b8/src/utilities/get-string-width.js) and [package dependencies](https://github.com/prettier/prettier/blob/deda65fd47c285b974e2a4397f26a33cfc1746b8/package.json) | Display width uses combining-mark/fullwidth/emoji handling. Dependency pins include emoji-regex 11.0.0, get-east-asian-width 1.7.0 and narrow-emojis 0.0.3. These are behavior/data provenance references, not runtime JavaScript dependencies. |
| [TypeScript package](https://github.com/tree-sitter/tree-sitter-typescript/blob/f975a621f4e7f532fe322e13c4f79495e0a7b2e7/package.json) | grammar.js authoring depends on tree-sitter-javascript ^0.23.1 and development CLI ^0.24.4. Expanded grammar.json avoids executing that JavaScript dependency but its provenance still matters. |
| [VS Code package manifest](https://github.com/prettier/prettier-vscode/blob/b3d5ea136fadf5a4cac835df074dc12fcb398b0c/package.json) | Editor workflow reference is version 12.4.0; it bundles a different Prettier version, so it is not the formatting baseline. |

## Standards references

- [RFC 8259](https://www.rfc-editor.org/rfc/rfc8259.html): proposed JSON validity contract, including the single-value rule and lexical constraints.
- [LSP 3.17 specification](https://microsoft.github.io/language-server-protocol/specifications/lsp/3.17/specification/): proposed protocol baseline; our byte positions and protocol character positions remain separate.
- [Tree-sitter error metadata](https://tree-sitter.github.io/tree-sitter/using-parsers/queries/1-syntax.html): ERROR and zero-width MISSING nodes describe parser recovery, not edits to source.

## Attribution and upgrade policy

Before translating substantial source, record each source path, commit, original license/notice and local destination in a provenance manifest. Preserve required notices for code/data actually copied or derived, including shared grammar/scanner dependencies. Do not treat the upstream repositories' top-level license labels as a complete transitive inventory.

The inspected Prettier license is MIT with its copyright notice: [pinned license](https://github.com/prettier/prettier/blob/deda65fd47c285b974e2a4397f26a33cfc1746b8/LICENSE). Parser/compiler and grammar notices are mapped in [parser design](parser-design.md). Distribution notice files belong to the implementation/release batch; M00 does not import code.

The generator crate has its own [MIT license file](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/crates/generate/LICENSE). Inherited JavaScript grammar provenance includes its [pinned MIT notice](https://github.com/tree-sitter/tree-sitter-javascript/blob/3a837b6f3658ca3618f2022f8707e29739c91364/LICENSE) and [TypeScript's lockfile entry](https://github.com/tree-sitter/tree-sitter-typescript/blob/f975a621f4e7f532fe322e13c4f79495e0a7b2e7/package-lock.json#L1402-L1418). Inspect file-specific and transitive notices before copying implementation/data; an MIT label does not waive notice preservation.

Source updates are explicit changes: revise the pin and compatibility report, explain grammar/behavior deltas, obtain acceptance if visible behavior changes, and run the permitted focused protection checks at the correct phase. There is no automatic latest-version fetch in generation, application startup or formatting.
