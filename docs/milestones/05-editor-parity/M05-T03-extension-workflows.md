# M05-T03: Complete VS Code commands and parity review

- Status: deferred by user until VS Code delivery is prioritized.
- Priority: P2.
- Dependencies: M05-T01, M05-T02; also subject to the milestone gates.
- Implementation approval: pending.
- User acceptance: pending.
- Automated test phase: pending user acceptance of the approved batch.

## Outcome

The extension supplies the agreed Prettier-like workflow, with every baseline feature accounted for.

## Scope

Add format code actions on save, force-format commands, status/error visibility, and the supported remote-workspace behavior. A create-config command applies only if a later configuration feature is explicitly approved; it is not required by the initial fixed-defaults product. Review the pinned extension manifest and documentation feature by feature. Explicitly record differences for configuration features, npm modules/plugins, executable config, unsupported languages, browser-only environments, or other unapproved items.

## User verification

User verifies command palette actions, default formatter selection, format-on-save/code actions without duplicate edits, and the approved workspace environments. The final parity matrix marks each feature accepted, deferred, or intentionally different; it does not claim unrestricted parity.

## Evidence and completion

No implementation, build/static-check results, user acceptance, or automated test results exist yet.

Before requesting acceptance, record exact manual commands/editor steps, expected results, the identifiable source snapshot, build/static-check evidence, and known limitations here. After explicit batch acceptance, add and run focused unit and functional tests for meaningful accepted behavior and failure cases; record results here.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
