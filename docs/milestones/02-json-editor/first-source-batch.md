# B04 — JSON LSP over stdio

Authorized on 2026-11-17 by "Go ahead" after M01 was completed and committed as
48d93b9. This batch covers M02-T01 and M02-T03 together: the existing formatter
and defaults are established dependencies. Acceptance remains pending.

Deliver one usable `prettiest lsp` process with initialize/initialized/shutdown/
exit, framed JSON-RPC, open/change/close, full-document formatting and push
diagnostics. UTF-16 text synchronization accepts sequential full/ranged updates;
parsing remains full reparsing. CLI/LSP use the same engine and fixed policy.
No configuration, filesystem document reads/writes, extension, range formatting,
new language or incremental parser work is included.

## Implementation contract

- Main owns the state loop, jobs, protocol handlers, CLI and documentation.
  Bounded workers own `internal/lsp/wire` and `internal/lsp/textdoc` independently.
  Only main edits session records. Build/static/source review and controlled
  manual sessions are permitted; no automated tests before batch acceptance.
- One state owner processes input; one formatter worker computes immutable
  snapshots. A separate reader and serialized writer prevent blocked streams
  from holding document state. Output is framed only; logs use stderr.
- Each open/change/close has a generation independent of client version.
  Requests and diagnostics are checked against it before committing output.
  Ready input is drained through a finite captured frontier before a completed
  job is published. Unread/future client changes cannot be detected; clients
  still own applying edits and canceling obsolete requests.
- Client cancellation gets error -32800. Superseded formatting gets an empty
  edit array, never edits from the old snapshot. Each accepted request is
  answered once. Queued jobs retain identities/generations, capturing source
  only when dispatched. Diagnostics coalesce to the latest document snapshot.
- Changes apply transactionally and in order. A rejected update quarantines
  the document, advances generation, cancels work and clears owned diagnostics.
  Formatting remains disabled until full replacement or close/reopen restores
  synchronization. Invalid versions are also rejected conservatively.
- Positions use one UTF-16 mapper for changes, diagnostics and edit endpoints:
  CRLF is one break; lone CR/LF and trailing empty lines work. Overlong columns
  clamp to line end per LSP. Invalid lines, negative positions and split-surrogate
  edits are rejected. Original bytes remain the parser's coordinate system.
- URI paths provide decoded lexical exclusion context independently of launch
  directory/workspace roots. File URIs must be absolute/local; custom URI schemes
  can carry unsaved JSON. Explicit languageId json selects JSON; empty languageId
  can infer `.json`. Other languages and excluded documents receive no edits.
- Initial guards: 8KiB frame headers, 128MiB frame bodies, 64MiB source/document,
  128MiB total live source, 64 open documents, 32 pending formatting requests,
  64 queued output frames/128MiB total output, and at most 256 published syntax
  diagnostics per snapshot; 8KiB URIs, 128-byte language IDs and 4KiB decoded
  request string IDs. Document indices cap at one million lines; each change
  batch caps scanning/copying at256MiB. Guards bound logical resources, not total process
  memory; decoded input, one active snapshot and buffered results also exist.
- Framing corruption, output failure or exhausted output capacity terminates
  the session. Cancellation/exit can stop the owner even if a stream is blocked;
  shutdown/exit flushes queued responses with a bounded wait. Exit status is0
  only after shutdown; unexpected exit/EOF/failure is1 (CLI misuse remains2).
- Protocol bodies must contain valid UTF-8/scalar JSON strings. Unpaired escaped
  UTF-16 surrogates are rejected before Go's lossy decoder can replace them;
  malformed JSON/encoding gets a parse error and session termination. Literal
  backslash-u sequences in JSON source remain supported and preserved.

## References and review

Primary [LSP3.17 specification](https://microsoft.github.io/language-server-protocol/specifications/lsp/3.17/specification/),
retrieved from microsoft/language-server-protocol `gh-pages` on 2026-11-17.
The inspected main document has Git blob8911d56ea788e91a1774f1ab0104264e697e3081;
position49f13964bc12c6e65c35a349c33e7e3314245c60,
didChangeed7ee2adfe97a15282afab8f9f3a02c85fa95f7e,
formatting26ef8301879127c1793fd9a2cab6cafa8981990d,
publishDiagnosticsfbba90a322b804cd296daefbcb45d6aabf05dc61.
Reference cache: `/Volumes/Data/tmp/prettiest-b04-upstream/`.
The implementation is original Go for the scoped protocol, not a translated
third-party LSP server. Existing formatter provenance remains unchanged.

Independent design review confirmed the single-owner/worker model and identified
quarantine, output blocking, retained snapshots, finite frontier and exact
request completion as required safeguards. Source review follows integration.
Task files own verification, status, accepted identity and protection evidence.
