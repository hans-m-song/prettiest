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

## M04 JSON suffix reuse

Independent parser and integration review found no substantiated correctness
defect in the scoped source. Reviewed reuse.go SHA256:
922c05ad67a95c599f246233022fa2db1e1cacf8229142cd79c836f4e80bb81c.
The implementation really advances the parse graph past eligible descendants;
it clones storage and conservatively requires an identical suffix throughEOF.
Manual counters and one multiline tree-equivalence hash are in M04-T01.

Reviewed limits: only deterministic JSONv2; immutable table identity; no root,
recovery or named-extra reuse; reused-root-only cache propagation may reduce
reuse on subsequent nested edits; same-text requests fresh-parse. Cache budgets
cover document-owned snapshots, with one active task possibly retaining an older
snapshot. Full TypeScript/scanner reuse and broad equivalence remain unverified.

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

No review establishes user acceptance, full TypeScript support, complete M04/M06,
or a general performance advantage. No external publication was performed.
