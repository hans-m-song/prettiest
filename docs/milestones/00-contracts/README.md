# M00: Agree compatibility and architecture

Agree the contracts and architecture; prepare the first source batch for separate approval.

- Priority: P0.
- Proposed order: 1.
- Milestone dependencies: none.
- Plan status: complete; both documentation tasks accepted on 2026-11-16. Source implementation remains unapproved.
- Completion: accepted contracts/design artifacts and an explicit first implementation batch prepared for approval. Source builds and automated behavioral tests are not applicable to this planning-only milestone. No source implementation is authorized by completing it.

## Tasks

- [M00-T01: Define compatibility and integration contracts](M00-T01-compatibility-contracts.md)
- [M00-T02: Validate the Go parser design](M00-T02-parser-design.md)

## Review packet

- [Product, JSON, malformed-input, defaults-only and CLI/LSP contracts](contracts.md).
- [Compiler/runtime translation map, grammar inventory, ownership and limits](parser-design.md).
- [Immutable upstream references and provenance](upstream-sources.md).
- [Proposed B01–B03 source batches](first-source-batches.md).
- [Independent review and correction record](review.md).

Accepted design snapshot: `M00-2026-11-16-20d178c3`. SHA-256 `20d178c30f316fc0e00376e73c7325385830cd1e6e3fb2229a852bf3bf316202` over contracts.md, first-source-batches.md, parser-design.md and upstream-sources.md, sorted by filename; each contributes filename + NUL + contents + NUL. Task/status/review files are outside this digest to avoid self-reference.

Acceptance-record SHA-256 at documentation commit `f18df11`: `df468974f1127f4e1f721d749f0c3921c516f5bfc34413caf0c6eb9164baa180` (same four-file method; includes acceptance-status updates). Subsequent B01 authorization/progress updates in first-source-batches.md change the working-file digest; the accepted design snapshot remains the historical acceptance reference above.

Acceptance: the user accepted both tasks after the walkthrough and open-question resolution on 2026-11-16, then requested a README and documentation check-in. The design snapshot above identifies the reviewed content before administrative acceptance-status updates. B01 source approval is a separate gate; accepting M00 does not start implementation automatically.

Apply the [batch gates](../../roadmap.md#ordering-and-gates). Task files own detailed status and evidence.

[Back to roadmap](../../roadmap.md)
