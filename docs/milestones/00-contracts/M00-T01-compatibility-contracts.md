# M00-T01: Define compatibility and integration contracts

- Status: complete.
- Priority: P0.
- Dependencies: none; also subject to the milestone gates.
- Planning execution approval: user authorized M00 on 2026-11-16; source implementation approval remains pending.
- User acceptance: accepted on 2026-11-16 after the M00 walkthrough and open-question resolution; accepted design snapshot M00-2026-11-16-20d178c3.
- Source build/test phase: not applicable; this task produces planning documents only.

## Outcome

Turn the discussion into explicit contracts for grammar input, formatting output, malformed files, fixed defaults/input policy, and the prettier-vscode parity target.

## Scope

Apply D01–D14 in docs/decisions.md. Apply Q03's adopted identity-output-plus-diagnostics policy for malformed formatting, with Tree-sitter recovery retained for parsing. Partial formatting is deferred. Pin an initial Prettier defaults reference and upstream Tree-sitter sources; specify the shared built-in defaults and input-selection/exclusion behavior, with configuration files/style overrides deferred; list required CLI and LSP-stdio workflows. Formatting may evolve independently; Prettier config compatibility and TSX are outside initial scope. Record the VS Code parity reference for later without making it an initial delivery gate.

Apply Q09's adopted RFC 8259 validity/diagnostic contract separately from tolerant recovery, including empty input, multiple root values, comments and permissive lexical forms. Tree-sitter grammar acceptance is not by itself a standards-validity check. Do not infer either strict rejection or JSONC support from the chosen grammar.

## User verification

User reviews the contracts and identifies exactly which JSON CLI outcomes constitute the first usable delivery and which LSP-stdio outcomes follow. VS Code acceptance is deferred.

## Evidence and completion

Prepared [contracts](contracts.md), [source pins](upstream-sources.md) and [source-batch proposal](first-source-batches.md) under snapshot `M00-2026-11-16-20d178c3` (full digest in the milestone README). Product-contract review found two P2 ambiguities; both were corrected and independently rechecked. See [review evidence](review.md).

Manual review: check the valid/malformed JSON examples, diagnostic/emission distinction, built-in defaults/exclusions, and CLI status/stdio behavior. Open policy choices have been resolved by user delegation; the user accepted this documentation task on 2026-11-16. No source implementation, source builds or behavioral tests were performed.

Acceptance evidence includes the exact document snapshot, primary references, concrete examples, documentation checks, and remaining design limits in this task and the review packet. The accepted documentation task is complete; obtain separate approval for the first source batch. No unit or functional tests are required for this documentation-only task.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
