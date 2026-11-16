# M01-T03: Format and check JSON files

- Status: proposed.
- Priority: P0.
- Dependencies: M01-T02; also subject to the milestone gates.
- Implementation approval: pending.
- User acceptance: pending.
- Automated test phase: pending user acceptance of the approved batch.

## Outcome

A usable CLI formats stdin/files, checks formatting, and optionally writes changes.

## Scope

Follow the [upstream-port implementation principles](../../../AGENTS.md#implementation-principles); record behavioral differences separately from Go representation changes.

Implement the shared layout renderer, JSON formatting rules starting from the pinned Prettier defaults baseline, shared built-in indentation/width/newline defaults, language detection/override, and built-in exclusions under Q04, documented exit codes, and safe file writes. The CLI must work independently; no config discovery, custom ignore patterns or style-override flags are included. Preserve member order and duplicate keys; number/string normalization follows our initial Q01 style contract. Prettier config compatibility is not required. Malformed-file policy follows Q03: emit original bytes plus diagnostics, make no writes, and defer partial formatting.

Apply Q09's JSON dialect/validation contract separately from parser recovery; grammar-accepted comments, empty input or multiple roots cannot be classified using ERROR/MISSING nodes alone.

## User verification

User runs the documented stdin, stdout, check, and write workflows on representative files. Repeated formatting is stable; built-in defaults and exclusions work without launching an LSP server; check leaves files untouched; invalid input follows the agreed policy; write failure does not truncate the original.

## Evidence and completion

No implementation, build/static-check results, user acceptance, or automated test results exist yet.

Before requesting acceptance, record exact manual commands/editor steps, expected results, the identifiable source snapshot, build/static-check evidence, and known limitations here. After explicit batch acceptance, add and run focused unit and functional tests for meaningful accepted behavior and failure cases; record results here.

This task owns the initial Q07 performance baseline during M01's post-acceptance phase. Record the accepted binary/source snapshot, hardware, pinned reference tool, representative inputs, built-in policy version, reproducible commands, startup/throughput/memory measurements and output differences. This lightweight baseline is eligible immediately after M01 acceptance and does not wait for M06; later tuning and final comparisons remain in M06-T01.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
