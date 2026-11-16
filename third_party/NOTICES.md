# Upstream sources

The JSON grammar is derived from tree-sitter/tree-sitter-json v0.24.8, commit ee35a6ebefcef0c5c416c0d1ccec7370cfca5a24. Its sole grammar delta permits positive exponent signs; see grammars/json/provenance.json. Preserve its MIT notice in tree-sitter-json/LICENSE.

Compiler/runtime algorithms are translated from Tree-sitter v0.27.2, commit 3fb7be49145acfb07e33b61ed5689e2b6771b2e9. Upstream runtime and generator crate carry the same MIT notice, retained in tree-sitter/LICENSE. The implementation uses an internal Go table representation rather than the generated C ABI. Module-specific source mappings and scope limitations are recorded in docs/milestones/01-json-cli.

Unicode 16.0.0 Decimal_Number and White_Space data in internal/generate/unicode.go are adapted from rust-lang/regex tag regex-syntax-0.8.11, regex-syntax/src/unicode_tables/general_category.rs and property_bool.rs. This is the regex-syntax version selected by the pinned Tree-sitter Cargo.lock. Explicit Go constants preserve those classes independently of the Go Unicode version. Upstream provides this data under MIT or Apache-2.0; both notices are retained in regex-syntax/.

JSON printing, document layout and display-width algorithms are adapted from Prettier 3.10.1, commit deda65fd47c285b974e2a4397f26a33cfc1746b8. Its MIT notice is retained in prettier/LICENSE. JSON-scoped source mappings are in internal/jsonfmt/print.go and the M01-T03 task; layout/width mappings are in width/README.md.

Display width retains data from emoji-regex 11.0.0, narrow-emojis 0.0.3 and get-east-asian-width 1.7.0 under their MIT notices in width/. Frozen Unicode17.0 Mn/Me ranges derive from Go1.27.1 tables; Go BSD and Unicode notices are retained there. Exact source identities, hashes, generation instructions and the deliberate host-category freeze are documented in width/README.md. These build-time references introduce no runtime JavaScript or network dependency.
