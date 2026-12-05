# M07-T09: Format Swift

- Status: narrow formatter candidate awaiting user verification. Scoped CLI syntax inspection remains available. Broader Swift formatting, SwiftParser corpus comparison, and user acceptance remain pending.
- Outcome: retain Swift syntax inspection and format one supported top-level property declaration through the CLI and shared LSP formatter path.
- Dependencies: GoTreeSitter v0.57.0 Swift grammar. Local comparison used Xcode swift-format 6.4.4 and swiftc 6.4.2; an upstream toolchain pin and broader parser comparison remain open.

## Scope

Use the GoTreeSitter Swift grammar for a first `.swift` inspection slice with
tree, JSON and summary output and positional diagnostics. Establish where the
grammar disagrees with SwiftParser on valid and malformed input, including
macros and conditional compilation.

The formatter uses the same grammar and a native Go source printer. It formats
only a document with one top-level property declaration, optional top-level
comments, one simple identifier, one simple named type, and one scalar literal
initializer. It normalizes whitespace around the type colon and initializer
equals sign. Supported literals include integer, real, boolean, nil, line,
multiline, and raw strings. Comments and literal bytes remain unchanged.

Parser-recovered malformed syntax returns the original source with a positioned
recovery diagnostic. A structural guard also rejects triple-quoted literals
whose content does not start on the required new line, which the pinned grammar
accepts but `swiftc -frontend -parse` rejects. Syntactically valid documents
outside the narrow declaration shape remain unchanged. This keeps imports,
blocks, multiple declarations, accessors,
attributes, macros, conditional-compilation branches, complex types, and
operator expressions out of the printer until their syntax and boundaries have
their own verified scope. Operator fixity is preserved because operator
expressions are never reformatted.

Comparison found that swift-format 6.4.4 uses two spaces before a trailing
comment, while this candidate preserves the existing comment gap byte for byte.
That known output difference is intentional to keep the comment untouched.
Broader swift-format parity and syntax rewrites remain open.

Keep fixed built-in policy, no plugins/config discovery, and whole-document preservation for malformed input.

## Manual verification and status

Manual CLI checks formatted typed integer, boolean, raw-string, and multiline
string declarations. A leading comment, trailing comment, and literal payload
were preserved. The typed integer output matched swift-format 6.4.4 apart from
its intentional trailing-comment spacing difference. `swiftc -frontend -parse`
accepted the formatted typed-integer source. A malformed type annotation kept
its original source and reported a positioned missing-syntax diagnostic. The
build, vet, and diff checks passed. The LSP path is wired through shared
formatting but has not been manually exercised. Automated tests and user
acceptance remain pending.

[swift-format](https://github.com/swiftlang/swift-format) · [SwiftParser](https://github.com/swiftlang/swift-syntax/blob/main/Sources/SwiftParser/SwiftParser.docc/SwiftParser.md)

[Milestone](README.md) · [Roadmap](../../roadmap.md)
