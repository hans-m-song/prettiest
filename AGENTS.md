# Prettiest agent instructions

These project instructions supplement the user's cardinal rules. Current user instructions take precedence.

## Implementation principles

**Preserve the scoped upstream algorithms and observable behavior; express them idiomatically in Go.**

- Use pinned Tree-sitter sources for grammar semantics, table generation, contextual lexing, recovery and incremental reuse. Use pinned Prettier sources for language printing, layout documents, grouping, line breaking and initial defaults.
- Adapt representations, ownership, storage, errors, cancellation and package interfaces to Go. Preserve semantic invariants through those changes. Do not mechanically reproduce C reference counting, Rust ownership machinery or JavaScript object models.
- Keep the algorithms close to upstream initially. Treat changes to parsing, recovery, lexical semantics or formatting decisions as behavioral changes, not incidental Go refactoring. Record the reason and expected effect of each deliberate difference.
- Map translated modules to upstream paths and commits, preserve required notices, and record grammar/data provenance. Reject unsupported grammar constructs explicitly rather than silently approximate them.
- Establish correctness through the approved batch's observable outcomes before optimization. After user acceptance, add focused regression and upstream-comparison tests for the supported scope. Intentional differences belong in the comparison contract; exact perpetual Prettier output or full Tree-sitter API/ABI compatibility is not implied.
- Profile representative workloads before changing algorithms or optimizing storage. Report startup, throughput, memory and edit latency separately. Go alone is not evidence of a speedup.
- Keep new project behavior separate from the core port. Partial formatting inside malformed documents is an extension: Tree-sitter supplies recovery trees and Prettier supplies printing behavior, but neither specifies our combined protected-region policy. Scope and approve that feature explicitly; neither introduce it nor discard it under the label of upstream parity.
- Current delegated policy defers that extension: parse malformed input for inspection/diagnostics, preserve its full original content when formatting, and produce no writes/LSP edits. Query-language/public API compatibility is also deferred and must not gate CLI/LSP delivery. Revisit these only as explicit later scope.
- Initial formatting uses shared built-in defaults, adjusted in source. Configuration files, discovery/merging, style-override flags/client settings and custom ignore patterns are deferred. Keep input selection, built-in exclusions and safe writes independent of that deferral.
- Prefer small packages, clear interfaces and simple implementations. Add abstractions when concrete supported behavior needs them; preserve the algorithmic detail required for correctness.

## Where to start

- Before planning or implementing a task, read [canonical decisions](docs/decisions.md), the relevant [roadmap task](docs/roadmap.md), and [.agents/handoff.md](.agents/handoff.md). Task files own status and acceptance evidence.
- For compiler/parser/scanner/tree changes, read the [M00 source map and staged coverage](docs/milestones/00-contracts/parser-design.md) and [source pins](docs/milestones/00-contracts/upstream-sources.md). Distinguish proposed contracts from user-accepted behavior.
- For formatter/configuration/CLI/LSP changes, read the [product contracts](docs/milestones/00-contracts/contracts.md). Explicitly identify any new behavior beyond the upstream reference.
- For the first source batches, read [B01–B03](docs/milestones/00-contracts/first-source-batches.md). Design approval, source approval and user acceptance are separate gates.

## Working gates

Obtain approval for a bounded source batch. Complete its implementation and build/static checks before presenting it for user verification. Add, modify or run automated tests only after explicit user acceptance of the batch. Documentation-only batches use document checks and review; source builds and behavioral tests are inapplicable.

Inspect repository state before editing and preserve unrelated work. Ask explicit permission before reading environment variables, credentials, sensitive personal information or the user's protected paths: `.env*`, `.aws`, `.gcp`, `.oci`, `.config`, `.ssh`, and `secrets.yaml`.

Keep planning and task tracking in local Markdown. Only the main agent updates `.agents/log.md` and `.agents/handoff.md`. Use the project-workflow skill for substantial work; read delegated-implementation before dispatching bounded parallel or independent-review work. Build/test success and agent review do not establish user acceptance.
