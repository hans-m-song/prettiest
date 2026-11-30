# Upstream sources

Go formatting uses the Go 1.27.1 standard library in process. The complete-file
printer configuration, including the numeric-literal normalization bit, follows
that toolchain's `src/cmd/gofmt/gofmt.go` and `src/go/format/format.go`.
The implementation calls `go/format.Node` for rewritten tag literals and on
other toolchain versions. The Go BSD license is retained in width/Go-LICENSE.
Release manifests record the exact build toolchain.

The JSON grammar is derived from tree-sitter/tree-sitter-json v0.24.8, commit ee35a6ebefcef0c5c416c0d1ccec7370cfca5a24. Its sole grammar delta permits positive exponent signs; see grammars/json/provenance.json. Preserve its MIT notice in tree-sitter-json/LICENSE.

Compiler/runtime algorithms are translated from Tree-sitter v0.27.2, commit 3fb7be49145acfb07e33b61ed5689e2b6771b2e9. Upstream runtime and generator crate carry the same MIT notice, retained in tree-sitter/LICENSE. The implementation uses an internal Go table representation rather than the generated C ABI. Module-specific source mappings and scope limitations are recorded in docs/milestones/01-json-cli.

Unicode 16.0.0 Decimal_Number and White_Space data in internal/generate/unicode.go are adapted from rust-lang/regex tag regex-syntax-0.8.11, regex-syntax/src/unicode_tables/general_category.rs and property_bool.rs. This is the regex-syntax version selected by the pinned Tree-sitter Cargo.lock. Explicit Go constants preserve those classes independently of the Go Unicode version. Upstream provides this data under MIT or Apache-2.0; both notices are retained in regex-syntax/.

JSON printing, document layout and display-width algorithms are adapted from Prettier 3.10.1, commit deda65fd47c285b974e2a4397f26a33cfc1746b8. Its MIT notice is retained in prettier/LICENSE. JSON-scoped source mappings are in internal/jsonfmt/print.go and the M01-T03 task; layout/width mappings are in width/README.md.

Display width retains data from emoji-regex 11.0.0, narrow-emojis 0.0.3 and get-east-asian-width 1.7.0 under their MIT notices in width/. Frozen Unicode17.0 Mn/Me ranges derive from Go1.27.1 tables; Go BSD and Unicode notices are retained there. Exact source identities, hashes, generation instructions and the deliberate host-category freeze are documented in width/README.md. These build-time references introduce no runtime JavaScript or network dependency.

The unmodified non-TSX TypeScript grammar and scanner reference inputs for the
in-house compiler come from tree-sitter-typescript v0.23.2, commit
f975a621f4e7f532fe322e13c4f79495e0a7b2e7. The MIT notices for TypeScript and
inherited JavaScript at commit 3a837b6f3658ca3618f2022f8707e29739c91364 are
retained in tree-sitter-typescript/LICENSE and tree-sitter-javascript/LICENSE.
See grammars/typescript/provenance.json and tree-sitter-typescript/README.md.
Extended grammar decoding follows the pinned Tree-sitter Rust frontend.

TypeScript CLI inspection builds in GoTreeSitter v0.57.0 (commit
d8f15566820622a62ab33c035814c76497b695ea) with its standalone TypeScript
grammar and Go scanner. Its MIT notice is in gotreesitter/LICENSE. The
release's grammar lock and third-party notice identify tree-sitter-typescript
commit 75b3874edb2dc714fb1fd77a32013d0f8699989f as the upstream input. The
release applies grammar fixes before packaging the blob with SHA-256
3e0f81584b60292daf0687cd54eefc50146a28a5bf7d3f1cc2c537d683c5c53e.
The MIT notice for that grammar is retained in tree-sitter-typescript/LICENSE.
Packaged builds use GoTreeSitter's grammar subset tags for TypeScript, JavaScript, Go, Swift, Python, CSS, HTML and YAML. The dependency retains shared JavaScript lexer state data from
tree-sitter-javascript commit 58404d8cf191d69f2674a8fd507bd5776f46cb11.
Its MIT notice is retained in tree-sitter-javascript/LICENSE.

The YAML CLI formatter uses GoTreeSitter v0.57.0's standalone YAML grammar
and Go scanner. The grammar lock and scanner source identify the
tree-sitter-grammars/tree-sitter-yaml input commit
a1c4812a73ec5e089de8e441fdea3a921e8d5079. The packaged GoTreeSitter grammar
blob SHA-256 is 9ac37a326be7a4f4297efa6e43ba00317c5959e7b4909c9262043d408f284b30.
Its MIT notice is retained in tree-sitter-yaml/LICENSE. YAML formatting
behavior uses the pinned Prettier YAML formatter as its style reference.

Terraform CLI formatting links unmodified HashiCorp HCL v2.25.0
(`github.com/hashicorp/hcl/v2`, commit 00057cf06d7b38a3f89e6e54d622eee98322b314).
The MPL 2.0 text is in hashicorp-hcl/LICENSE. The corresponding HCL
Source Code Form is available as the [exact Go module source archive](https://proxy.golang.org/github.com/hashicorp/hcl/v2/@v/v2.25.0.zip)
and at the [source commit](https://github.com/hashicorp/hcl/tree/00057cf06d7b38a3f89e6e54d622eee98322b314).
The formatter uses HCL's `hclwrite.ParseConfig` and token writer.

HCL's linked supporting modules and accompanying notices:

| Go module | Version | Retained notice |
| --- | --- | --- |
| `github.com/agext/levenshtein` | v1.2.1 | levenshtein/LICENSE and levenshtein/NOTICE |
| `github.com/apparentlymart/go-textseg/v17` | v17.0.1 | go-textseg/LICENSE |
| `github.com/google/go-cmp` | v0.6.0 | go-cmp/LICENSE |
| `github.com/mitchellh/go-wordwrap` | v1.0.1 | go-wordwrap/LICENSE.md |
| `github.com/zclconf/go-cty` | v1.19.0 | go-cty/LICENSE |
| `golang.org/x/text` | v0.31.0 | x-text/LICENSE and x-text/PATENTS |

Python lint and formatting use GoTreeSitter v0.57.0’s native Go Python parser
and scanner. Its grammar lock identifies tree-sitter-python commit
26855eabccb19c6abf499fbc5b8dc7cc9ab8bc64 as the grammar input. The
upstream MIT notice is retained in tree-sitter-python/LICENSE.

TOML parsing uses github.com/pelletier/go-toml/v2 v2.4.3. See go-toml/LICENSE.
Markdown syntax analysis uses github.com/yuin/goldmark v1.7.16. See goldmark/LICENSE.

Go and Swift inspection use GoTreeSitter v0.57.0 grammar inputs tree-sitter/tree-sitter-go at 2346a3ab1bb3857b48b29d779a1ef9799a248cd7 and alex-pinkus/tree-sitter-swift at 00bbb0a2550f8bc0023a2a4992922d51ae045626. Their notices are in tree-sitter-go/LICENSE and tree-sitter-swift/LICENSE.

CSS formatting uses GoTreeSitter v0.57.0, tree-sitter/tree-sitter-css input dda5cfc5722c429eaba1c910ca32c2c0c5bb1a3f. See tree-sitter-css/LICENSE.
HTML and JSX formatting use GoTreeSitter v0.57.0 with tree-sitter-html at 73a3947324f6efddf9e17c0ea58d454843590cc0 and tree-sitter-javascript at 58404d8cf191d69f2674a8fd507bd5776f46cb11. See tree-sitter-html/LICENSE and tree-sitter-javascript/LICENSE.

Terraform provider release selection uses github.com/apparentlymart/go-versions v1.0.1. See go-versions/LICENSE.
