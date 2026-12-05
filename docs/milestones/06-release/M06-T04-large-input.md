# M06-T04 · Format large inputs and selected ranges

- Status: JSON LSP range formatting is accepted and protected. Large JSON
  object formatting is ready for user verification. Viewport scheduling and
  multi-document YAML have separate dependencies.
- Priorities: retain the single Go executable, reduce peak RSS, then measure CPU
  and elapsed time. Preserve current formatting defaults on every supported shape.

## Editor target

Large-file formatting must work through LSP, including from VS Code. Use CLI
fixtures to prove formatter output and memory behavior, then validate the same
engine over the editor path. Completion requires an editor workflow.

Standard LSP sends the initial document text in `textDocument/didOpen` and
can send incremental edits thereafter. Document and range formatting each
return one response containing an edit list. Progress notifications can report
work while the server processes the input in bounded pieces. The standard
formatting methods have no partial-result stream for edits. The current server
also buffers whole JSON-RPC bodies, with a 128 MiB wire cap.

First, integrate bounded processing and compact edits with standard LSP for
documents that the client can open and synchronize. Use the editor snapshot
as the source of truth for unsaved text. Return edits only after validation
against that snapshot and discard stale or cancelled results. Measure document
sync and formatting separately, including server and client memory, time to
first progress, response bytes and end-to-end command latency.

If the target workload exceeds client or wire limits, evaluate a negotiated
VS Code extension path for read-only access to a validated saved snapshot or
versioned chunks of unsaved text. That path needs its own protocol and scope
approval. Verify actual VS Code behavior at the target size, including whether
its client opens the document and invokes the formatting provider.

[VS Code incremental synchronization](https://code.visualstudio.com/api/language-extensions/language-server-extension-guide#incremental-text-document-synchronization) · [Formatting protocol types](https://github.com/microsoft/vscode-languageserver-node/blob/main/protocol/src/common/protocol.ts#L3548) · [Current LSP transport](../../../internal/lsp/wire/wire.go)

### Proposed viewport scheduling

Follow VS Code's range semantic-token scheduling for interactive work. Let the
client prioritize the visible range and nearby lines where it can supply them.
Debounce scroll updates, cancel superseded work, and discard results for a
different document version. A VS Code extension can obtain the visible ranges
from the editor API. Standard LSP range formatting supplies an explicit range
for each request and does not report scroll changes.

Use the visible range as a scheduling hint. Read enough syntax context to
resolve complete units, including YAML indentation and multiline values that
begin above the viewport. For far jumps, a language-specific index can retain
previously verified boundaries. If the required context exceeds the budget,
defer the work or decline that range. Run previews or local syntax checks
without changing the buffer on scroll. Apply range edits on an explicit format
action, and validate the full snapshot for whole-document formatting.

Verify responsiveness on open, fast scroll, and a jump deep into a large file,
including while another document is active. Measure time to first visible
result, client and server peak RSS, and foreground input latency while
background work runs. Verify stale requests cannot publish results.

[VS Code viewport scheduler](https://github.com/microsoft/vscode/blob/main/src/vs/editor/contrib/semanticTokens/browser/viewportSemanticTokens.ts#L45) · [Editor visible ranges API](https://code.visualstudio.com/api/references/vscode-api#TextEditor.visibleRanges)

## Current behavior

The CLI reads each source into memory and the shared formatter accepts a
string and returns a full output string. The default formatter cap is 64 MiB
of input and 128 MiB of output, with dedicated limits for Go. Directory
formatting already processes files in sequence. GoTreeSitter v0.57.0's
public parse paths take complete source slices. Token-source hooks and
included ranges still require a source buffer. Editor snapshot reuse deals
with repeated edits to a loaded document.

[CLI format](../../../cmd/prettiest/format.go) · [Shared formatter](../../../internal/format/format.go) · [GoTreeSitter parser API](https://github.com/odvcencio/gotreesitter/blob/v0.57.0/parser_api.go) · [Incremental parsing](../04-incremental-syntax/M04-T01-incremental-parsing.md)

## A · Stream multi-document YAML with bounded memory

**Depends on** the accepted YAML single- and multi-document layout behavior in
[M07-T07](../07-language-support/M07-T07-yaml.md). Add an explicit CLI stream
mode for local YAML files and stdin, reusing the existing printer one document
at a time. Identify document boundaries with a syntax-aware scanner. It must
own directives, comments and separator lines correctly and distinguish markers
from content in block scalars or quoted values. Track global physical offsets
for diagnostics. Bound the largest document, nesting, buffers and staging space.

Stage formatted output on disk and spool original stdin when required for the
existing malformed-input behavior. Validate through EOF before publishing.
For report-only mode return the original bytes on malformed input with
exit 2. For writes use a sibling temporary file, preserve permissions and
recheck input identity and content before commit. Compare original and
staged bytes with bounded buffers for the change exit status. Apply cancellation
and cleanup on all paths, including disk full, read errors and late syntax errors.
An output sink can still fail during final copying. Early emission to stdout
would permit already-published records when a later record fails and needs a
separate explicit contract.

A follow-up can offer progressive stdout for explicitly framed, independent
documents. Commit each validated document before reading the rest. Stop on
the first invalid record with an exit status and physical document position.
Document that consumers must account for a published prefix on failure.
Keep file replacement on the fully staged path.

**User verification** uses a sequence of representative Kubernetes manifests
larger than the current cap, a single document exceeding the per-document
bound, a truncated final document and separators inside scalars. Compare
stream and ordinary output byte for byte on manageable files. Check that
peak RSS stays approximately flat as document count grows with the largest
document held fixed. Confirm unchanged files and temp cleanup on late failure.
[YAML stream grammar](https://yaml.org/spec/1.2.2/#chapter-9-yaml-character-stream)

## B · Format a single large JSON object, starting with lockfiles

**Status:** awaiting user verification. The user approved work through
16:30 Brisbane on 21 November 2026. This slice can proceed before A.

Expose `format --stream` for one JSON file or stdin and use the same engine
for whole-document LSP formatting on large JSON snapshots. Use bounded reads
to frame object members and reuse the ordinary JSON validator, number and string
printing, and layout renderer for each bounded fragment. Preserve key order
and use the ordinary formatter's root wrapping, indentation and nested array
grouping rules. Support oversized multiline object values such as
`packages` through recursive framing with explicit size and depth limits.

The profile showed repeated positional reads for small members. The fragment
reader now reads ahead in a 64 KiB window. Valid members run through the
existing strict parser and charge its work against their validation and
rendering budget. An incomplete parse uses the recovery parser for diagnostics.

The CLI stages input and output in temporary files. Publish output after
complete validation, or emit the original input for malformed JSON. The LSP
path uses the unsaved snapshot and returns one standard response with a compact
replacement after comparing the unchanged prefix and suffix. Changed output
is staged in an unlinked scratch file. The 20 MiB replacement limit applies
after trimming. Protocol and snapshot buffers retain the existing transport and
document caps. Failure, cancellation and stale versions yield no changes.

LSP uses this route at 1 MiB and above for eligible JSON snapshots. Other
shapes keep the ordinary parser and its memory profile. Background analysis
uses the bounded route without staging edits. It retains no parse tree for
later range formatting on those snapshots.

**User verification** compares known npm lockfiles against the accepted JSON
mode. Record the pinned Prettier parser mode separately because its filename
defaults can select a different printer. Check a large root object above the
old cap, escaped strings, nested numeric arrays, a truncated final member,
and unchanged input and diagnostics on refusal. Include fresh-process peak
RSS, allocation and CPU cost, elapsed time, and disk traffic. Regular
whole-document formatting remains the default.

[Pinned JSON behavior and layout references](../00-contracts/upstream-sources.md#product-contract-evidence)

### Candidate evidence

The macOS arm64 candidate at `bin/prettiest` has SHA-256
`abf1ebc3a1a1105ca77321a6ae35989af83192fd60f3eff933e2e1a736519ca8`.
The archive, source manifest, checksums and manual console are in
`bin/json-stream-2026-11-21/prettiest-darwin-arm64`. Go 1.27.1 build, vet,
whitespace and package checksum checks passed with cgo disabled. The previous
range candidate was archived before promotion.

The candidate matched pinned Prettier 3.10.1 `json` fixtures from npm CLI
and Tree-sitter, plus a CRLF sample with Unicode, string escapes, numeric
arrays and blank lines. The npm result was unchanged on a second pass.
A truncated 2.3 MB input and an invalid string escape returned the original
bytes with exit 2. A root array was refused with exit 2 and empty stdout.
Interrupting blocked CLI stdin returned exit 2 and no stdout.

The ordinary source cap refused the 75,000,257-byte scaled input. Stream
formatting produced the expected 97,627,879 bytes. The scaled example used
distinct keys and repeated real npm package values. Its expected bytes
were assembled from member layouts verified with pinned Prettier on the
2.3 MB version at the same indentation and key widths. A full 75 MB
Prettier run was outside this comparison.

Through stdio, applying the reply to an unsaved 2,300,041-byte buffer
matched the expected text. Reformatting returned an empty edit list.
A late syntax error published a diagnostic and returned no edits.
Cancellation returned `-32800` and a stale job returned no edits.
In a separate session, adding a space near either end of a 24,779,026-byte
snapshot yielded a one-character deletion with byte-exact output.
Changing the first newline to CRLF returned a replacement spanning the
whole newline. Client-side wall times and server memory below describe
the stdio harness. A separate VS Code profile verified exact output for
a 24.8 MB unsaved snapshot. Viewport responsiveness still needs editor
verification. [VS Code profile](../../research/2026-11-22-vscode-formatter-profile.md)

[Candidate verification](../../verification/json-stream-2026-11-21.md)

The 22 November follow-up skips rendering during large JSON background
analysis. Its binary SHA-256 is
`932ce33ece086f5f3cd5634db9b7b4862b6a32cafd7eae6b664f144b0a87570c`.
The package is under `bin/json-validation-2026-11-22/prettiest-darwin-arm64`.
Build, vet, manual CLI/LSP, and isolated VS Code output checks passed.
[Before and after measurements](../../research/2026-11-22-vscode-formatter-profile.md#validation-only-background-analysis)

### Measurements

Fresh-process medians from three runs per row on macOS arm64. Stdout went
to the null device. Timings include process startup and CLI staging. Peak
RSS is from the child process and excludes filesystem cache.

| Input | Formatter | Peak RSS | CPU | Elapsed |
| --- | --- | ---: | ---: | ---: |
| 437,638-byte npm CLI lockfile | Ordinary Prettiest | 82.6 MiB | 0.220 s | 0.164 s |
| 437,638-byte npm CLI lockfile | Prettier 3.10.1, `json` | 150.0 MiB | 0.285 s | 0.138 s |
| 437,638-byte npm CLI lockfile | Prettiest stream | 16.4 MiB | 0.166 s | 0.150 s |
| 2,300,041-byte scaled lockfile | Prettier 3.10.1, `json` | 395.8 MiB | 0.801 s | 0.473 s |
| 2,300,041-byte scaled lockfile | Prettiest stream | 16.6 MiB | 1.083 s | 0.955 s |
| 75,000,257-byte scaled lockfile | Prettiest stream | 17.6 MiB | 36.514 s | 31.591 s |

At the largest size, the input and output staging files held about
164.6 MiB of logical data. In a separate pipe run the first committed byte
arrived at 31.027 s and the full output at 31.086 s. The 97,627,879-byte
output had SHA-256
`d64444022a25f57020c2221754e3f53dbb703f9c5cd00433ee6339aba69b57d8`.
A separate instrumented build counted 208 MiB
of cumulative Go allocations for ordinary npm formatting and 185 MiB for
stream mode. The 2.3 MB stream allocated 1.33 GiB cumulatively as it processed
8,628 package members. This allocation total measures churn over time.

One stdio session on the 2.3 MB buffer observed 0.642 s for open and
initial analysis, and 0.610 s for the subsequent formatting request.
Peak server RSS for that session was 43.5 MiB. The 24.8 MB session saw
5.20–5.27 s for synchronization plus analysis and 4.97–5.00 s for each
single-character formatting request, with 230 MiB peak server RSS across
the session. The LSP process includes the synchronized source, line index,
JSON-RPC message handling and multiple document updates.

### B.1 · Pipeline for large JSON objects

The user approved implementation of the bounded streaming pipeline on
23 November 2026. This revision applies to the shared JSON engine reached
by the streaming CLI and whole-document LSP formatting.

- At 1 MiB and above, use two workers when the Go runtime has at least two
  processors available. The coordinator alone frames members and publishes
  output in source order. Oversized nested objects drain the queue before
  recursively reusing the same workers.
- Share immutable grammar lookups within a formatting operation. Keep
  input scratch and fragment read-ahead private to each worker, with smaller
  initial parser allocations for fragments. Retain the existing recovery
  diagnostic path and staging before publication.
- Allow up to four outstanding members and 512 KiB of admitted source spans.
  Each member remains subject to the existing 4 MiB rendered fragment limit.

**Status:** implemented and awaiting user verification. The macOS arm64
candidate was built with `CGO_ENABLED=0`. Build and focused `go vet` passed.
Its SHA-256 is
`79555b1a3b31343c1c1e2b661bd21db19b72d480ee9c90bf168f0844fd2a863d`.

| JSON fixture | Wall, previous → candidate | CPU, previous → candidate | Peak RSS, previous → candidate |
| --- | ---: | ---: | ---: |
| 24.8 MB scaled npm lockfile | 8.69 → 2.85 s | 9.89 → 6.58 s | 17.1 → 18.2 MiB |
| 75 MB scaled npm lockfile | 32.51 → 10.87 s | 37.27 → 25.47 s | 17.4 → 18.3 MiB |

Two interleaved fresh processes per executable and fixture wrote output
to scratch files on Apple M4 and matched the saved reference bytes.
Manual CLI checks covered serial fallback with `GOMAXPROCS=1`, two
processors, stdin, unchanged input, and preservation of original bytes
and first-source diagnostics on malformed input. An LSP stdio session
produced the expected document from its edit, with zero edits for
an unchanged snapshot or a late syntax error.

For acceptance, run the [CLI and editor verification](../../verification/json-stream-2026-11-21.md)
using the new candidate. User acceptance precedes focused automated
regression coverage.

## C · Format a selected range

**Depends on** a boundary and error policy approved for the first language.
The first batch exposes explicit `textDocument/rangeFormatting` for JSON
with UTF-16 positions. It trims outer JSON whitespace from the selection and
finds the smallest complete printable JSON value or member containing it.
It renders that unit at its existing starting column and line indentation.
Bytes outside the unit stay exact. Layout may differ from formatting the whole
document because parent grouping and trailing siblings are outside the edit.
Empty, malformed or unsupported selections yield no edits. The selection and
expanded unit are capped at 256 KiB, line-prefix context at 64 KiB, and edit text
at 1 MiB. A tab in line-prefix context declines the selection.

The server schedules queued range requests before background analysis when
explicit request ordering permits. Existing active work keeps its turn on
the worker. When a validated tree is cached for the exact snapshot, range
lookup and rendering reuse it. A cold request can still validate and parse
the complete source. This batch delivers explicit range edits. Automatic
viewport updates depend on the client integration described above.

After B, use its bounded lexer to locate and validate the same range in a
large JSON object. Retain only the selected unit and the layout context
required to format it. Copy untouched spans from the input snapshot into the
staged output using bounded buffers. Refuse ranges whose necessary context
exceeds the bound. Exercise UTF-16 positions across non-ASCII text. Partial
formatting near malformed content requires separate proof and scope.

**User verification** selects one nested value with non-ASCII text nearby,
checks the reported expanded range and unchanged neighbors, and verifies
idempotence and rejected invalid ranges. Repeat above the ordinary source
cap once the bounded route is available. Verify an edit to an unsaved buffer,
cancellation, and rejection of results computed for stale document versions.

[Prettier range options](https://prettier.io/docs/options#range) · [Existing editor selection plan](../05-editor-parity/M05-T01-selection-formatting.md)

[Range formatting verification](../../verification/json-lsp-range.md)

### First range candidate evidence

The cgo-free macOS arm64 candidate at `bin/prettiest` has SHA-256
`f70827cf0d2cdc55c5ce4b9908ed48cec2ae33be735868e60dca78cd4f7c6744`.
Its archive and source manifest are under
`bin/json-lsp-range-2026-11-21/prettiest-darwin-arm64`. Go 1.27.1 build,
vet and package checksums passed.

Using the manual stdio client, the candidate returned a single array
replacement on an unsaved JSON buffer, no edits after applying it and
correct UTF-16 edit positions after an emoji. A malformed document yielded
diagnostics and no edits. A 437,674-byte npm lockfile snapshot with a small
unsaved array near the end returned one edit at line 15,234. A cancelled
request returned `-32800`, and a superseded snapshot returned no edits.
One cached request on that snapshot took about 1 ms round trip through the
local Python client. This single observation excludes initial synchronization
and background analysis.

The user verified this candidate through LSP. The [static fixture suite](../../../internal/lsp/testdata/json-range/README.md)
checks UTF-16 edit ranges, malformed and empty selections, a deep lockfile
range, and cancelled or superseded responses. The stdio, text-document
and wire package tests passed.

For the 437,638-byte npm fixture, three benchmark runs on Apple M4 and Go
1.27.1 gave medians of 83.2 ms and 163.2 MiB allocated per cold request, and
1.91 µs and 3,992 bytes allocated per cached request. These are worker
measurements, with document sync and editor latency measured separately
in a future slice.

VS Code viewport behavior and large-file opening remain unverified.

### C.1 · Bounded range formatting for large JSON objects

**Status:** accepted in VS Code on 24 November 2026. On JSON snapshots of at least
1 MiB without a validated tree, walk the existing object scanner, validate
through EOF, and retain only the bounded fragment containing the selection.
Render it with the existing range printer and map the edit back to the
original UTF-16 positions. Unsupported object shapes use the ordinary range
path. Selection, line-context, document and edit size limits are unchanged.

The cgo-free macOS arm64 candidate at `bin/prettiest` has SHA-256
`ee6f55d52e8ddbb58fd1271fa876bd7f621ebfdf6b89a3e312b9feb0fc18896e`.
The local VS Code candidate bundles the same executable. Build and focused
`go vet` passed.

Two cold LSP stdio runs per executable on Apple M4 measured these generated
nested-object fixtures. Peak RSS is for the server process and includes
document synchronization and background work.

| Input | Previous result and peak RSS | Candidate result and peak RSS |
| --- | --- | --- |
| 1.27 MB | Expected edit, 103 MiB | Same edit, 19 MiB |
| 8.57 MB | Resource-limit error, 161 MiB | Expected edit, 47 MiB |

Manual requests also confirmed UTF-16 mapping after an emoji, identical
expansion within a bounded member, unchanged selection caps, unsupported-root
fallback, no edits on late invalid input, request cancellation and rejection
of stale results. The CLI streaming fixture continued to match its expected
output. [Editor verification](../../verification/json-lsp-range.md#large-json-in-vs-code)

After acceptance, `TestLargeJSONRangeTextFixtures` recorded the exact edit
and a late syntax error through LSP. The LSP package and its text-document
and wire subpackages passed with cgo disabled.

## Measurement contract

Use real upstream fixtures at normal sizes and scaled inputs beyond current
limits. Report the largest semantic unit, total bytes, peak RSS, CPU, elapsed
time, allocation totals and temporary disk use. For streams record time to
first committed output, which includes validation by design. Hold the largest
unit fixed while varying file size, then vary the largest unit separately.
Verify output and failure behavior before comparing resource use. Select
numerical budgets from the baseline and keep parallelism opt-in to protect RAM.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
