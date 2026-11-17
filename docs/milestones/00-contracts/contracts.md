# M00-T01 — Product and integration contracts

Status: **accepted on 2026-11-16 as part of completed M00**. Prepared 2026-11-16 under the user's authorization to continue M00. This document specifies a reviewable first implementation batch; it does not authorize source implementation. [Canonical decisions](../../decisions.md) take precedence. References are pinned in [upstream sources](upstream-sources.md).

## Delivery and compatibility

M01 delivers the standalone JSON CLI. M02 adds LSP over stdio using the same engine and built-in defaults. TypeScript follows; TSX, Python, Swift and the dedicated VS Code extension are outside the initial batch.

The grammar compiler/runtime is a Go translation based on pinned Tree-sitter sources. It accepts the supported Tree-sitter grammar JSON representation; neither generated C ABI compatibility nor the execution of grammar.js is required. Grammars, scanners and formatting rules are compiled into the binary.

Prettier 3.10.1 with the explicit `json` parser is the starting formatting reference, not a perpetual byte-for-byte oracle. Do not infer Prettier's special filename/parser selection (such as json-stringify for some package files), configuration support, plugins or all-language options.

## JSON validity is separate from tolerant parsing — Q09 resolution

The selected `json` language mode diagnoses input against RFC 8259 syntax: a single value, with JSON whitespace around it. Scalars are supported. Duplicate object members remain in order and are not merged or sorted. Numeric values are not converted through floating-point storage to format them.

Parsing remains tolerant: invalid JSON still receives a recovered tree and diagnostics. Validity does not depend solely on ERROR/MISSING flags. The pinned upstream grammar permits comments, multiple root values, and some nonstandard lexical forms. A validator over source-backed tokens/tree spans reports these independently.

| Input class | Proposed diagnosis | Formatting behavior |
| --- | --- | --- |
| Single valid object, array or scalar | No syntax/dialect error | Normal formatting |
| Duplicate member names | No syntax error solely for duplication | Keep every member in original order |
| Empty or whitespace-only input | Missing JSON value | Preserve original input; no invented value |
| Multiple root values | Multiple JSON values | Preserve the whole document |
| Comments | Unsupported JSON comment | Preserve the entire document |
| Trailing comma, missing separator/value/delimiter | JSON syntax error | Unchanged document plus diagnostics |
| Invalid number/string lexeme, raw controls or non-JSON whitespace | JSON lexical error | Preserve the entire document; never normalize it into valid data |
| Invalid UTF-8, or a leading BOM | Encoding diagnostic | Preserve the whole document; no encoding conversion or BOM removal |

RFC 8259 is the selected syntax reference, not a command to reject partial trees or erase extensions. JSONC/JSON5/JSON Lines are not advertised modes in M01. The initial BOM policy is a deliberate conservative product choice, not a claim that the RFC mandates rejection. Escaped surrogate code units permitted by the JSON grammar are retained without forced Unicode replacement.

The pinned JSON grammar needs a recorded minimal delta for positive exponent signs: v0.24.8 permits `-` but omits `+` in the exponent sign. For example, `1e+2` must not be misclassified as a recovery error. Update both the checked-in grammar input and its provenance record; do not silently substitute a moving upstream definition.

## Formatting baseline

Initial built-in defaults inherited from the pinned reference:

| Built-in setting or behavior | Initial value |
| --- | --- |
| lineWidth | 80, a layout target rather than a hard maximum |
| indentWidth | 2 |
| indentStyle | spaces |
| lineEnding | lf |
| objectWrap | preserve: an existing newline after a nonempty object's opening brace keeps it expanded |
| Object brace spacing | Enabled |
| JSON strings/member names | Double quoted |
| Trailing commas | Never emitted in JSON |
| Final newline | One newline after a normally formatted valid document |
| Member ordering | Preserve source order |
| Empty collections | `{}` and `[]` |
| Number/string printing | Source-backed; follow the pinned lexical printing logic for valid syntax without floating-point round trips |

The renderer uses group/indent/line decisions, with numeric-array filling and object-break hints taken from the reference JSON/ESTree printing path. Display width is a separate renderer concern from byte offsets and LSP character positions; use the pinned width utility as the behavior reference, including combining/fullwidth/emoji handling. Reuse derived Unicode tables only with recorded provenance and notices.

For valid numeric lexemes, translate the reference's textual normalization rather than parse/re-encode values: e.g. exponent case/sign/zero normalization. Preserve negative zero and arbitrarily large significands. Existing valid double-quoted string contents/escapes remain source-backed. These examples specify intended behavior, not outputs measured from an implemented formatter.

Broader options, special generated-file formatting modes and embedded-language printers remain later work. Intentional changes to this baseline are recorded and user-accepted rather than disguised as upstream compatibility.

## Malformed-input formatting — Q03 resolution

Follow Tree-sitter for parsing and recovery: retain a useful tree, ERROR/MISSING metadata and diagnostics. Follow Prettier's conservative formatting principle that malformed syntax does not receive a formatted result. Our CLI/LSP wrappers preserve original content rather than invent a repaired or partially formatted document.

For the initial release:

- A completed parse with any syntax, lexical or selected-dialect error keeps the entire input byte-for-byte unchanged, including whitespace and final newline state.
- CLI stdout formatting emits those original bytes with diagnostics on stderr and exit status 2. This identity-output wrapper is our integration choice, not a promise to match Prettier CLI error output.
- Check/write modes report the errors and return 2; a malformed file is never rewritten or touched. Independent valid files in a batch can still be formatted.
- LSP returns an empty edit array and publishes diagnostics for the current version. Inspection still exposes the recovered tree.
- MISSING nodes are recovery metadata, never instructions to emit punctuation. ERROR text is retained.
- Cancellation, resource exhaustion or operational failure produces no formatting result/edit/write; a partial tree may be exposed to inspection only with explicit incomplete status.

Partial malformed-document formatting, protected-region ownership heuristics and candidate stability reparsing are deferred as a separate feature. They are not prerequisites for B03, M02 or the CLI/LSP release.

### Concrete before/after behavior

These are specified outcomes for implementation, not observed program results.

```text
Input:  {"a":1,"b":[2,3]}
Output: { "a": 1, "b": [2, 3] }\n
Status: 0
```

For valid objects with a newline after the opening brace, preserve the default expanded-object hint:

```json
{
  "a": 1,
  "b": [2, 3]
}
```

Every invalid example below returns identical stdout bytes with diagnostics and status 2; write mode leaves the file unchanged:

| Input | Reason |
| --- | --- |
| `{"bad":[1 2],"good":{"n":3}}` | Missing array separator; do not format even the otherwise valid sibling |
| `{"a":1` | Missing closing delimiter; do not emit the inferred close |
| `{} {}` | Multiple JSON roots, even when the tolerant tree has no ERROR/MISSING node |
| `{"n":1.}` | Invalid JSON number; do not normalize it into valid data |
| Empty input or comment-only input | No single valid JSON value under the selected dialect |

The selected RFC 8259 diagnostic contract remains distinct from Prettier's own accepted-input extensions. We follow its printing/defaults for valid supported input, not every permissive parser option. Pinned Prettier's [JSON parse path](https://github.com/prettier/prettier/blob/deda65fd47c285b974e2a4397f26a33cfc1746b8/src/language-json/parse/json.js) throws syntax/unsupported-node errors rather than supplying a recovered-region printer.

## Built-in defaults and file selection — Q04 resolution

The initial release uses one built-in formatting policy, starting from the pinned Prettier defaults. Adjust that policy in source as the product evolves, record the change and obtain acceptance of affected output.

- No .prettiest.json, .prettierrc, EditorConfig or other configuration file is discovered, read or validated as settings. An explicitly supplied JSON file is ordinary formatter input, regardless of its filename.
- No --config/--no-config flags, config precedence/merging, filesystem config watchers or environment-driven formatting settings.
- Initial formatting style has no CLI or editor overrides. The LSP server accepts the standard FormattingOptions fields required by the protocol but consistently uses built-in defaults; document this behavior and do not advertise configurable style.
- Keep an internal defaults value shared by CLI and LSP. It is an implementation detail, not a plugin system, configuration schema or stable public API.
- File/directory operands and --language/--stdin-filepath select input, not style. --stdin-filepath supplies language inference and built-in exclusion context only.
- Built-in exclusions skip .git and node_modules path segments. Honor them for directory traversal, explicitly named files and stdin-filepath. --force bypasses exclusions, not diagnostic reporting or invalid-input preservation.
- Excluded stdout requests return original input bytes and status 0. Excluded check/write requests skip the file. LSP returns no edits and clears formatter-owned diagnostics for excluded documents. Explain skips on stderr if useful.
- Custom exclude globs, ignore files, native config, EditorConfig, override blocks, require-config, pragmas and file associations are deferred until a concrete use case warrants them. No custom glob engine is part of M01.

This deliberately keeps input selection separate from formatting policy. Fixed defaults do not remove safe writes, language selection, built-in exclusions or malformed-input diagnostics.

## CLI contract

### Capability-oriented direction — D18, 2026-11-17

The user requires CLI operations to follow the LSP capability model across
languages. Use language IDs and file/project context for selection; do not
introduce language-specific or provider-specific subcommands. Linting and type
checking are diagnostic providers behind one operation, rather than distinct
public workflows tied to Go or TypeScript.

The user subsequently approved `lint` as that operation's public CLI name.
Retain diagnostics terminology in the shared implementation/LSP, while choosing
familiar command names for developer experience. There is no separate public
`diagnostics` or `typecheck` command in the proposed surface.

LSP defines protocol requests/capabilities, not CLI command syntax. The mapping
below is our proposed CLI design, not a claim that LSP standardizes these command
names or that the new commands are already implemented:

| CLI operation | LSP capability/reference | Delivery state |
| --- | --- | --- |
| `prettiest format FILE` | `textDocument/formatting` / `documentFormattingProvider` | Format-only migration candidate; acceptance pending |
| `prettiest lint FILE` | Document diagnostics; `textDocument/diagnostic` in pull-capable LSP | Proposed; current LSP only publishes syntax diagnostics |
| `prettiest lint --workspace DIR` | `workspace/diagnostic` with workspace diagnostic support | Proposed |
| `prettiest capabilities --language ID` | Capability discovery, analogous to `initialize` negotiation | Proposed CLI inventory; LSP initialize already exists |
| `prettiest inspect FILE` | Project-specific syntax inspection; no standard LSP equivalent | Existing for supported own-CST languages |
| `prettiest lsp` | Stateful stdio transport/lifecycle | Existing |

Sources: LSP 3.17 [formatting definition](https://github.com/microsoft/language-server-protocol/blob/gh-pages/_specifications/lsp/3.17/language/formatting.md)
and [document/workspace diagnostics definitions](https://github.com/microsoft/language-server-protocol/blob/gh-pages/_specifications/lsp/3.17/language/pullDiagnostics.md).

Both frontends should invoke shared in-process capability implementations. The
CLI does not need to start an LSP process or serialize a protocol request merely
to format a file. Diagnostics providers may still require project-level inputs
even for a file target; do not invent isolated-file support when a backend needs
a workspace. Expose provider attribution using diagnostic `source`/`code`, rather
than changing public commands per provider or language.

Future machine-readable diagnostics should use the LSP diagnostic fields
(`range`, `severity`, `code`, `source`, `message`) within file/document reports
carrying URI and snapshot identity. Preserve the distinction between physical
byte positions in the parser and UTF-16 positions at the LSP/machine-readable
diagnostics boundary. D19 below owns the agreed exit semantics. Output schema,
position rendering and provider contracts still need a bounded source plan.
The new format-only candidate implements D19; retained older binaries preserve
their earlier behavior. M06-T03 owns exact delivery/acceptance evidence.

Publish only supported capabilities for the relevant language and document or
workspace context. Formatting support does not imply syntax inspection or
project diagnostics; syntax diagnostics do not imply lint/type-check coverage.
Lint and type-check providers serve the same diagnostics capability. A common
capability model does not promise every LSP feature or silently enable missing pull
diagnostics. Code actions, unsaved checker integration, companion-tool policy
and new command implementation still need separate scope approval.

### Explicit modifications and exit semantics — D19, 2026-11-17

The user approved this behavior after comparing CLI patterns:

| Operation | Source-file modifications | Exit semantics |
| --- | --- | --- |
| `format PATH...` | None | 0 if already formatted, 1 if formatting would change |
| `format --write PATH...` | Apply completed valid formatting results | 0 on success, including when files change |
| `lint PATH...` / workspace mode | None | 0 with no findings, 1 with findings |
| `lint --fix PATH...` / workspace mode | Apply supported fixes | 0 if no findings remain, 1 if findings remain after fixes |

Usage/operational failures return 2; malformed input prevents formatting and
returns 2. Syntax/type findings under lint are findings (1), independently of
the formatter's inability to produce a valid result (2). An operational failure
takes precedence over findings in a mixed run.

No separate public `check` command, `--check` flag or nested `check` mode is
needed in the target interface. Report-only formatting already supplies its
useful exit status. `--write` and `--fix` are explicit permission to change
source files for their respective operations; they do not enable each other.
Formatting and linting remain distinct operations.

The default-write formatter discussed as an alternative was not selected.
Never infer permission to change source from the presence of paths or from a
nonzero exit status. Companion-tool caches/build-info need their own policy;
"no source modifications" is not a verified zero-filesystem-write guarantee.

These semantics are agreed; lint/fix backends are still unimplemented. Track the
format-only candidate and remaining migration work in
[M06-T03](../06-release/M06-T03-cli-contract.md).

### CLI surface for review

This target inventory includes the agreed D18/D19 behavior and proposed input
syntax. `lint`, `--fix` and `capabilities` are not implemented. The new format-only
candidate uses the agreed report exits; older retained artifacts do not.

```text
prettiest format [--language ID] [--stdin-filepath PATH] [--force] [PATH...]
prettiest format --write [--language ID] [--force] PATH...
prettiest lint [--fix] [--language ID] [--json] (FILE... | --workspace DIR)
prettiest capabilities [--language ID] [--json]
prettiest inspect [--language ID] [--json | --summary] [--incremental] [--previous PATH]... [FILE]
prettiest lsp [--stdio]
prettiest --help
prettiest COMMAND --help
```

- Put flags before path operands, matching the current Go flag parser.
- `--language ID` explicitly selects a language; otherwise supported filename
  inference applies. Future lint workspace selection needs its own context and
  provider contract; do not imply every checker can process an isolated file.
- Current `format` and `inspect` read stdin when no file/path is supplied.
  `--stdin-filepath` supplies filename/language/exclusion context for formatting
  without reading that path. It cannot accompany file operands.
  Inspection stdin requires an explicit language ID.
- One explicit file or stdin emits formatted stdout; changed valid text returns
  1, even in a pipeline. Malformed stdout retains original bytes with 2. Multiple
  operands or a sole directory report paths needing formatting on stderr with
  empty stdout and maximum status 0/1/2. `--write` requires file/directory
  operands and cannot write stdin back to a file.
- `--force` only bypasses built-in `.git`/`node_modules` exclusions for format
  and does not bypass diagnostics, resource guards or write safety.
- Proposed `lint FILE...` targets saved files; `lint --workspace DIR` requests
  whole-project diagnostics. Keep these modes mutually exclusive initially.
  Stdin/unsaved linting is later overlay/LSP work, not an implied initial flag.
- Human-readable output is the default. `--json` is implemented on inspection
  and proposed for lint/capability output; it is not a global formatting flag.
- `inspect` defaults to a tree; `--summary` and `--json` are mutually exclusive.
  `--incremental` captures fresh parser counters. Repeated `--previous PATH`
  accepts up to 16 prior snapshots, oldest first, and selects incremental reuse.
  Current inspection/reuse supports JSON only, independently of Go formatting.
- `lsp` accepts no file operands; stdio is the only supported transport and is
  already the default. Advertise implemented capabilities only.
- No style/config flags or language/tool subcommands are introduced. `--fix`
  belongs only to lint; provider fix eligibility, verification and write safety
  require a dedicated implementation contract. Lint provider configuration and
  discovery remain separate from deferred formatter settings.

D19 owns the target exits. Severity selection, partial-provider runs, JSON
schema, precise workspace selection and fix/write behavior still need their
source contracts. Inspection can emit a recovered tree, but currently exits 2
when syntax diagnostics are present.

### Delivered-candidate invocation contract — migration pending

The following describes existing binaries and retained verification artifacts.
D19 supersedes their separate check command and report-only format exit status
for future implementation; do not treat this historical behavior as the target.

| Invocation | Behavior |
| --- | --- |
| `prettiest format FILE...` | Emit one file's formatted content to stdout; multiple files require --write to keep stdout unambiguous |
| `prettiest format --language json` | Read stdin, emit formatted content |
| `prettiest format --stdin-filepath path.json` | Read stdin; use the supplied path for language inference and built-in exclusions |
| `prettiest format --write FILE_OR_DIR...` | Write each completed valid formatting result atomically per file |
| `prettiest check FILE_OR_DIR...` | Report files needing formatting; make no writes |
| `prettiest inspect --language json` | Read stdin and print a tree/diagnostic view for manual recovery verification |
| `prettiest lsp` | Start LSP on stdio in M02 |

Language detection in M01 recognizes `.json`; extensionless stdin needs `--language` or `--stdin-filepath`. Unsupported languages fail explicitly. Directory traversal is deterministic, honors exclusions, and does not follow symlink directories. `--write` does not replace symlinks; refuse those writes with an actionable message. No network access or upstream fetch is required to run the binary.

Exit status: 0 for completed valid formatting/check with no differences; 1 only for valid files needing formatting under `check`; 2 for syntax/dialect diagnostics or operational failures. Successful formatting can change valid files and still return 0. Malformed input is emitted unchanged to stdout with status 2 and is never rewritten. For a mixed batch, process independent files and return the highest status; no cross-file transaction is promised.

Buffer a result before stdout emission or file replacement. Do not truncate the original on a failed write. Reports/logs go to stderr. Preserve file mode; immediately before replacement, recheck the target identity/content against what was read and fail if changed. Atomic rename prevents partial replacement but a portable last-check strategy cannot eliminate races with uncooperative writers between checking and renaming; document that limitation rather than promise transactional compare-and-swap semantics. Record the exact check/write strategy in M01.

## LSP-stdio contract

Propose LSP 3.17 with stdio framing and UTF-16 positions as the interoperable baseline; parser coordinates remain byte offsets/byte-column points. Implement initialize/initialized/shutdown/exit, open/change/close, versioned document snapshots, cancellation, full-document formatting and syntax/dialect diagnostics. Advertise only implemented capabilities.

Use unsaved text from the document store. Apply changes in order, validate ranges, and never return edits derived from stale content. Malformed-input diagnostics return no formatting edits; cancellation/incomplete work also returns no edits. The editor applies returned edits; the server never writes those buffers to disk itself.

Incremental text synchronization does not require incremental parsing in M02: full reparsing remains an explicit first implementation. Range formatting, save code actions, extension commands and dedicated VS Code packaging are deferred.

## User acceptance and limits

Open policy choices have been resolved under user delegation. The user accepted M00-T01's contract, pins and examples on 2026-11-16; source builds and product tests are not applicable to this documentation task. B01 source implementation requires separate approval. Nothing here proves parser feasibility, exact Prettier equivalence, recovery quality or performance.
