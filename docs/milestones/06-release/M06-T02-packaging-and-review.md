# M06-T02: Package and review the release candidate

- Status: proposed.
- Priority: P1.
- Dependencies: M06-T01; also subject to the milestone gates.
- Implementation approval: pending.
- User acceptance: pending.
- Automated test phase: pending user acceptance of the approved batch.

## Outcome

Approved platforms receive a self-contained CLI/LSP binary with local documentation. VS Code packaging is deferred to M05.

## Scope

Apply Q08's selected macOS arm64 release scope; package built-in languages/scanners/rules, include source/license attribution, document CLI and generic LSP-stdio setup, and make grammar generation/release inputs reproducible. Query compatibility, other platforms and VS Code distribution are deferred. Reconcile task acceptance and focused tests, assess justified broader regression/fuzz coverage, and remove temporary scaffolding.

## User verification

User installs the release candidate on approved platforms and verifies CLI and generic LSP-stdio workflows. No VS Code extension is required. The applicable CLI/LSP compatibility matrix, measured results, known limits, and all task states match the exact candidate. Release/publishing approval remains separate from building the candidate.

## Evidence and completion

No implementation, build/static-check results, user acceptance, or automated test results exist yet.

Before requesting acceptance, record exact manual commands/editor steps, expected results, the identifiable source snapshot, build/static-check evidence, and known limitations here. After explicit batch acceptance, add and run focused unit and functional tests for meaningful accepted behavior and failure cases; record results here.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
