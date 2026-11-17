# M06-T02: Package and review the release candidate

- Status: standalone JSON candidate packaged and independently verified; broader release remains incomplete.
- Priority: P1.
- Dependencies: M06-T01; also subject to the milestone gates.
- Implementation approval: user authorized unsupervised M06 work on2026-11-17, bounded to04:00Brisbane.
- User acceptance: implemented overnight scope accepted on 2026-11-17 at `6c616f0`; unfinished parent scope remains open.
- Protection: focused tests for accepted parser/LSP/compiler behavior pass; see [acceptance record](../../verification/acceptance-2026-11-17.md).

## Outcome

Approved platforms receive a self-contained CLI/LSP binary with local documentation. VS Code packaging is deferred to M05.

## Scope

Apply Q08's selected macOS arm64 release scope; package built-in languages/scanners/rules, include source/license attribution, document CLI and generic LSP-stdio setup, and make grammar generation/release inputs reproducible. Query compatibility, other platforms and VS Code distribution are deferred. Reconcile task acceptance and focused tests, assess justified broader regression/fuzz coverage, and remove temporary scaffolding.

## User verification

### Build location update — D20, 2026-11-17

All future verified builds go under repository `bin/`. The packager defaults to
that directory; explicit versioned package paths should also stay under bin.
After source/build/static/manual/artifact checks, promote the verified package
executable byte-identically to `bin/prettiest`. Preserve any prior executable
under `bin/archive/` before replacement. Do not promote an unchecked build or
confuse checked candidate delivery with user acceptance. Historical dist paths
below remain evidence for their original versions and are not relocated.

User installs the release candidate on approved platforms and verifies CLI and generic LSP-stdio workflows. No VS Code extension is required. The applicable CLI/LSP compatibility matrix, measured results, known limits, and all task states match the exact candidate. Release/publishing approval remains separate from building the candidate.

## Evidence and completion

`scripts/package-candidate.py` builds an offline macOS arm64 standalone binary
and packages exact source/binary hashes, build settings, notices, local guide and
optional manual LSP helper. Archive paths are sorted with normalized ownership,
modes and timestamps. Prior outputs are preserved unless explicitly replaced;
replacement retains the old directory intact as a backup.
The archive contains `PAYLOAD-SHA256SUMS` for extracted-file verification;
outer `SHA256SUMS` additionally covers the archive. Neither list hashes itself.
Delivery review corrected package-vs-checkout executable paths and added explicit
measurement reproduction steps in the guide.

Independent review corrected four issues: unrecorded inherited Go settings,
omitted symlink/nonregular source inputs, deletion of additions in an old package,
and default dist output affecting Git dirty state. Forced Go settings/unsets are
recorded; source hashing rejects unsupported entries; dist is ignored. Source
review and AST/help checks pass. A preliminary package built and checksum/archive/
Mach-O arm64 checks passed; it is not the final source/guide snapshot.

The final `6c616f0` package was built from a clean detached checkout. Independent
inspection verified all 99 source hashes, manifest/binary/guide/helper identities,
inner and outer checksum coverage, safe normalized archive contents and arm64
build settings. A manual walkthrough of the extracted archive outside the source
checkout covered CLI formatting/check/write, invalid-write preservation, Unicode
LSP changes, damaged input/repair, shutdown and reuse counters. See the local
[delivery record](../../verification/delivery-2026-11-17.md).
The final compiler addition preserves the measured/manual-walkthrough CLI/LSP
binary byte-for-byte; archive/source identities are verified separately.

Full M06 completion depends on unfinished TypeScript/scanner-aware incremental
coverage and broader release validation. No external installation, publication
or remote push is authorized or performed. Final artifact steps will be in the
[verification guide](../../verification/overnight-2026-11-17.md).

Before requesting acceptance, record exact manual commands/editor steps, expected results, the identifiable source snapshot, build/static-check evidence, and known limitations here. After explicit batch acceptance, add and run focused unit and functional tests for meaningful accepted behavior and failure cases; record results here.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
