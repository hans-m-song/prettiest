# M02-T01: Serve JSON formatting and diagnostics over LSP

- Status: complete for the accepted JSON scope; focused protection passed.
- Priority: P0.
- Dependencies: M01-T03; also subject to the milestone gates.
- Implementation approval: user authorized M02 on 2026-11-17 with "Go ahead" after M01 completion; [B04 contract](first-source-batch.md).
- User acceptance: implemented overnight scope accepted on 2026-11-17 at `6c616f0`; unfinished parent scope remains open.
- Protection: focused tests for accepted parser/LSP/compiler behavior pass; see [acceptance record](../../verification/acceptance-2026-11-17.md).

## Outcome

The binary's LSP mode formats editor buffers and reports syntax errors.

## Scope

Implement lifecycle, stdio framing, open/change/close synchronization, versioned snapshots, cancellation, document formatting, diagnostics, shared built-in formatting defaults, and position conversion. Keep protocol output separate from logs. Incremental text synchronization may initially trigger full reparsing.

## User verification

Using a generic LSP client or a manually driven stdio session, the user opens and changes unsaved JSON, requests formatting, introduces and fixes syntax errors, and closes/reopens it. Provide reproducible connection instructions without requiring a custom VS Code extension. Unicode positions are correct; stale work is discarded; the LSP output matches CLI output for identical text under the same built-in policy.

## Evidence and completion

Implemented `internal/lsp` with bounded framing, one state owner, one formatting
worker, serialized output, lifecycle, cancellation, transactional synchronization,
UTF-16 positions, generation checks and push diagnostics. No document URI is read
or written as a filesystem file. The [batch contract](first-source-batch.md)
records guards, synchronization quarantine and scope.

Whole-module build/vet and package build/vet passed. Independent source review
closed a Unicode diagnostic-endpoint session failure and unbounded languageId
retention: diagnostic spans expand to scalar boundaries; metadata is bounded.
Additional M04 integration reuses the shared formatting/validation path and
bounded parse caches; generation checks precede cache/output publication.

Controlled manual stdio observations on2026-11-17: initialize advertises only
implemented UTF-16/sync/format capabilities; unsaved17-byte JSON returns the CLI's
text with one full-document edit; editor tabSize8/99 and insertSpacesfalse still
use built-in policy. Sequential edits after emoji produce count42 with end
character21. CRLF full replacement ends at line3/character0 and printsLF. Invalid
escape `"\u00é"` publishes character5:6 and no edits without closing the session.
Invalid ranges quarantine, full replacement restores operation; close/reopen
version1 works. Excluded URI gets no edits. A canceled large request gets-32800;
an obsolete request gets[] followed by current-version output. Shutdown returns
null and exits0. These are observations, not automated protection or acceptance.

Use the [step-by-step guide](../../verification/overnight-2026-11-17.md) and manual
client for verification. The overnight run may proceed across slices under the
new source authorization; manual acceptance remains pending. No automated tests
were added/modified/run while the existing test gate remains in effect.

Before requesting acceptance, record exact manual commands/editor steps, expected results, the identifiable source snapshot, build/static-check evidence, and known limitations here. After explicit batch acceptance, add and run focused unit and functional tests for meaningful accepted behavior and failure cases; record results here.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
