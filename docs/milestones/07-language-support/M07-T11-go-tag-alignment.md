# M07-T11: Align Go struct-tag entries

- Status: complete for the scoped positional columns and boundary cleanup;
  accepted and protected on 2026-11-17.
  R2 removed final separator spaces but skipped tags before their first entry.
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

Within adjacent eligible fields, align entries by ordinal position, regardless
of key names or key order: first entry with first, second with second, and so on.
Each column width measures the complete `key:"quoted value"` spelling. Preserve
each row's key order and exact quoted values/escapes; never reorder keys. Rows
may contain different numbers of entries; do not invent entries or pad after a
row's last entry. Remove existing separator spaces before the first entry and
after the last entry, including on standalone eligible rows. Standalone rows
otherwise retain their internal gaps; quoted-value spaces remain exact.
Empty/whitespace-only tags remain ineligible; do not erase arbitrary literals.
Repeated keys are permitted because alignment does not
interpret them. Blank lines, standalone comments, tagless fields and
incompatible layouts separate groups.

The first slice handles printable-ASCII, single-line raw backtick tags on
single-name fields with simple types that the Go printer renders horizontally.
Eligibility follows AST shape, not whether the original declaration already
fits on one line: otherwise gofmt's expansion/collapse could make the second
formatting pass behave differently. Distinct same-line fields can align after
native printing. Multi-name fields and block-capable types (including function,
struct and interface types) break groups. Interpreted string tags, malformed
tags, and non-ASCII/multiline tags remain untouched and break groups.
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

Use the user's mixed-key-order Config/LogLevel/Directory screenshot through CLI
and an unsaved LSP buffer. Check aligned entry positions, differing key lengths,
ragged entry counts, repeated keys, unchanged order/values/escapes and stable
second formatting. Retain blank/comment/group boundaries, ineligible-tag/nested
behavior and whole-invalid-file preservation. Record source identity and manual
observations before requesting acceptance.

During implementation use build, vet, gofmt, source review and controlled manual
walkthroughs only. Do not add/change/run automated tests until the batch is
accepted. Performance overhead remains unmeasured; no numerical speed claim.

## Original candidate evidence — 2026-11-17 (superseded restriction)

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

## Original preserved artifact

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

## R1 diagnosis and authorized correction

The user reported the CLI migration package writing `unchanged` for their Go
file. A local recreation of the visible fields reproduced that result twice
against the shipped executable. A manual diff against the requested column
layout remained nonempty. The middle row orders `default` before `env`; the
old key-sequence grouping split all three rows into singletons. Its width
calculation also assumed identical key lengths.

The user clarified: "It should align regardless of what the tag key is. It
should just align them into columns." R1 removes key-sequence/uniqueness
restrictions and measures complete entry widths by position. No reordering,
added parsing/output pass, unrelated eligibility expansion or CLI changes.
Existing resource/cancellation guards remain. Automated tests are deferred
until the corrected batch is accepted, per the user's gates.

Current [positional-column verification guide](../../verification/go-tag-columns-2026-11-17.md).

### R1 verification evidence

- Baseline `3cef94e`; production changes only `internal/format/go_tags.go`.
  Source SHA-256: `cd4c9629cc3352c5b8dfa4ca1f2923496326cd50fdaff0e782cd126b4c207bfb`.
- Removed key signatures/duplicate rejection; grouping is positional and widths
  include complete raw entries. Ragged rows use their own final-entry index.
- Whole-module Go 1.27.1 build/vet, gofmt and whitespace checks passed.
  Independent source review found no substantiated defects. No tests changed
  or ran; acceptance and focused regression protection remain pending.
- Manual screenshot recreation: the old shipped binary reported unchanged twice
  and failed the desired-layout diff. Corrected output exactly matched the
  manually specified expected columns with entry order preserved. Read-only
  formatting returned 1; write returned 0 and reported formatted; a second write
  reported unchanged and a second output byte comparison matched.
- Manual different-length-key, shorter-row, repeated-key and escaped-value
  examples aligned and produced stable second-pass bytes. No trailing padding
  appeared after shorter rows. Blank/comment boundaries, interpreted/non-ASCII
  tag preservation and malformed-Go write preservation were observed.
- Unsaved LSP buffer with differing key names and a one-entry row returned an
  aligned whole-document edit; applying it and formatting again returned `[]`.
  Shutdown returned null and process exit 0.
- Preview binary SHA-256:
  `444b81b8a25dd2d03fc8ab7e0957e15bd12b538d45163ed1f4574fd5acf226bc`.
  Exact performance/resource-limit behavior and broad corpus acceptance were
  not measured by these source/manual checks.

### R1 preserved artifact

- Clean source/package checkpoint: `b40b117e5da1ff14d04e9f214c19c29979b89bcb`.
- Package: `dist/go-tag-columns-2026-11-17/prettiest-darwin-arm64/`.
- Binary SHA-256: `444b81b8a25dd2d03fc8ab7e0957e15bd12b538d45163ed1f4574fd5acf226bc`.
- Archive SHA-256: `6d28b9ee3b3f35300933693c12e6a1da302f82a9d23b7c34dc3a022f9cad031a`.
- 106-file source digest: `56a7af5332887eda0bfd77d73c478763eea3a2a08db548453ab3072802eb1726`.
- Root checksums passed and the packaged executable is byte-identical to the
  manually exercised preview. The old CLI migration package remains unchanged
  with its earlier key-matching behavior; use the new path to verify this fix.
- Independent static artifact review confirmed all 106 source files/aggregate,
  guide/helper identity, Go 1.27.1 darwin/arm64 CGO0 metadata, complete 20 outer
  and 18 payload checksums, and 19 safe matching archive files. No mismatches.

[Milestone](README.md) · [Roadmap](../../roadmap.md)

## R2 diagnosis and correction

The user reports a visible trailing gap after Directory's last tag entry.
A local recreation confirmed the shipped R1 build reports unchanged and retains
the gap before the closing backtick. The tag parser rejected terminal separator
spaces, so that row was excluded rather than cleaned. This is different from
spaces within a quoted value and from whitespace after the closing backtick.

R2 accepts a final run of ASCII separator spaces and excludes it when rebuilding.
Singleton rows participate in the same preflight cleanup while preserving their
original internal gaps, including zero gaps. Multi-row positional alignment,
eligibility boundaries, cached source positions and resource/cancellation guards
remain intact. Production fix: `internal/format/go_tags.go` only. Package default
changes to bin per D20; no automated tests until acceptance.

Current [R2 verification guide](../../verification/go-tag-whitespace-2026-11-17.md).

### R2 evidence

- Baseline `dd6eaa3`; production fix only in `internal/format/go_tags.go`.
  SHA-256: `2b3bb2dafcc6e6036e61239fdceb743eca9f5e187b19f69745a2078ce3818625`.
- Whole-module Go 1.27.1 build/vet, gofmt and whitespace checks passed.
  Independent source review found no substantiated defects. No automated tests
  or test-file changes; user acceptance and regression protection pending.
- Manual screenshot recreation: old R1 executable retained the final separator
  run and reported unchanged. Corrected stdout matched the manual expected file
  exactly with exit 1; explicit write returned 0/formatted, second write returned
  0/unchanged, and repeated output compared byte-identically.
- Standalone multi-entry and zero-gap examples removed only terminal separator
  spaces, retaining two spaces inside `"keep  "`, three internal separator spaces
  in the first example, and concatenated entries in the second. Exact expected
  diffs and second-pass byte comparisons matched.
- Unsaved LSP singleton returned an edit with no terminal separator gap while
  keeping quoted/internal spaces; applying it and reformatting returned `[]`.
  Shutdown returned null and process exit 0.
- Preview `bin/prettiest-r2-candidate` SHA-256:
  `4656ae184620b9106ba74f347c0e17a09a1a1c3d3bc8c617fc62f2d35e244242`.
- D20 changes the packager's default output to bin. Python AST/help/static review
  passed. Verified package and promoted `bin/prettiest` identities follow here;
  no candidate is labeled user-accepted merely by promotion.

### R2 verified build

- Clean source/package checkpoint: `3e5b364b064b93c0801c093b748cef688023fa5d`.
  Build checkout: `/Volumes/Data/tmp/prettiest-r2-delivery-3e5b364` (clean).
- Current verified candidate: `bin/prettiest`.
  Package/manifest/checksums: `bin/prettiest-darwin-arm64/`.
- Binary SHA-256: `4656ae184620b9106ba74f347c0e17a09a1a1c3d3bc8c617fc62f2d35e244242`.
- Archive SHA-256: `56b04b19171450e8be8847404746aa26ad8a6a2aa70f1788cbe41d88f38304e1`.
- 106-file source digest: `63468683e0e7c17ef117687692a21d71a500a5ea82e6b02ea211e93f1afd18b6`.
- Independent static package review confirmed all source hashes/aggregate,
  guide/helper/licenses, Go 1.27.1 darwin/arm64 CGO0 metadata, complete 20 outer
  and 18 payload checksums, and 19 safe matching archive files. No mismatches.
- Packaged executable matches the manually exercised preview. Root preserved
  the prior `bin/prettiest` in `bin/archive/prettiest-before-r2-43e617f57fedc1c6bd5c34d4d79fe949ac9cb565805319f2b4bf4bca81dfbf87`,
  verified that backup, and atomically promoted identical package bytes.
  The promoted binary's screenshot-example stdout matched expected bytes.

- Unrelated root `.DS_Store` remains untracked and untouched. Older dist builds
  remain retained; no verified build was produced outside bin in this batch.

## R3 leading-separator correction

The user reports the corresponding extra spaces at the front of tag literals.
A local recreation with one, two and four ASCII spaces immediately after the
opening backtick reproduced `unchanged` against the promoted R2 executable;
the expected no-leading-gap diff failed. The entry parser started at body byte
zero and rejected such tags before alignment/cleanup.

R3 skips the initial separator run when validating/parsing eligible tags and
marks leading-only differences for preflight/rebuilding. Rebuilding already
starts with the first key, so no quoted-value trimming or extra output pass is
needed. Whitespace-only/invalid tags stay untouched. Existing internal-gap,
trailing-gap, positional/ragged and resource/cancellation contracts remain.

Production scope: only `internal/format/go_tags.go`. The same
[whitespace verification guide](../../verification/go-tag-whitespace-2026-11-17.md)
now covers both ends. Verified delivery remains `./bin/prettiest`; preserve the
previous executable/package before replacing them. No automated tests until
the corrected batch is accepted.

### R3 evidence

- Baseline `b6d7da8`; production changes only `internal/format/go_tags.go`.
  SHA-256: `05a31d303572ef16d05717904da28033e9cc1a08017cb514f5e643f5c11372dd`.
- Whole-module Go 1.27.1 build/vet, gofmt and whitespace checks passed.
  Independent source review found no substantiated defects. No tests changed or
  ran; user acceptance and focused regression protection remain pending.
- Manual screenshot recreation: promoted R2 says unchanged and expected-layout
  diff fails. Corrected stdout matches the expected boundary-free entries with
  read-only exit 1; write reports formatted/0 then unchanged/0.
- Combined leading/trailing separators, quoted spaces at both ends, standalone
  three-space internal gaps and zero-gap entries matched exact manual expected
  output. Whitespace-only and malformed tag contents remained unchanged.
  Second-pass byte comparisons matched.
- Unsaved LSP returned an edit stripping outer separators while preserving
  `"  keep  "` and internal gaps. Applying the edit and formatting again returned
  `[]`; shutdown returned null and process exit 0.
- Preview `bin/prettiest-r3-candidate` SHA-256:
  `8266aca738b2507f23bcb96667fb234b7f69a044045727a6749631c722a55bc0`.
  Artifact/promotion identities follow after verification; no new performance or
  resource-limit measurements were made.

### R3 artifact

- Clean source/package checkpoint: `547609ae5f951794dd599553206539125ae8ef17`.
  Build checkout: `/Volumes/Data/tmp/prettiest-r3-delivery-547609a`.
- Package: `bin/prettiest-darwin-arm64/`; R2 package retained at
  `bin/.prettiest-darwin-arm64.backup-.prettiest-darwin-arm64.stage-fj3zn03d`.
- Binary SHA-256: `8266aca738b2507f23bcb96667fb234b7f69a044045727a6749631c722a55bc0`.
- Archive SHA-256: `c6053676dafb889fbd8915eccb5aea671095a66ffcafc00aa2d7431826e812dc`.
- 106-file source digest: `8f16f1f9b328561708837af71232505826ec8f12e58c4fc417f186f93ce0f520`.
- Root package checksums passed and binary matched the manually exercised
  preview. Canonical `bin/prettiest` promotion follows independent artifact
  review, with the previous executable preserved by hash.
- Independent static review passed all 106 source hashes/aggregate, complete
  20 outer/18 payload checksums, 19 safe matching archive files, guide/helper/
  licenses and Go 1.27.1 darwin/arm64 CGO0 metadata. No mismatches.
- Root preserved the previous executable at
  `bin/archive/prettiest-before-r3-4656ae184620b9106ba74f347c0e17a09a1a1c3d3bc8c617fc62f2d35e244242`
  and atomically promoted the verified package bytes to `bin/prettiest`.
  The promoted binary's screenshot-example stdout matched expected bytes.

## Acceptance and focused protection — 2026-11-17

The user accepted the current R3 build with "looks good". The
[acceptance record](../../verification/acceptance-2026-11-17.md) identifies
source `547609a` and the accepted executable. Historical R1/R2/R3 source-phase
records above retain their original pending-acceptance statements.

New tests through shared `Format`/`FormatSnapshot` and the existing in-process
LSP harness assert exact positional columns with differing/repeated keys and
ragged rows; leading/trailing separator removal; quoted values/escapes and
singleton internal/zero gaps; conservative ineligible tags and group boundaries;
and repeat-formatting stability. CLI tests protect report-only selection,
safe writes and error status independently of the tag printer.

The targeted packages and full `go test ./...` passed. Production code and
`bin/prettiest` are unchanged; no new build or performance result is implied.
