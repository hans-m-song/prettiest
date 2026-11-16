# Document layout and display width provenance

B03 implements the document algebra needed by the JSON printer. These are
build-time references and data inputs, not runtime JavaScript dependencies.
The Go binary does not load these files or contact upstream services.

## Source map

Prettier reference commit: `deda65fd47c285b974e2a4397f26a33cfc1746b8`.
Its MIT notice is retained in [../prettier/LICENSE](../prettier/LICENSE).

| Upstream path at the reference commit | Local implementation / retained source |
| --- | --- |
| `src/document/printer/printer.js` | `internal/doc/render.go`: command stack, fits, ordinary groups, indent, lines and fill |
| `src/document/builders/{group,fill,line}.js` | `internal/doc/doc.go`; retained here as `prettier-{group,fill,line}.js` |
| `src/document/utilities/index.js` (`propagateBreaks`) | Immutable postorder break propagation in `internal/doc/render.go`; retained here as `prettier-utilities.js` |
| `src/utilities/get-string-width.js` | `internal/width/width.go`: ASCII shortcut, ordered emoji replacement, controls, marks and East Asian width |

The source links are rooted at
<https://github.com/prettier/prettier/tree/deda65fd47c285b974e2a4397f26a33cfc1746b8>.
Prettier builder blob IDs: line `101eaa1bbc541569f3c873c2256b37708e548992`,
group `95782e07e7c6856b1e7d4f7f2958053bdf2273b0`,
fill `86273fa7e23adca8c60457b83a35a03572d9deaf`,
utilities `bb6ea7f49cf693ff612e61a3f5e55eec7461839a`.

## Width dependencies and notices

| Dependency | Exact source / identity | Retained input and notice |
| --- | --- | --- |
| emoji-regex 11.0.0 | [index.mjs](https://github.com/mathiasbynens/emoji-regex/blob/v11.0.0/index.mjs), Git blob `aff05a4ae4c03217bd07fe92fe0724444e228eba` | `emoji-regex.mjs`, `emoji-regex-LICENSE` (MIT, Mathias Bynens) |
| narrow-emojis 0.0.3 | [index.js](https://github.com/fisker/narrow-emojis/blob/v0.0.3/index.js), Git blob `cb6468d39b96143dc09815030814f660e8123268` | `narrow-emojis.js`, `narrow-emojis-LICENSE` (MIT, fisker Cheung) |
| get-east-asian-width 1.7.0 | [lookup-data.js](https://github.com/sindresorhus/get-east-asian-width/blob/v1.7.0/lookup-data.js), Git blob `c138bcf33d2aca3073a7002f56b10024867386a0` | `east-asian-lookup-data.js`, `east-asian-package.json`, `east-asian-LICENSE` (MIT, Sindre Sorhus) |
| Go 1.27.1 Unicode category tables | [src/unicode/tables.go](https://github.com/golang/go/blob/go1.27.1/src/unicode/tables.go), Git blob `5e89043e66bf773bd230fe6b0bff3c08bbb8d14a` | Frozen Mn/Me ranges in `internal/width/tables_generated.go`; `Go-LICENSE` (BSD), `Unicode-LICENSE` |

The Unicode notice was retrieved from unicode-org/unicodetools `LICENSE`, Git
blob `d7e7973c2fd6f2586a8999a69dc21e39af26be0f`.

Vendored input SHA256 values (LF text):

```
557dcc678161aac912a3a1db1a464b6062f706303b4622689f2d6a1350fb049a  emoji-regex.mjs
5a5c50bd94927dac0ca7bb06c33e0ecd077737dbccb51485ce4ad2b3519876b9  narrow-emojis.js
46be0cad7090de371217389a1c427737a76c92190467a6af82f4adfa5196cee7  east-asian-lookup-data.js
```

## Translation and explicit scope

`internal/doc` supports text, concatenation, ordinary group, indent, fill,
line, softline and hardline. Hardline includes upstream's break-parent effect.
Public constructors copy child slices; rendering stores group breaks,
measurements and fill offsets separately so documents can be reused. Fits
includes the pending command stack and upstream's delayed-space accounting.
Fill uses the upstream content / content-plus-whitespace-plus-next-content fits
decisions. LF and space indentation are the approved JSON subset.

Conditional/expanded groups, alignment, suffixes, cursor markers, arbitrary
physical newlines in text, trim documents and other language primitives are not
exposed. Invalid zero/nil documents, invalid UTF-8, unsupported kinds and guard
failures return errors. Rendering buffers all output and returns an empty result
on error. It adds no final newline; the JSON printer supplies that document.

The emoji pattern is translated to 1471 ordered finite instructions using Go's
`regexp/syntax` parser only during generation. JavaScript UTF-16 code units are
consumed directly from UTF-8 with an explicit surrogate cursor. Ordered
alternatives and greedy optional branches retain leftmost-first matching.
Generation rejects cyclic programs and unsupported instruction types. There is
no runtime regexp engine or general grapheme approximation. Narrow emojis count
as one column only when the entire matched sequence is the single listed code
point; emoji presentation selectors and combined sequences therefore retain the
upstream two-column treatment. The ASCII shortcut intentionally includes DEL,
matching the utility's U+0020..U+007F fast path.

Upstream's `\p{Nonspacing_Mark}` / `\p{Enclosing_Mark}` categories depend on its
JavaScript host Unicode version. B03 deliberately freezes those categories to
Unicode 17.0.0, generated from Go 1.27.1, independently of the exact emoji/East
Asian width dependency data. Mc spacing marks retain their ordinary width;
ambiguous East Asian characters remain narrow. This is an explicit project
choice, not a claim about every supported upstream Node runtime.

Context cancellation and the shared request work budget apply to document
traversal, source validation, width scans, emoji transitions/range searches,
fits probes, whitespace trimming and output copying. Output and retained unique
document text are additionally bounded by the requested output cap, which cannot
exceed 128 MiB. These logical guards are not a process memory guarantee or a
numerical performance claim.

## Regeneration

From the repository root, with Go's Unicode 17.0.0 tables:

```
GOCACHE=/Volumes/Data/cache/prettiest-go-build GOTMPDIR=/Volumes/Data/tmp/prettiest-go CGO_ENABLED=0 go run third_party/width/generate.go
```

This writes `internal/width/tables_generated.go` from the retained inputs and
the installed Go Mn/Me category tables, requiring Unicode 17.0.0 explicitly.
The generated file freezes those categories; later toolchain updates do not
change runtime width behavior. Generation performs no network access.
