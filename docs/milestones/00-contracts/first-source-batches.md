# First source batches

Status: M00 is accepted; B01/B02/B03 are accepted/protected. M01 is complete as of 2026-11-17, including its initial baseline. [M00 contracts](contracts.md), [parser design](parser-design.md) and [source pins](upstream-sources.md) remain the accepted design references for dependent source work.

## Why split M01

The source inventory makes the risk concrete: even JSON requires grammar normalization, lexical automata, parse-table generation and a table runtime; tolerant recovery adds candidate-stack behavior. M01 remains the first usable formatting milestone, but splitting its three existing tasks into separate batches gives the user an observable checkpoint before layering recovery and formatting on the compiler.

No milestone/task IDs or outcomes are removed. M00 acceptance does not approve B01 automatically. Each source batch receives explicit approval, completes its scoped behavior, is manually accepted, then receives focused automated protection.

| Batch | Existing task | Observable result | Prerequisite |
| --- | --- | --- | --- |
| B01 | M01-T01 | Reproducible grammar generation and built-in JSON tree inspection for valid input | Accepted M00 artifacts plus explicit B01 source approval |
| B02 | M01-T02 | Useful recovered JSON trees and diagnostics for damaged input | Accepted/protected B01 plus B02 approval |
| B03 | M01-T03 | JSON formatting/check/write/stdin, built-in defaults/exclusions and unchanged malformed-input behavior | Accepted/protected B02 plus B03 approval |

## B01: build the grammar-to-tree path

Include:

- A Go module, compiler command, build-time grammar input/provenance and required upstream notices.
- The 12 observed JSON rule forms and required metadata; explicit diagnostics for unsupported constructs.
- The recorded exponent-plus grammar delta, without silently changing Unicode digit/whitespace semantics.
- Grammar normalization, lexer/table generation, fields/names/supertypes and deterministic Go output.
- A valid-input table runtime and immutable source/tree view sufficient to inspect nested JSON, field labels, named/anonymous tokens and byte/point spans.
- A built-in JSON registry and a CLI inspection command. No dynamic grammar evaluation/loading.
- Explicit source/table/work guards and failure results. Malformed input can report unsupported recovery in this batch; it must not be advertised as the completed tolerant parser.

Proposed source ownership/modules for a later implementation dispatch:

| Area | Proposed location |
| --- | --- |
| Build-time compiler and command | internal/grammar, internal/generate, cmd/grammar-gen |
| Runtime/tree | internal/parse, internal/syntax |
| JSON grammar/provenance and built-in tables | grammars/json, internal/languages/json |
| CLI | cmd/prettiest |
| Source notices | third_party notices and per-file provenance where material is translated |

These paths are now used by B01. Main agent owns shared interfaces and integration; bounded delegation follows the approved contracts. The initial Go toolchain is 1.27.1 darwin/arm64.

B01 manual verification:

1. Generate from the same checked-in grammar twice and compare output digests.
2. Build the CLI without running tests.
3. Inspect `{"a":[1e+2,{"b":true}],"a":null}` and confirm both a members, value/key fields, nesting, token spans and raw source slices survive.
4. Inspect a scalar and a Unicode-containing string; compare source byte offsets with tree points.
5. Supply an unsupported grammar construct to the development generator and confirm a rule-local diagnostic rather than silent omission.
6. Confirm the built application needs no grammar files, C runtime, JavaScript runtime or network to inspect JSON.

Before acceptance, provide exact commands and an identifiable source snapshot. After B01 is explicitly accepted, add/run focused tests covering the accepted generator determinism, valid-tree representation and explicit unsupported-feature failures. Recovery, formatter output and editor workflows do not become accepted by inference.

## B02 and B03 boundaries

B02 translates candidate stacks, error-cost ordering, missing/error metadata and progress/limits; it exposes inspection of recovery without altering source. It must demonstrate the pinned recovery approach rather than replace it with the first repair candidate.

B03 implements the accepted JSON-validity pass, layout/width behavior, unchanged invalid-input output, CLI/file handling and shared built-in defaults. The post-acceptance M01 performance baseline belongs to B03/M01-T03. Parser validity and formatter validity must remain distinct.

LSP begins in M02 after the usable JSON CLI is accepted/protected. The VS Code extension remains deferred. Query language/public API support is deferred and cannot gate the CLI/LSP release. The initial release targets macOS arm64; other platforms and VS Code binary distribution remain later scope. Performance policy is to establish reproducible baselines before choosing numerical speed targets.

## Current authorization

B01's [accepted implementation and focused protection](../01-json-cli/M01-T01-grammar-compilation.md) are committed as be264ff. The user authorized and accepted [B02](../01-json-cli/M01-T02-fault-tolerant-parsing.md) on 2026-11-16; its focused protection is committed as bef237b. The user then authorized [B03](../01-json-cli/M01-T03-formatting-cli.md) with "Go ahead" and accepted B03-16548355 on 2026-11-17 with "lgtm". Focused protection and the initial performance baseline are complete. M02 requires separate source authorization.
