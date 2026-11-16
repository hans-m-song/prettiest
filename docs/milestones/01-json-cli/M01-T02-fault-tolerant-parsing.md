# M01-T02: Recover useful JSON trees

- Status: complete (B02 accepted and protected on 2026-11-16).
- Priority: P0.
- Dependencies: M01-T01; also subject to the milestone gates.
- Implementation approval: user requested checking in B01 and moving to the next slice on 2026-11-16; B01 is accepted/protected and committed as be264ff.
- User acceptance: accepted on 2026-11-16 ("Seems okay to me") for candidate B02-c26ea80c.
- Automated test phase: complete; focused recovery, compiler and CLI tests pass.

## Outcome

Incomplete and malformed JSON yields a source-preserving tree plus diagnostics, while valid regions remain inspectable.

## Scope

Follow the [upstream-port implementation principles](../../../AGENTS.md#implementation-principles); record behavioral differences separately from Go representation changes.

Implement recovery, error nodes, explicit missing-syntax markers, cancellation/resource limits, and progress guarantees for the initial language, using pinned Tree-sitter behavior as the recovery reference under D08. Recovery insertions are tree metadata, not edits to the original source. Preserve original source bytes; do not assume whitespace is emitted as ordinary syntax nodes.

## User verification

Inspect missing commas/brackets, extra tokens, unfinished strings, and nested damage. Later valid values remain discoverable where recovery permits; the source can be reconstructed exactly. Limits return an explicit incomplete result rather than hanging.

## Evidence and completion

B02 candidate `B02-c26ea80c` was accepted by the user on 2026-11-16.
Baseline: accepted/protected B01 commit `be264ff`. The historical acceptance
snapshot below predates the test-only protection edits recorded later in this task.
Source SHA-256:
`c26ea80c436390bd82b67318b69103304fa5c3a3d73738b70243b974e6d40bf6`.
The digest covers `.gitignore`, `go.mod` and every file under `cmd/`, `internal/`,
`grammars/`, `third_party/` (35 files, including the unchanged B01 tests), sorted
by repository-relative path; hash each path + NUL + contents + NUL. Delivery
documents are outside the digest.

Implemented inspection behavior: use the existing inspect command to expose recovered
trees, ERROR/MISSING flags, complete status and diagnostics; emit diagnostics to
stderr and return status 2 for damaged syntax while still printing its inspection
tree. Source text stays exact. No formatting, writes or new viewer/tooling are
included. The strict B01 Parse entry point remains available; the CLI uses the new
recovery-capable entry point.

The compiler now generates lexical conflict/coincidence-based recovery eligibility
in table format 2. Ordinary parser/lexer tables are otherwise unchanged from B01;
the recovery set matches the pinned JSON reference, including escape_sequence
and excluding string_content. Graph heads/links, potential reductions, missing
insertion, prior-state/skip/EOF candidates, costs/progress/pruning and selected
tree publication follow the scoped pinned sources. See [source mapping and
limits](recovery.md) and [independent review](../../reviews/2026-11-16-b02-source-review.md).

Build/static evidence on Go 1.27.1 darwin/arm64:

- `go build ./...`, both CLI builds, `go vet ./...`, gofmt and diff whitespace
  checks passed. Commands used `GOCACHE=/Volumes/Data/cache/prettiest-go-build`,
  `GOTMPDIR=/Volumes/Data/tmp/prettiest-go`, `CGO_ENABLED=0`.
- Two fresh generator outputs and the checked-in artifact share SHA-256
  `e328ffbe3497262a4161589df39bcd0922df803abaef48b8988fe9efe53eec1d`.
  Dimensions remain 26 symbols, 27 productions, 90 parse states and 51 lexer states;
  RecoveryTokens has 15 entries including EOF/whitespace.
- Independent compiler and runtime/tree source reviews have no outstanding
  substantiated defects after targeted corrections. This is source evidence,
  not full upstream behavioral equivalence.
- Test files remained unchanged during implementation; no automated tests were
  added, modified or run before B02 acceptance. The superseded B01 CLI no-dump
  assertion was updated during protection. Strict Parse retains B01's
  incomplete-error behavior.

Manual observations: missing delimiters produce zero-width markers; missing/extra
separators retain useful later values; unfinished strings/comments produce ERROR
regions; the valid B01 example and Unicode byte spans remain correct. A 1100-level
array returns the explicit visible-depth budget error with no tree dump. Invalid
UTF-8 is retained exactly through sourceBytesBase64 in JSON output. None of these
observations establishes performance or broad malformed-input conformance.

## Reproduce and verify

From the repository root with Go 1.27.1:

```sh
CGO_ENABLED=0 go build -o bin/prettiest ./cmd/prettiest
printf '%s\n' '[1,2' | ./bin/prettiest inspect --language json
printf '%s\n' '[1 2,3]' | ./bin/prettiest inspect --language json
printf '%s\n' '{"a":[1,,2],"b":3}' | ./bin/prettiest inspect --language json
printf '%s\n' '[1,@,2]' | ./bin/prettiest inspect --language json
printf '%s\n' '{"a":"unfinished' | ./bin/prettiest inspect --language json
printf '%s\n' '/* [1,2' | ./bin/prettiest inspect --language json
```

These are separate damaged-input requests; each exits 2, prints a complete tree
on stdout and syntax diagnostics on stderr. Expected observations:

| Input | Inspection result observed |
| --- | --- |
| `[1,2` plus LF | Array contains 1 and 2, then MISSING ] at bytes 4:4/point 0:4. Document still spans all 5 source bytes including LF. |
| `[1 2,3]` plus LF | ERROR covers number 2 at bytes 3:4; 1 and later 3 remain inspectable. |
| Nested extra comma | ERROR covers the first comma of the doubled separator at bytes 7:8; array 2 and b value 3 survive. |
| `[1,@,2]` plus LF | ERROR retains @/adjacent skipped syntax; later 2 is present. |
| Unfinished string | ERROR retains the partial object/string; source is unchanged. |
| Unfinished comment | Its consumed text is one raw ERROR extent, without falsely parsing the interior as a valid array. |

Add `--json` for retained source, flags, `complete: true`, diagnostics and recovery
counters. The missing-bracket example observed errorCost 610, two created/peak
versions and 38 recovery steps. Counts describe this candidate and input, not a
performance target or stable public API.

For valid behavior, rerun B01's nested JSON and `"é🙂"` examples; expect status 0
and the same text tree/spans. For a guard demonstration:

```sh
python3 -c 'print("[" * 1100 + "0" + "]" * 1100)' | ./bin/prettiest inspect --language json
```

Expect status 2, `visible tree depth limit is 1024`, and no successful tree dump.
JSON dumps of malformed UTF-8 add sourceBytesBase64 because JSON strings cannot
encode those bytes exactly; the tree's Source itself remains exact.

Known limits: no RFC 8259 validator, formatting/writes, incremental reuse, scanners
or general conflicted grammar runtime yet. Go additionally caps allocated graph
stack nodes at four million, separately from syntax nodes. No hard memory/time
guarantee, performance gain or full Tree-sitter equivalence is established.

## Post-acceptance protection

Added nine focused tests across [recovery](../../../internal/parse/recovery_test.go),
[generated eligibility](../../../internal/generate/recovery_test.go) and
[CLI inspection](../../../cmd/prettiest/main_test.go), and updated the obsolete
B01 malformed-CLI assertion to expect recovered tree output with diagnostics.
The existing generation/determinism and strict Parse tests continue to pass.

Checks protect missing-marker position/cost, later values/fields after damage,
unfinished string/comment retention, exact malformed UTF-8 bytes, published-node
reachability/flags/spans, pre-cancelled requests, visible-depth exhaustion,
source-derived recovery eligibility and CLI text/JSON/status boundaries.
Cancellation during a long parse and full upstream behavioral equivalence are
not established by these focused tests.

`go test ./...`, targeted parser tests after the final fixture adjustment,
`go vet ./...`, gofmt and whitespace checks passed on 2026-11-16 using the
cache/temp/CGO settings above. An initial unfinished-string test expectation
was narrower than the accepted partial-object ERROR shape; the assertion was
corrected. No production source or behavior changed during protection.

Protected snapshot `B02-protected-6702c4ef` has SHA-256
`6702c4ef599cb68a321b46e7714de3027b59854370e6f6c380524c27e5a42b95`
over the same source paths, now 37 files. The acceptance digest is historical:
it included the original B01 test files, before the CLI test update and the two
new protection files. Production/provenance file digests were checked unchanged
against that acceptance snapshot. This checkpoint is prepared for the user's
requested local check-in.

B02 acceptance and focused protection are complete. B03's prerequisite is met;
its formatting implementation still requires separate source approval.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
