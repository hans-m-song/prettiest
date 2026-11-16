# M01-T01: Compile JSON grammar into Go

- Status: complete (B01 accepted and protected on 2026-11-16).
- Priority: P0.
- Dependencies: M00-T02; also subject to the milestone gates.
- Implementation approval: user authorized beginning M01 on 2026-11-16; execution starts with its agreed B01 slice.
- User acceptance: accepted on 2026-11-16, after the user's output inspection and the requested main-agent confirmation against source/hierarchy/field/span criteria.
- Automated test phase: complete; focused generator, parser and CLI tests pass.

## Outcome

The build converts a pinned Tree-sitter JSON grammar into deterministic Go lexer/parser tables and node metadata.

## Scope

Follow the [upstream-port implementation principles](../../../AGENTS.md#implementation-principles); record behavioral differences separately from Go representation changes.

Implement the grammar constructs required by the selected JSON grammar, generator diagnostics, a built-in language registry, and a source/tree inspection command. Reject unsupported constructs with locations or rule names. Build from local pinned inputs rather than network downloads.

## User verification

Rebuild twice and inspect a nested JSON file: generated artifacts agree and the tree exposes the expected names, fields, and source spans. An unsupported grammar feature produces an actionable build error.

## Evidence and completion

Candidate date: 2026-11-16. Baseline: `f18df11`, with uncommitted B01 source and
documentation changes. Snapshot `B01-0ef91f70` has SHA-256
`0ef91f704c0da941515c3c4233691490c833d9c939c56609f8b124e06252ef75`.
It covers `.gitignore`, `go.mod` and every file under `cmd/`, `internal/`,
`grammars/`, `third_party/`, sorted by repository-relative path; hash each path +
NUL + contents + NUL. Delivery/task documents are outside the digest.
This acceptance snapshot predates the three protection test files; exclude
`*_test.go` to reproduce its original 26-file digest after those additions.

Implemented: ordered grammar decoding, required JSON normalization, canonical
LR(1) parser tables, contextual DFA lexing, pinned Unicode classes, immutable
source snapshots, field/node/span inspection, built-in JSON and CLI tree dumps.
[Implementation scope](implementation.md) records source mappings and deliberate
differences. [Independent source review](../../reviews/2026-11-16-b01-source-review.md)
found issues that were corrected and re-reviewed; no outstanding substantiated
defects were reported in its final source pass.

Build/static checks passed with Go 1.27.1 darwin/arm64: `go build ./...`,
`go vet ./...`, `gofmt -l cmd internal` (no output), and tracked `git diff --check`.
Commands used `GOCACHE=/Volumes/Data/cache/prettiest-go-build`,
`GOTMPDIR=/Volumes/Data/tmp/prettiest-go`, `CGO_ENABLED=0`. Both CLI binaries
were built separately into ignored `bin/`.

Generation produced 26 symbols, 27 productions, 90 parse states and 51 lexer
states. Two fresh outputs and the checked-in Go table share SHA-256
`e5122af7bf34cd51f885c9fc042d82987f733842d9ea55c68507132e86a37d2c`.
Local manual observations: nested file/stdin input retains both a members,
key/value fields and `1e+2`; scalar `42` parses; `"é🙂"` string content spans
bytes/columns 1–7; comments appear as named extras. The binary also inspected
input from a temporary working directory without the built-in JSON grammar.
`[1 2]` exits 2 with byte 3, expected comma/closing bracket and an explicit B01
recovery limitation. An unsupported ALIAS yields a rule-local error and exits 2.
Ctrl-C while waiting for terminal stdin exits with `context canceled`.

No upstream binary comparison or performance measurement has occurred. The user
accepted this B01 snapshot on 2026-11-16, conditional on the main agent confirming
the inspected output; fresh inspection confirmed the duplicate members, nesting,
fields, source text and byte spans. No viewer/adaptor/tooling work is requested.
Focused protection is complete as recorded below; B01 does not complete M01.

## Post-acceptance protection

Added eight focused tests across
[generator command](../../../cmd/grammar-gen/main_test.go),
[parser boundary](../../../internal/parse/parser_test.go) and
[inspection CLI](../../../cmd/prettiest/main_test.go). These cover reproducible
generation against the checked-in artifact, unsupported/unused rule and nested
precedence diagnostics with no artifact, duplicate members/nesting/fields,
source/byte-point preservation, immutable reader views, Unicode/comments,
stdin/file inference, text/JSON dumps and explicit malformed-input failure.

`go test ./...` and `go vet ./...` passed on 2026-11-16 with the cache/temp/CGO
settings above; gofmt reported no differences. An initial test expectation used
the word "precedence" instead of the accepted diagnostic's "PREC"; only the
test expectation was corrected. No production source or output changed.

Protected snapshot `B01-protected-cf08816f` has SHA-256
`cf08816f068992e3d180eca217fdcdeb697f33e989a43c3b13df6743955ff2f3`
using the same path/content method, now over 29 files including the three tests.
The original accepted implementation digest remains unchanged. All changes
were checked in on user request as commit `be264ff`; no performance or upstream
binary parity is established.

## Reproduce and verify this candidate

From the repository root, using Go 1.27.1:

```sh
CGO_ENABLED=0 go build -o bin/grammar-gen ./cmd/grammar-gen
CGO_ENABLED=0 go build -o bin/prettiest ./cmd/prettiest
./bin/grammar-gen -grammar grammars/json/grammar.json -out /tmp/prettiest-first.go -package jsonlang
./bin/grammar-gen -grammar grammars/json/grammar.json -out /tmp/prettiest-second.go -package jsonlang
shasum -a 256 internal/languages/json/tables_generated.go /tmp/prettiest-first.go /tmp/prettiest-second.go
printf '%s\n' '{"a":[1e+2,{"b":true}],"a":null}' | ./bin/prettiest inspect --language json
printf '%s' '"é🙂"' | ./bin/prettiest inspect --language json --json
printf '%s' '42' | ./bin/prettiest inspect --language json
printf '%s' '[1 2]' | ./bin/prettiest inspect --language json
```

- The three generated digests should match the recorded digest above.
- The nested tree should retain both a pairs, inner b pair, value/key labels,
  punctuation, and number text `1e+2`. Add `--json` for the complete retained
  source plus indexed nodes. `inspect FILE.json` infers JSON from the filename.
- Unicode content should have half-open span 1:7 and the whole string 0:8;
  columns count UTF-8 bytes. The scalar should be a named number under document.
- Malformed input should produce the explicit recovery limitation on stderr,
  exit 2 and no successful tree dump.

For unsupported-feature verification, save this to a temporary grammar file:

```json
{"name":"unsupported","rules":{"document":{"type":"ALIAS"}}}
```

Run `./bin/grammar-gen -grammar PATH -out /tmp/unsupported.go`. Expect exit 2 and
`grammar.rules.document.type: unsupported rule form "ALIAS"`; no generated output.
For standalone verification, invoke the absolute `bin/prettiest` path from a
directory without the JSON grammar, supplying source on stdin and `--language json`.

Known limits: no formatting/writes, tolerant recovery, incremental parsing or
general grammar support yet; inspection follows the permissive pinned grammar
rather than RFC 8259 validation. Root/extra placement and table representation
differences are recorded in the scope document. No speedup is established.

B01 acceptance and focused protection are complete. B02's prerequisite is met;
its recovery implementation still requires separate source approval.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
