# M07-T08: Format JavaScript with JSX

- Status: proposed; no source approval or JavaScript runtime/formatter evidence.
- Outcome: format a declared JavaScript-with-JSX syntax subset through CLI and LSP.
- Dependencies: shared compiler/runtime preflight and supported JavaScript syntax/printer; pin JSX grammar and formatter references with notices first.

## Scope

Support JSX syntax in JavaScript source with explicit grammar coverage and printer behavior. This task does not imply complete JavaScript support, TypeScript support, TSX, or `.tsx` selection. Do not infer format support from existing TypeScript frontend work: at source `6c616f0` full TypeScript compilation, scanner/runtime, and formatter remain incomplete. Pin compatible references and record any unsupported construct explicitly.

Keep fixed built-in policy, no plugins/config discovery, and whole-document preservation for malformed input.

## Manual verification and status

Verify JSX elements/fragments, attributes, expressions, adjacent JavaScript, malformed input, stable output, and CLI/LSP parity. Record pins, exact cases, checks, and limitations before acceptance. No implementation or acceptance evidence exists; tests follow only after acceptance.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
