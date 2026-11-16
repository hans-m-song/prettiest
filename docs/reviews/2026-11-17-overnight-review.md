# Overnight candidate source review — 2026-11-17

Baseline: accepted/protected M01 commit48d93b9. The user authorized unsupervised
M02/M03/M04/M06 source work until04:00Brisbane, with unfinished work preserved.
All new slices remain user-unaccepted. Existing automated-test gating has not
been waived; no new tests were added, modified or run. Build/vet, source review,
controlled manual observations and performance-only measurements are separate
evidence. Task files and the verification guide own current completion limits.

## M02 stdio LSP

Independent design and source review covered lifecycle, framing, bounded input/
output, one state owner/formatter worker, generation/version handling, request
completion, cancellation, quarantine/resynchronization, UTF-16 and URI context.

- P1 closed: a validator diagnostic ending inside a UTF-8 scalar terminated the
  session. The adapter now widens spans to scalar boundaries; mapping failures
  fail only that analysis. Manual malformed escape produced range5:6 and[] edits,
  then a repaired document formatted successfully in the same session.
- P2 closed: languageId could retain almost a frame's worth of text outside the
  source budget. URI/language/request metadata now has explicit limits.
- Source review confirmed finite input frontiers, serialized bounded output and
  exact completion on client cancel, stale generations and shutdown. Manual
  sessions exercised canceled/stale results, close/reopen, Unicode changes and
  normal shutdown. These are not broad conformance or automated protection.
- Final adapter safeguard: Go's JSON decoder can replace unpaired surrogate
  escapes. Protocol strings are preflighted before decoding; malformed encoding/
  JSON receives a parse error and closes the session, avoiding untrusted updates
  leaving older text eligible. Review confirmed scanner bounds/escape parity.
  A manual literal JSON source `\uD800` remained preserved; raw unpaired protocol
  surrogate was refused with-32700 and exit1. This strict protocol limit applies
  to every string, including unknown fields/responses.

## M03 compiler foundations

Independent frontend review covered full-input validation, retained metadata,
source hashes/notices and truthful preflight blockers. False blocker for null
word metadata was corrected. External-only inline/word/supertype references
remain explicitly restricted; the pinned TypeScript grammar is unaffected.

Independent static-precedence review covered prior-step metadata, region-tail
restoration, adjacent wrapper merging, reduction filtering and shift/associativity
resolution against pinned Tree-sitter. Reviewed precedence.go SHA256:
c8edbf069fca18de37724766a2e08a6dd2ffea3c9000dccc1fc1bfe73434d89f.
Strict JSON generated artifacts still match e328ffbe…ec1d. Controlled compiler
fixtures generated deterministically; no runtime TypeScript support is implied.
Named/dynamic precedence, GLR, scanners and further lexical behavior remain
unfinished in this checkpoint. A subsequent independent alias review covered
all seven changed source files: propagation and identity, v3 validation,
immutable reduction views, hidden-symbol materialization, budgeted publication
compaction and optional-field serialization. No substantiated defect remained;
independent build/vet/gofmt/diff checks passed. Runtime alias behavior has not
been exercised by a harness or automated tests.

The follow-on design audit corrected an earlier upstream-parity premise:
`expand_tokens.rs` at the pinned revision rewrites regex shorthand classes to
ASCII before regex parsing. Accepted JSON instead uses pinned Unicode ranges.
The design/source-map documentation now records that local difference; accepted
tables and runtime behavior are preserved. This is a known lexical compatibility
gap, not evidence of full Tree-sitter parity.

Independent ordered-precedence review closed two further P2 defects. Declared
SYMBOL entries now match IDs rather than names that can collide with auxiliary
symbols. Sequential filtering now consumes a budgeted stable completed-item
ordering from pinned `item.rs`, preserving partial-group semantics. The total
sort key is separate from the partial precedence comparator. Direct reversed
pair validation deliberately fixes the pin's mutable-loop-variable omission;
the difference and concrete counterexample are recorded in M03-T01. Independent
build/vet/gofmt/diff checks passed after both corrections. The new source map
includes the directly translated `item.rs` path.

The iterative indirect-recursion guard passed separate source review against the
pin: single-nonterminal edges, direct-self exemption, all rules/auxiliaries and
bounded iterative DFS. A fresh integrated compiler review then found P2 Accept
filtering: EOF Accept was separated from completed reductions, rejecting a
negative-precedence direct self-reference that the pin resolves. Accept now uses
the same ordered filter with its augmented identity/default metadata and distinct
coalescing. Independent re-review closed the finding. Existing generated hashes
and build/vet remain unchanged/passing. No full TypeScript behavior is implied.

The final bounded compiler-only slice adds counted regex repetition in extended
mode. Independent review checked the pre-simplification instruction bounds
against Go 1.27.1's finite/unbounded expansion, including nullable/empty/capture
and nested cases. Arithmetic guards precede operations; strict rejection stays
unchanged. Source review and compiler examples/build/vet passed. Go's 1000-count
and nested-product limits are an explicit compatibility restriction. The frozen
JSON runtime remains independently verifiable while this developer feature is
incorporated; final packaging must confirm its binary identity.

## M04 JSON suffix reuse

Independent parser and integration review found no substantiated correctness
defect in the scoped source. Reviewed reuse.go SHA256:
922c05ad67a95c599f246233022fa2db1e1cacf8229142cd79c836f4e80bb81c.
The implementation really advances the parse graph past eligible descendants;
it clones storage and conservatively requires an identical suffix throughEOF.
Manual counters and one multiline tree-equivalence hash are in M04-T01.

Reviewed limits: only deterministic JSONv2; immutable table identity; no root,
recovery or named-extra reuse for edited sources. Cache budgets
cover document-owned snapshots, with one active task possibly retaining an older
snapshot. Full TypeScript/scanner reuse and broad equivalence remain unverified.

A subsequent source review covered descendant-cache propagation and repeatable
CLI snapshot history. Cached values are copied and remapped by old node identity;
selected-root capture remains separate, publication filters unreachable entries,
and existing cache bounds/per-node work charges apply. No substantiated defect
was found. The CLI retains only the latest snapshot while replaying at most 16
previous paths. The narrow sequential manual example is in M04-T01; broader
equivalence, undo and cancellation coverage remain pending acceptance.

The unchanged-snapshot fast path has a separate architecture and source review:
all eligibility guards remain, equality scanning is charged, new results/stats
share only immutable tree/cache storage and create no historical result chain.
The formatter still validates/prints/renders. No substantiated defect remained.
Manual unchanged→edit→undo counters and one Unicode syntax projection are in
M04-T01. Runtime cancellation and broad equivalence remain unverified.

## M06 candidate packaging

Independent review closed four source defects: replacement deleting additions
to prior package directories, unrecorded ambient Go settings, silently omitted
symlink inputs, and default dist artifacts changing dirty-state metadata.
Replacement now retains the backup; source entries must be regular; forced Go
settings/unsets are recorded; dist is ignored. Preliminary packaging, checksum,
archive metadata and architecture checks passed, but final guide/source freeze
and performance measurements are separate steps. The clean 06a3325 package
was built from a detached checkout and every listed checksum passed.

## M06 performance tooling

Independent source review closed three P2 findings before final measurements:
existing output files could be overwritten, LSP stdin writes lacked deadlines,
and wrapper/child cleanup could leave owned processes alive. Reports now use
exclusive creation; nonblocking sends share an absolute response deadline;
owned process groups receive bounded INT/TERM/KILL escalation and reaping.
Exact LSP commands and paired no-op RSS-wrapper overhead are recorded without
subtracting them from measured timings. Re-review found no material new defect.
This tooling records performance and outputs for human inspection; it is not
an automated correctness/conformance test.

An additional timing review replaced Python POSIX timeout wait polling (which
can sleep up to 50 ms) with blocking communication and an independent deadline
watchdog. Cancellation joins the watchdog before checking expiration; the driver
records its own digest/method. The initial timing run is preliminary and will
not be used as the final latency result.

Independent profiling-tool review corrected allocation-profile freshness: a
post-loop GC now occurs after timing/MemStats/CPU-profile capture. The report
distinguishes sampled cumulative process allocations from the timed TotalAlloc
delta. Re-review closed both the profiling finding and watchdog race tightening.
The separately authorized profile identifies compaction as a measured target;
it does not establish a performance improvement.

The capacity-only compaction change was independently source-reviewed. Recovery
uses its existing selected-stack count only for zero-cost parses; strict v3
includes separately stored extras. Hints clamp to arena length/65,536, preserving
all traversal, publication and work counters. One same-workload profiling run
per variant recorded 19.1% lower TotalAlloc and the same final output hash. This
is narrow allocation evidence; wall-time/general speedup is not established.

Fresh integrated M02/M04 review found no substantiated new defect in lifecycle,
cache/immutable snapshot interaction, stale/cancel publication, UTF-16 or the
continued RFC validation path. Fresh delivery review closed P2 guide executable
paths and missing measurement instructions. The archive now carries a separate
payload checksum list, produced before the tar; outer checksums cover that list
and the tar.

## Final artifact and measurement evidence

The final package was independently inspected from clean source
`6c616f004d32334d7b3b8c0bbc4192f19c6e1a36`. All 99 source records and aggregate
`4146aaa4d7dd4bc0c61f109106f78450a51dc9fc7fe7b01723f1689e05e5f218`
match. Guide/helper and binary match their frozen inputs. The 18-entry inner and
20-entry outer checksum lists have exact sorted coverage; the 20 archive members
have safe paths, regular payloads and normalized metadata.

Final manifest SHA256:
`84145dcdc8d05ad62af4e3ad43533e21a653d45946c6d7a3ca5f3c4a6e68fce2`.
Final archive SHA256:
`2d8f2e8f92cc80d79723f97529f551b7268d070ede27b2ce53ff47c6cb64319d`.

The CLI/LSP binary remains byte-identical to the measured/manual-walkthrough
candidate: `0676c97cf13a5a95819b6c2c89d7156ad289f8fabedaef2ab5d98baa8b570a39`.
Separate data review recomputed every displayed median/p95/MiB value and the
19.128% allocation reduction. It confirmed that the slow first CLI sample remains
included and method limits do not claim a general speedup or conformance.

Manual extracted-package observations covered CLI stdin/check/write/error
preservation, LSP Unicode/damage/repair/shutdown and reuse counters. No automated
tests were added, modified or run for these candidates. Source review, static
artifact inspection, performance capture and manual observations remain separate
from user acceptance and broad runtime equivalence.

No review establishes user acceptance, full TypeScript support, complete M04/M06,
or a general performance advantage. No external publication was performed.
