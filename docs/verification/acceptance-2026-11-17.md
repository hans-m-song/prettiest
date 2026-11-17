# Acceptance and protection — 2026-11-17

The user accepted the available overnight slices: “For now let's consider it passed”
and requested more language support while continuing real-world verification.

Accepted source: `6c616f004d32334d7b3b8c0bbc4192f19c6e1a36`.
The delivered executable and source identities are in the delivery record.
Acceptance covers implemented M02, M03 compiler foundations, JSON M04 and M06
candidate tooling/artifact. It does not complete unfinished TypeScript,
scanner-aware incremental or broader release work.

Focused protection adds 17 test functions across five files covering LSP framing,
UTF-16 changes, lifecycle/formatting/errors/quarantine/cancel/stale behavior;
incremental fresh equivalence and immutable snapshots; precedence/aliases/cycles/
Accept and counted regex bounds. Full `go test ./...` passed before new language
source work. All 99 original manifest source inputs remain hash-identical.
No production defects or production changes occurred in this protection phase.

Broader real-world/editor/fuzz/stress coverage remains separate. The tests do not
prove complete LSP, grammar or formatting conformance.

The user separately approved Go formatting first through the standard library,
with CLI/LSP and conservative parser-error behavior; Go CST inspection and
incremental parsing remain separate. New Go implementation uses build/static
checks only until that batch is accepted.
