# Swift formatter focused verification — 2026-11-29

The focused Go regression suite passed:

```sh
go test ./internal/format -run 'TestFormatSwift' -count=1
```

It verifies that a malformed triple-quoted literal whose content begins on the
opening line stays byte-identical and produces a positioned diagnostic. It also
checks standard interpolation, raw-string interpolation, and multiline literal
payload preservation, plus idempotence after formatting.

Manual comparison used Xcode `swift-format` 6.4.4 and `swiftc` 6.4.2. The
formatted typed integer and interpolation examples matched `swift-format`.
`swiftc -frontend -parse` accepted the formatted typed integer, raw
interpolation, standard interpolation, and valid multiline examples. The
formatter intentionally preserves existing whitespace before trailing
comments, while `swift-format` uses two spaces there.

Build, `go vet`, golangci-lint, and `git diff --check` passed. These checks do
not establish user acceptance or broad Swift formatter compatibility.
