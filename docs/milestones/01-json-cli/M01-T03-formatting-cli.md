# M01-T03: Format and check JSON files

- Status: complete — accepted, protected and initial baseline recorded (B03).
- Priority: P0.
- Dependencies: M01-T02; also subject to the milestone gates.
- Implementation approval: user authorized proceeding on 2026-11-16 after B02 was accepted/protected and committed as bef237b.
- User acceptance: B03-16548355 accepted on 2026-11-17 with "lgtm"; accepted source digest reverified before protection edits.
- Automated test phase: complete on 2026-11-17; production source unchanged from acceptance.

## Outcome

A usable CLI formats stdin/files, checks formatting, and optionally writes changes.

## Scope

Follow the [upstream-port implementation principles](../../../AGENTS.md#implementation-principles); record behavioral differences separately from Go representation changes.

Implement the shared layout renderer, JSON formatting rules starting from the pinned Prettier defaults baseline, shared built-in indentation/width/newline defaults, language detection/override, and built-in exclusions under Q04, documented exit codes, and safe file writes. The CLI must work independently; no config discovery, custom ignore patterns or style-override flags are included. Preserve member order and duplicate keys; number/string normalization follows our initial Q01 style contract. Prettier config compatibility is not required. Malformed-file policy follows Q03: emit original bytes plus diagnostics, make no writes, and defer partial formatting.

Apply Q09's JSON dialect/validation contract separately from parser recovery; grammar-accepted comments, empty input or multiple roots cannot be classified using ERROR/MISSING nodes alone.

## User verification

User runs the documented stdin, stdout, check, and write workflows on representative files. Repeated formatting is stable; built-in defaults and exclusions work without launching an LSP server; check leaves files untouched; invalid input follows the agreed policy; write failure does not truncate the original.

## Evidence and completion

B03 is authorized from clean baseline bef237b. Implementation, build/static
checks, independent source review and controlled manual demonstrations are
complete before acceptance. The user accepted B03-16548355 on 2026-11-17 with
"lgtm". Automated protection followed that acceptance; no tests ran during the
implementation phase. Existing B01/B02 tests remain preserved.

### Implementation and source map

`internal/format` is the shared fixed-policy entry point: recover a tree, validate
RFC8259 source spans, build a document, then render a buffered result. Any
diagnostic returns original bytes. Operational errors return no result.
`internal/work` carries the existing parser work count into the later phases,
with a shared 32m logical-work limit; source/output caps are 64/128 MiB.

| Area | Implementation | Reference |
| --- | --- | --- |
| JSON printing | `internal/jsonfmt/print.go` | Pinned Prettier `src/language-js/print/{array,object,literal,assignment}.js`, `src/utilities/print-{number,string}.js` and blank-line helpers |
| Validity | `internal/jsonfmt/validate.go` | Project RFC8259 contract; independent of tolerant grammar acceptance |
| Layout/width | `internal/doc`, `internal/width` | [Source map, exact data pins and notices](../../../third_party/width/README.md) |
| Input selection/safe writes | `internal/files`, `cmd/prettiest/format.go` | Project CLI contract |

Built-in policy `json-1` uses width80, two spaces, LF, objectWrap preserve,
brace spacing and one final LF. Strings retain source spelling; numbers use
textual normalization, retaining negative zero and at least one fractional digit
when a fraction was supplied. Duplicate members retain order. No config is read.

Width's Mn/Me categories are deliberately frozen to Unicode17.0 instead of
Prettier's JavaScript-host-dependent version. Emoji/East Asian/narrow-emoji data
retain their exact pinned dependency versions. This is a reproducibility choice,
not a claim of identical output across every upstream Node version.

Selection uses lexical absolute path segments, including the current directory
for relative file operands and relative stdin-filepath. It does not resolve
symlinks for exclusions. Directories discover `.json` files in lexical order;
explicit non-JSON filenames require `--language json`. Symlink directories are
not traversed; explicitly encountered JSON-named links to directories report an
error. Empty directory selections complete with status0. Stdout formatting takes
one file; directory/multiple-file formatting requires `--write`. Flags precede
operands, following Go flag parsing. Check also accepts stdin with the same
language/context flags. Inspect retains its accepted syntax-debug behavior.

Writes reject symlinks even for unchanged input. Changed results are written to
a sibling temporary file, chmodded to the original mode, synced and closed.
Immediately before rename, the implementation reopens and compares original
identity/content/mode, then checks the path again. Failures clean up the temp;
the original is never opened for truncation. A writer can still race between
the last check and rename. Atomic replacement does not promise cross-file
transactions, ownership/xattr preservation, crash durability of the directory
entry, or portable compare-and-swap semantics.

### Candidate verification

Build without running tests:

```sh
GOCACHE=/Volumes/Data/cache/prettiest-go-build GOTMPDIR=/Volumes/Data/tmp/prettiest-go CGO_ENABLED=0 go build ./...
GOCACHE=/Volumes/Data/cache/prettiest-go-build GOTMPDIR=/Volumes/Data/tmp/prettiest-go CGO_ENABLED=0 go vet ./...
GOCACHE=/Volumes/Data/cache/prettiest-go-build GOTMPDIR=/Volumes/Data/tmp/prettiest-go CGO_ENABLED=0 go build -o bin/prettiest ./cmd/prettiest
```

Manual walkthrough (use a disposable directory):

```sh
printf '%s\n' '{"a":1,"b":[2,3]}' | ./bin/prettiest format --language json
# { "a": 1, "b": [2, 3] } followed by LF; status 0

review_dir=$(mktemp -d /tmp/prettiest-review.XXXXXX)
printf '%s' '{"a":1,"b":[2,3]}' > "$review_dir/sample.json"
./bin/prettiest check "$review_dir/sample.json"
# stderr: needs formatting; status 1; original unchanged
./bin/prettiest format --write "$review_dir/sample.json"
./bin/prettiest check "$review_dir/sample.json"
# write status 0; subsequent check status 0

printf '%s' '{"bad":[1 2],"good":{"n":3}}' | ./bin/prettiest format --language json
# Original bytes; stderr diagnostic; status 2
printf '%s' '{"a":1' | ./bin/prettiest format --stdin-filepath virtual.json
# Original bytes, no invented closing brace; status 2; virtual.json is never read
printf '%s' '{} {}' | ./bin/prettiest format --language json
# Original bytes; json-value diagnostic; status 2
```

Observed on 2026-11-16, Go1.27.1 darwin/arm64, with controlled files under
`/Volumes/Data/tmp/prettiest-b03/`:

- Basic compact JSON produced the specified output. Expanded objects retained
  their opening-newline hint and one blank line; duplicate keys retained order.
  Same-type multi-item nested arrays broke across lines. Numeric filling split
  a pair of 38-digit numbers before their commas would exceed width80.
- `[-0,-0.0,1.000,12.3400,1E+002,2e-000]` printed
  `[-0, -0.0, 1.0, 12.34, 1e2, 2]` (also exercised a huge significand).
  Original string escapes and escaped surrogates survived. Twenty wide CJK
  characters plus a 30-character ASCII string stayed flat; 22 CJK characters
  broke. Combining marks and a ZWJ emoji sequence exercised display width.
- Empty input, comments, multiple values, invalid numeric spelling, raw string
  controls, non-JSON whitespace, BOM and invalid UTF8 reported status2. SHA256
  source/stdout pairs matched for invalid byte0xff, a damaged array with a valid
  sibling and a missing closing delimiter. Invalid write left its file intact.
- Check returned1 without touching compact input; write followed by check
  returned0 and preserved mode0640. An unchanged symlink write returned2.
  A missing file did not prevent a later valid file in a write batch; status2
  won. A non-writable parent caused temp creation to fail with original intact.
- Explicit and virtual `.git`/`node_modules` paths skipped; force formatted them.
  Running from inside node_modules with relative `skip.json` or `.` also skipped.
  Directory order was a.json, dirlink.json(error), z.json; links were not followed.
  A nonexistent stdin-filepath supplied context successfully. Unsupported input,
  stdout-directory requests and write-without-operands returned2.
- Ctrl-C while waiting for stdin returned2 with no formatted stdout. Depth1100
  returned the existing visible-tree-depth limit error with no formatted stdout.
- On the final rebuilt binary, gaps containing newline/comma/newline did not
  invent a blank line. Two newlines before the comma retained a blank line for
  objects but not arrays; ordinary comma-then-two-newline gaps retained one.
  Expanded objects, wrapped numeric arrays and complex arrays remained stable
  under write followed by check0. Empty collections and all JSON scalar types
  printed successfully.

These are controlled pre-acceptance manual observations. No B03 automated tests
were added/modified/run during that phase. Subsequent acceptance is recorded
above and protection below. Independent review
and the final identifiable snapshot are recorded in the [B03 source review](../../reviews/2026-11-16-b03-source-review.md).

### Accepted identity and limits

Candidate **B03-16548355**, based on bef237b, is the 64-file source/provenance
snapshot with SHA256
`16548355982adc10c958061127131e7853040a0b145192c934d0c2ae22bf0ff4`.
Method: sort `.gitignore`, `go.mod` and every regular file under `cmd`, `internal`,
`grammars`, `third_party` by repository-relative POSIX path; hash each path,
NUL, exact contents, NUL in sequence. This includes preserved B01/B02 tests;
no existing test file changed. The per-file manifest is retained locally at
`/Volumes/Data/tmp/prettiest-b03/source-manifest.json`.

Standalone `bin/prettiest` SHA256:
`489f52f891056cdb41214ab555651d2c61880504b002095966cb8ad3188ec1dd`.
Final whole-module build/vet, standalone build, gofmt, tracked diff whitespace,
source whitespace and local Markdown link checks passed on 2026-11-16.
Both independent reviewers closed their substantiated findings. No automated
tests were run before acceptance. The user subsequently accepted that exact
snapshot; check-in follows protection and the baseline.

The document algebra implements only JSON's
needed subset; other language primitives remain deferred. Cancellation/resource
guards are logical limits, not a process-memory guarantee. Stdout I/O cannot be
rolled back once emission starts; results are fully buffered before emission.

This task owns the initial Q07 performance baseline during M01's post-acceptance phase. Record the accepted binary/source snapshot, hardware, pinned reference tool, representative inputs, built-in policy version, reproducible commands, startup/throughput/memory measurements and output differences. This lightweight baseline is eligible immediately after M01 acceptance and does not wait for M06; later tuning and final comparisons remain in M06-T01.

### Post-acceptance protection and baseline — 2026-11-17

Added 26 focused top-level tests across four new files:
`internal/format/format_test.go`, `internal/width/width_test.go`,
`internal/files/files_test.go`, and `cmd/prettiest/format_test.go`.
They protect accepted printing/idempotence, number/string preservation, the
reviewed comma/fill/blank-line cases, all selected invalid-input classes,
Unicode width, no-result operational failures, CLI statuses/selection/force,
relative exclusions, read-only check/stdout and guarded writes/symlinks/mode/
changed snapshots/temp cleanup. Added `internal/format/benchmark_test.go` for
the required baseline. Initial test-oracle/fixture mistakes were corrected;
no production defects or behavioral changes were found.

`go test ./...` passed, including existing B01/B02 protection and all B03 tests.
Focused worker package tests and gofmt passed. The accepted64file manifest was
compared byte-for-byte through its hashes: no accepted source/provenance or
existing test file changed during protection. Broader upstream equivalence and
mid-operation cancellation remain unproven by the focused tests.

The [initial baseline](baseline-2026-11-17.md) records hardware, exact reference
artifact, fixtures/hashes, startup/throughput/memory, commands and limitations;
[raw results](baseline-2026-11-17.json) retain samples. All four output comparisons
matched. Fresh CLI latency/RSS favored Prettiest on these fixtures; warm Go
formatting of larger fixtures was slower. No general speedup is claimed.
M01's required early baseline is complete; later profiling/tuning remains M06.

Protected snapshot **B03-protected-5ac0dd50**: 69 source/provenance/test files,
SHA256 `5ac0dd500851cc929a7cd4290ca0fe01b0e2c1038df059e9c141e8549ee9ad60`,
using the accepted snapshot method above. The five added files are the four
test files and benchmark; all accepted64files remain identical. Whole-module
build/vet, gofmt and whitespace checks pass. Documentation includes reproducible
baseline scripts/results and updated completion records. Git history supplies
the final check-in identity; no remote push is included.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
