# Decision register

Updated: 2026-11-16. This file retains the former open-question IDs so task references remain stable. The user delegated remaining choices to the recommendations or upstream behavior. Initial policy questions are now resolved; M00 documentation/design was accepted on 2026-11-16; implementation evidence and source approval remain separate.

[Canonical decisions](decisions.md) owns agreed direction. The [M00 contract](milestones/00-contracts/contracts.md) specifies operational details.

| ID | Selected policy | Authority / rationale |
| --- | --- | --- |
| Q01 | Start from pinned Prettier defaults, then evolve deliberately. No perpetual exact output compatibility. | D06; explicit user direction |
| Q02 | Idiomatic Go port of pinned Tree-sitter implementation; grammar.json first; record necessary deltas. Function-based authoring/EBNF later if useful. | D02/D03/D13; upstream semantics before redesign |
| Q03 | Parse malformed input tolerantly; formatting returns original bytes and diagnostics, with no writes or LSP edits. Partial formatting is deferred. | D08; simpler recommendation and Prettier's conservative error-formatting principle. Identity stdout is our wrapper choice. |
| Q04 | Use shared built-in defaults, adjusted in source. Defer configuration files, style overrides and custom exclusion patterns. Preserve input selection and built-in exclusions. | D07; latest explicit user simplification supersedes the previous native-file recommendation |
| Q05 | Initial TypeScript excludes TSX; track TSX separately. | D05; explicit user direction |
| Q06 | Keep tree inspection/internal interfaces; defer general query-language compatibility and stable public Go API guarantees. M04-T02 is P2 and does not gate M04/M06. | D14; avoid optional syntax tooling blocking the formatter release |
| Q07 | Capture reproducible startup/throughput/memory baselines after accepted JSON support; profile before optimization. Select numerical goals from evidence rather than promise an arbitrary speedup. | D14; M01-T03 owns early baseline, M06-T01 owns final measurement/tuning |
| Q08 | First release targets macOS arm64, the verified local platform. Other platforms, browser-only operation and VS Code binary distribution are later scope. | D14; local uname inspection returned Darwin / arm64 on 2026-11-16 |
| Q09 | Diagnose json input against RFC 8259 while retaining tolerant Tree-sitter parsing. Preserve invalid source; no implicit JSONC/JSON5/JSON Lines mode. | D14; grammar acceptance alone is not a JSON validity contract |

## What is still unknown

These are evidence/design tasks, not unanswered initial policy choices:

- Whether the Go compiler/runtime achieves the specified correctness and supported-grammar behavior.
- Observed recovery trees, incremental equivalence, Unicode behavior, effective resource limits and measured performance.
- Numerical performance targets grounded in an accepted implementation's baseline.
- Details of deferred capabilities when they are explicitly resumed.

The [M00 review packet](milestones/00-contracts/README.md#review-packet) records current artifacts and snapshot. The user separately accepted the complete M00 documentation tasks on 2026-11-16. Source implementation is not approved by that acceptance.
