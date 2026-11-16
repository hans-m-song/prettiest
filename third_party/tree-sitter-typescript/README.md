# TypeScript reference inputs

These files are copied without modification from tree-sitter-typescript v0.23.2,
commit `f975a621f4e7f532fe322e13c4f79495e0a7b2e7`:

- `typescript/src/scanner.c`: language wrapper.
- `common/scanner.h`: shared scanner and ordered `TokenType` enum.
- `typescript/src/tree_sitter/parser.h`: scanner's generated C interface header.
- `LICENSE`: MIT, Copyright (c) 2017 Max Brunsfeld.

They are reference inputs for a later Go scanner port; they are not compiled or
linked. The parser interface header does not import generated parser tables or
establish C ABI compatibility. The exact non-TSX grammar is in
`../../grammars/typescript/grammar.json`; source/blob/digest and scanner ID mapping
are in `../../grammars/typescript/provenance.json`.

Inherited JavaScript grammar provenance is tree-sitter-javascript v0.23.1, commit
`3a837b6f3658ca3618f2022f8707e29739c91364`; its MIT notice is retained in
`../tree-sitter-javascript/LICENSE`. No JavaScript runtime is required to consume
the expanded JSON. The decoder/compiler reference remains Tree-sitter v0.27.2,
not the older CLI that generated these package artifacts.
