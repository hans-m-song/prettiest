# M05-T02: Review deferred settings and exclusion workflows

- Status: deferred by user until VS Code delivery is prioritized.
- Priority: P2.
- Dependencies: M02-T03, M03-T03; also subject to the milestone gates.
- Implementation approval: pending.
- User acceptance: pending.
- Automated test phase: pending user acceptance of the approved batch.

## Outcome

The later editor integration has an explicit supported-policy matrix without assuming a configuration system exists.

## Scope

When this deferred task is resumed, first decide whether a concrete use case justifies configuration or style overrides under D07. The initial product has fixed defaults, built-in exclusions and no native config schema to integrate. File associations, custom exclusion patterns, EditorConfig, config paths, require-config and pragmas are optional later scope requiring explicit approval. Reproduce useful editor workflows without silently creating a configuration compatibility layer. Forced formatting bypasses exclusions; invalid source remains unchanged with diagnostics and no edits.

## User verification

User verifies built-in defaults, excluded files, untitled buffers, workspace context and forced formatting through the later integration. Only separately approved settings/configuration features receive additional acceptance scenarios. Equivalent CLI/LSP/editor requests follow the same selected policy.

## Evidence and completion

No implementation, build/static-check results, user acceptance, or automated test results exist yet.

Before requesting acceptance, record exact manual commands/editor steps, expected results, the identifiable source snapshot, build/static-check evidence, and known limitations here. After explicit batch acceptance, add and run focused unit and functional tests for meaningful accepted behavior and failure cases; record results here.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
