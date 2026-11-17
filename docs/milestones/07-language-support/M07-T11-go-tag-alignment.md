# M07-T11: Align Go struct-tag entries

- Status: implemented candidate on 2026-11-17; user acceptance and protection tests pending.
- Priority: P1, directly after the Go formatting candidate.
- Depends on: M07-T01's existing Go formatting entry point.
- Outcome: CLI and LSP line up the entries inside conventional struct tags,
  while keeping standard Go printing for the surrounding file.

## Approved approach

The user approved an AST transformation before printing: collect struct field
groups during the existing guarded AST traversal, calculate column widths,
update private tag literals, then pass the AST to the standard Go formatter.
No additional parse, whole-file output rewrite, printer fork, configuration,
subprocess or public interface is introduced.

Within adjacent fields sharing the same ordered, unique tag keys, align each
entry's start using ASCII spaces between entries. Preserve key order and exact
quoted value spellings/escapes; add no trailing padding. Blank lines, standalone
comments, tagless fields and incompatible layouts separate groups.

The first slice handles printable-ASCII, single-line raw backtick tags on
single-name fields with simple types that the Go printer renders horizontally.
Eligibility follows AST shape, not whether the original declaration already
fits on one line: otherwise gofmt's expansion/collapse could make the second
formatting pass behave differently. Distinct same-line fields can align after
native printing. Multi-name fields and block-capable types (including function,
struct and interface types) break groups. Interpreted string tags, malformed or
duplicate keys, and non-ASCII/multiline tags remain untouched and break groups.
Nested struct declarations are considered independently. Multi-argument generic
types, binary-expression array lengths and selectors with native-preserved line
breaks are conservatively excluded. One same-line trailing comment is supported;
standalone or more complicated comment gaps separate groups. Nonempty printable
ASCII keys follow the conventional tag grammar, including punctuation and digit
prefixes; adjacent entries without an existing space can be aligned.
Do not introduce padding inside values or invent missing entries.

Bound aggregate rebuilt tag bytes at 128 MiB before allocating, respect context cancellation, and
retain the existing source/AST/output guards and whole-invalid-file policy.
Output must be deterministic and unchanged by a second formatting pass.

This is an intentional difference from canonical gofmt. Standard
[StructTag lookup](https://pkg.go.dev/reflect#StructTag) treats conventional
space-separated entries as key/value pairs, but the raw tag string changes.
Tags also participate in Go [struct type identity](https://go.dev/ref/spec#Type_identity);
this is a requested style transformation, not a claim of universal semantic
equivalence for every consumer of literal tags.

## Verification

Use the user's Config/LogLevel/Directory example through CLI and an unsaved LSP
buffer. Check aligned entry columns, unchanged values/escapes and stable second
formatting. Check blank/comment/group boundaries, ineligible tags, nested structs,
and malformed Go preserving the entire input. Record source identity and manual
observations before requesting acceptance.

During implementation use build, vet, gofmt, source review and controlled manual
walkthroughs only. Do not add/change/run automated tests until the batch is
accepted. Performance overhead remains unmeasured; no numerical speed claim.

## Candidate evidence — 2026-11-17

- Baseline: `e774e1f`. Production changes are limited to `internal/format/go.go`
  and new `go_tags.go`; existing JSON generated table SHA remains
  `e328ffbe3497262a4161589df39bcd0922df803abaef48b8988fe9efe53eec1d`.
- Independent source/doc review closed eligibility, conventional key grammar,
  multiline type and physical comment-endpoint findings. No remaining
  substantiated defects were reported in the scoped slice.
- Whole-module Go 1.27.1 build/vet, gofmt and whitespace checks passed. No test
  files changed and no automated tests ran for this source batch.
- Controlled CLI walkthrough: Config/LogLevel/Directory with four tag keys and
  a trailing comment aligned as requested; check exited 1 before writing and
  0 afterwards. A second formatting pass compared byte-identically.
- Additional manual examples retained blank/standalone-comment boundaries,
  incompatible and duplicate keys, interpreted and non-ASCII tags; nested tags
  kept escaped quoted values. Inline structs, punctuation/digit-leading keys,
  initially concatenated entries, grouped imports and excluded multiline type
  shapes produced stable second-pass output.
- A same-line comment with an embedded CR was formatted and compared stable
  on the second pass. Original-source comment endpoints are used because Go's
  scanner normalizes the AST comment text.
- Malformed Go with a `//line` directive still returned physical row 2, bytes
  53:54, exit 2 and unchanged file bytes.
- Unsaved-buffer LSP walkthrough returned the guide's aligned whole-document
  edit; shutdown returned `null` and process exit 0.
- Preview binary SHA-256:
  `a0722b900d3817fbca74a2822576dbc6adc7badcf9008b4c1f48adabbc9d423d`.
- [Verification guide](../../verification/go-tags-2026-11-17.md). Candidate
  acceptance and broad corpus/performance verification remain pending.

## Preserved artifact

- Production source: `54528135ae9490e0e1b95a7a09bd68fdcf39e7ed`.
- Clean package checkpoint: `38c4c3b1b4517df23b31854841c16d5a9712061f`.
- Package: `dist/go-tags-2026-11-17/prettiest-darwin-arm64/`.
- Binary SHA-256: `a0722b900d3817fbca74a2822576dbc6adc7badcf9008b4c1f48adabbc9d423d`.
- Archive SHA-256: `7f16f7747c4cb7eb2b93b8a248d9f44c2af0aad95e748b94c27ddc87cddbcd46`.
- 106-file manifest source SHA-256:
  `f935db87080516938ffbe9e425a9adbb2584fbe2f746f1d7bc56d851f601477b`.
- Package binary compares byte-identically with the preview used for the manual
  CLI/LSP observations above. Root checksums passed; independent static review
  confirmed source/toolchain/guide/helper, all 20 outer and 18 payload hashes,
  and archive paths/bytes. No material mismatch was found.
- Accepted overnight and earlier Go packages are preserved with their original
  binary hashes. This enhanced Go artifact still awaits user acceptance.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
