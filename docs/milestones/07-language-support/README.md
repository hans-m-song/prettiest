# M07: Expand built-in language support

**Reconciled status, 3 December 2026.** Closed for the accepted Go formatting and struct-tag alignment baseline (T01 and T11). Remaining formatter and lint slices continue in M09. Cross-language editor intelligence belongs to M08. [Follow-up register](../09-follow-ups/README.md)

## Original scope and evidence

Add the requested built-in formatters while retaining the accepted parser, CLI, LSP, and malformed-input policies. This is a proposed plan; it does not approve source work or establish feasibility. The available source snapshot is `6c616f004d32334d7b3b8c0bbc4192f19c6e1a36` (2026-11-17), and the available slices were accepted on 2026-11-17.

- Priority: P1 (requested language expansion; release-order relative to M04/M06 remains unresolved).
- Proposed order: after accepted shared compiler/runtime preflight; individual dependencies below govern execution.
- Status: scoped Go formatting and tag alignment are accepted and protected; remaining language batches require grammar/reference audits and bounded plans.
- Shared constraints: retain M00's own Go CST direction, no Tree-sitter runtime embedding, plugins, dynamic grammar execution, or configuration discovery. Preserve CLI/LSP shared built-in policy, and preserve malformed documents in full with diagnostics and no writes/edits. Do not infer formatter support from grammar compilation or partial frontend coverage.
- Completion: each scoped task is implemented, manually verified, user accepted, and protected after acceptance under the project's batch gates. No complete TypeScript or TSX support is implied.

## Proposed task order

| Order | Task | Dependency | Status |
| --- | --- | --- | --- |
| 1 | [T01 Go formatting](M07-T01-go-format.md) | M02 | Complete for scoped formatter |
| 1a | [T11 Go struct-tag alignment](M07-T11-go-tag-alignment.md) | T01 | Complete for scoped columns/cleanup |
| 2 | [T02 TOML](M07-T02-toml.md) | Shared compiler/runtime preflight | Proposed |
| 3 | [T03 CSS](M07-T03-css.md) | Shared compiler/runtime preflight | Proposed |
| 4 | [T04 HTML](M07-T04-html.md) | Shared compiler/runtime preflight | Proposed |
| 5 | [T05 Markdown host](M07-T05-markdown-host.md) | T03, T04; shared compiler/runtime preflight | Proposed |
| 6 | [T06 Markdown fenced code](M07-T06-markdown-fences.md) | T05 and each delegated formatter | Proposed |
| 7 | [T07 YAML](M07-T07-yaml.md) | Shared compiler/runtime preflight | Proposed |
| 8 | [T08 JSX](M07-T08-jsx.md) | Shared compiler/runtime preflight; supported JavaScript subset required | Proposed |
| 9 | [T09 Swift](M07-T09-swift.md) | Shared compiler/runtime preflight; pin Swift reference first | Proposed |
| 10 | [T10 Go CST](M07-T10-go-cst.md) | M00 compiler/runtime; separate from T01 | Proposed |

The sequence is a planning proposal, not evidence that tasks are feasible or approved. The shared preflight is a gate to scope claims and source pins, not a new promise of compiler completeness. T08 covers JavaScript with JSX syntax only; TSX remains deferred. Markdown host layout and embedded formatting are separate tasks. M03's current TypeScript frontend slices at `6c616f0` do not establish full TypeScript grammar, runtime, or formatter support.

## Gates and references

Use the [roadmap batch gates](../../roadmap.md#ordering-and-gates) and [upstream-port principles](../../../AGENTS.md#implementation-principles). Maintain source pins and notices before substantial translation. Where no accepted Prettier formatter exists for a requested syntax, define and approve a behavior baseline rather than inventing an upstream style claim. Record source evidence and manual observations per task; only user acceptance advances its status.

[Back to roadmap](../../roadmap.md)
