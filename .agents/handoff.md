# Current handoff

Updated: 2026-11-16.

## Current phase

M00 and both documentation tasks were accepted on 2026-11-16. The user requested a concise README and local documentation check-in. Reviewed snapshots 20d178c3/f3e06ac9 identify the accepted plan before administrative status/EOF-whitespace updates; current accepted-record digest df468974 is recorded in the M00 README. Source implementation remains unapproved. Delivery order is CLI first, then LSP over stdio; VS Code is deferred. This checkpoint accompanies the documentation check-in after initial commit 57a6055; use Git HEAD for its commit identity. The pre-existing LICENSE is preserved.

Canonical decisions live in docs/decisions.md. The latest D07 supersedes native-file recommendations: use built-in defaults adjusted in source, no initial config discovery/merging, style overrides or custom glob engine. M02-T03 is now shared-defaults.md with its ID preserved. D08 combines tolerant parsing with unchanged invalid-input formatting; partial formatting is deferred. Q09 selects RFC8259 diagnostics. Queries/public API guarantees are deferred outside release gates; initial platform is macOS arm64; performance is measured before numerical goals.

## Records

- [Roadmap](../docs/roadmap.md): milestone index and batch gates.
- [Tasks](../docs/milestones/): authoritative per-task scope, status and acceptance criteria.
- [Overview](../docs/overview.md): discussion direction and primary references.
- [Structure](../docs/structure.md): proposed module responsibilities.
- [Decision register](../docs/open-questions.md): selected answers to former open questions and remaining evidence work.
- [Canonical decisions](../docs/decisions.md): authoritative agreed direction and limits.
- [Independent review](../docs/reviews/2026-11-16-roadmap-review.md): R01/R02 findings, dispositions and readiness limits.
- [M00 packet](../docs/milestones/00-contracts/README.md): contracts, parser design, pins, source-batch proposal and new review evidence.
- [Root AGENTS.md](../AGENTS.md): implementation principles and working gates; core source tasks link to this guidance.
- [Final re-review](../docs/reviews/2026-11-16-final-plan-review.md): fresh audit complete, P2 correction independently verified, final snapshots and readiness limits recorded.

## Evidence and limits

M00 is accepted and complete. Documentation checks passed for 41 Markdown files and 18 task records, including links/headings, references and complete M00 task states. EOF whitespace was normalized for check-in; the current four-artifact digest is df468974. Earlier independent review's P2 TypeScript acceptance-boundary issue was corrected and independently verified. Go correctness/performance remain unproven. No source was vendored, and no production code/builds/product tests or upstream binary execution occurred. Documentation/review checks are not functional product evidence.

## Next action

Next delivery work is B01 (grammar-to-valid-tree inspection), requiring separate source approval. B02/B03 follow their own gates. Do not reopen accepted M00 choices without a concrete conflict. Use /Library/Developer/CommandLineTools/usr/bin/git directly; metadata writes require sandbox escalation in this environment. The commit itself is the durable revision reference; no self-referential commit hash is recorded here.

Only the main agent updates this handoff and log.
