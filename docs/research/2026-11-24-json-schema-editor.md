# JSON Schema recognition and editor support

Checked 24 November 2026. This is a source-based research note plus one direct
stdio probe of the installed VS Code JSON language server. It proposes no
Prettiest source change or accepted product contract.

## The names refer to different things

| Concern | Meaning | What identifies it |
| --- | --- | --- |
| JSON language mode | How the editor parses and edits a JSON-like text file | File association / language ID, such as `json` or VS Code's separate `jsonc` mode |
| Schema association | Which schema describes a particular JSON *instance* document | An editor-specific root `$schema` convention, a filename/path pattern, an extension contribution, or an explicit schema supplied by the client |
| Schema dialect | Which keyword set and semantics apply to a *schema document* | The schema document's root `$schema`, such as `https://json-schema.org/draft/2020-12/schema` |

The JSON Schema specification uses `$schema` to declare a schema document's
dialect. It applies to the schema document at its root; it does not select a
schema for arbitrary instance data. VS Code additionally interprets a root
`$schema` property in an instance document as a schema association. VS Code
documents this as a VS Code-specific convention, not part of JSON Schema, and
warns that adding the property changes the data sent to the consuming
application. Use a settings or extension association where that would alter
the payload or violate the instance's own schema. [JSON Schema dialect
declaration](https://json-schema.org/understanding-json-schema/reference/schema)
· [VS Code JSON documentation](https://code.visualstudio.com/docs/languages/json)

VS Code's `json.schemas` setting can match a filename/path pattern and provide
either an inline schema or a schema URL/path. A workspace-relative path can
point to a schema file. Extensions can contribute their own `jsonValidation`
file patterns; VS Code also has built-in associations and uses Schema Store
schemas for common config files. These are editor associations, independent of
Prettiest's deferred formatter configuration. [VS Code schema mapping and
patterns](https://code.visualstudio.com/docs/languages/json#_json-schemas-and-settings)

## `$ref`, dialects, and offline behavior

`$ref` is a URI-reference resolved against the schema's base URI. The base can
come from `$id`, or from the schema's retrieval URI. A fragment can identify a
subschema in the same resource; another URI may identify another resource.
Schema URIs are identifiers, not necessarily network locators; the 2020-12
specification says implementations should not assume that a network-addressable
URI requires a network request. A resolver must decide how each URI scheme is
supplied. An external schema resource may itself have a different dialect, and
declares its own `$schema`. [JSON Schema base URI, `$id`, and
`$ref`](https://json-schema.org/understanding-json-schema/structuring)
· [2020-12 Core, schema references](https://json-schema.org/draft/2020-12/json-schema-core#section-8.2.3)

For an offline editor, inline schemas, embedded schemas, and workspace-local
schema files can work without network retrieval. Remote `$ref` targets require
the content to be embedded, supplied locally, or already available in an
implementation's cache; an uncached target cannot be assumed available. VS
Code's JSON server can load HTTP(S) and file URLs itself, or delegate retrieval
to its client. The VS Code client gates HTTP(S) schema downloads by workspace
trust, trusted domains, and `json.enableSchemaDownload`. Those are properties of
the VS Code integration, not guarantees of JSON Schema or an LSP server.
[JSON server schema-loading contract](https://github.com/microsoft/vscode/blob/main/extensions/json-language-features/server/README.md#schema-associations)
· [VS Code schema request handling](https://github.com/microsoft/vscode/blob/main/extensions/json-language-features/client/src/jsonClient.ts)

VS Code currently documents full support for drafts 4 through 7 and limited
support for 2019-09 and 2020-12. Treat its dialect coverage as a versioned
product boundary, especially for newer vocabularies and dynamic references;
the fact that a schema parses does not prove every keyword is implemented.
[VS Code supported drafts](https://code.visualstudio.com/docs/languages/json#_json-schemas-and-settings)

## Diagnostics and interactive hints

VS Code's JSON service separates several user-visible operations:

- Parser diagnostics report malformed JSON or JSONC syntax.
- Schema validation reports instance values or properties that violate the
  associated schema.
- Completion suggests properties and values from the schema and, in some
  cases, existing document content. Hovers can show schema descriptions.
- These features can run on editor buffers before they are saved. LSP clients
  synchronize opened and changed document text; requests should use the latest
  synchronized version. VS Code's JSON parser is fault tolerant so the editor
  can construct a partial document while the user types.

The VS Code docs promise IntelliSense with or without a schema and contextual
hover in JSON; the extracted `vscode-json-languageservice` API exposes separate
`doValidation`, `doComplete`, `doHover`, `getMatchingSchemas`, and
`parseJSONDocument` operations. Microsoft's `jsonc-parser` describes itself as
a fault-tolerant parser that returns a partial result on invalid input. This is
the reference behavior to probe for incomplete documents, not evidence that
Prettiest currently implements those features. [VS Code JSON editing
features](https://code.visualstudio.com/docs/languages/json)
· [`vscode-json-languageservice` API](https://github.com/microsoft/vscode-json-languageservice)
· [`jsonc-parser`](https://github.com/microsoft/node-jsonc-parser)
· [LSP 3.17 text synchronization](https://github.com/microsoft/language-server-protocol/blob/gh-pages/_specifications/lsp/3.17/specification.md#textdocument_synchronization)

Keep schema diagnostics distinct from parser diagnostics. Diagnostics are
findings at ranges; completion and hover are position-based suggestions and
context, and do not imply an automatic source edit. If Prettiest adopts these
features, report a provider/source and stable code for schema findings and
preserve the current syntax error behavior. A schema error should not make
malformed text format-able.

## Current Prettiest boundary

At this checkout, the VS Code extension launches the Go `prettiest lsp` server
for `json` documents with `file` and `untitled` URIs. Its manifest describes a
formatter and depends on `vscode-languageclient` only. The Go server advertises
document and range formatting, accepts document open/change/close, and publishes
its parser/format diagnostics. It does not advertise schema associations,
completion, or hover; inspection found no JSON Schema resolver/dependency in
`cmd`, `internal`, or the VS Code extension. [Extension selector](../../extensions/vscode/extension.js#L12-L29)
· [Extension manifest](../../extensions/vscode/package.json#L1-L17)
· [LSP initialize and supported requests](../../internal/lsp/handlers.go#L48-L72)
· [LSP open/change/close handling](../../internal/lsp/handlers.go#L123-L137)
· [Push diagnostics](../../internal/lsp/server.go#L324-L334)

The current JSON contract validates syntax against RFC 8259, keeps a recovered
tree for diagnostics/inspection, and returns original malformed text with no
format edits. It does not advertise JSONC/JSON5 or schema validation. D10 keeps
general language intelligence outside the formatter plan; M02 is an
unsaved-document formatting and syntax-diagnostics slice. Adding schema
associations and intelligence is therefore a new product scope, not a
formatter parity detail. [JSON contract](../milestones/00-contracts/contracts.md)
· [D10](../decisions.md)
· [M02-T01](../milestones/02-json-editor/M02-T01-lsp-server.md)

VS Code already ships its own JSON language service, and Prettiest's extension
selects the same `json` language. The services can therefore be active for one
buffer. **Inference:** because Prettiest publishes syntax diagnostics and VS
Code's service also validates syntax, the UI may show duplicate parser
diagnostics. No editor UI check in this research establishes whether it
happens, how diagnostics are merged, or which formatter is selected. Confirm
provider ownership in the actual editor before adding overlapping validation.

## Concrete reference probe

The checked-in [reference response fixture](evidence/2026-11-24-editor-reference-probes.json)
records a direct stdio probe against the installed VS Code
`json-language-features` server, version 10.0.0. It used the filename
association `**/service.json`, an inline schema, and instance
`{"mode":"bad"}`. The probe ran offline and did not use the VS Code editor UI.
The associated schema was:

```json
{
  "type": "object",
  "properties": {
    "mode": {
      "type": "string",
      "enum": ["dev", "prod"],
      "description": "Deployment mode."
    }
  },
  "required": ["mode"],
  "additionalProperties": false
}
```

Observed responses were:

- `textDocument/diagnostic` returned a warning for `"bad"` at line 0,
  characters 8–13: `Value is not accepted. Valid values: "dev", "prod".`
- Completion at the value returned labels `"dev"` and `"prod"`.
- Hover over `mode` returned `Deployment mode.`
- The recorded unsaved version 2 text `{"mode":""}` still completed to both
  enum labels. At version 3, `{"mode":"dev"}` returned an empty diagnostic
  list. This is evidence for same-buffer updates and clearing stale findings
  over stdio, not for an untitled document.

This proves that the installed server can answer those direct requests with an
inline schema and matching filename while offline. It does **not** prove the
VS Code UI displayed the results, that the sample worked with an external
schema fetch, or that incomplete/untitled documents behaved correctly. Those
remain acceptance checks. [Captured responses](evidence/2026-11-24-editor-reference-probes.json)

## Viable integration choices

| Route | What it gives | Remaining work / boundary |
| --- | --- | --- |
| Let VS Code's built-in JSON service own schema intelligence | The existing editor already has schema associations, diagnostics, completions, hovers, and local/remote schema loading. Prettiest can remain the formatter. | Check syntax-diagnostic duplication and formatter selection in the real UI. This does not add schema support to Prettiest's CLI or generic LSP clients. |
| Embed/reuse Microsoft's JSON language service in the VS Code extension | Reuses the upstream parser, schema matcher, validation, completion, and hover logic. | The package is TypeScript/JavaScript, so this is extension-host functionality, not part of the standalone Go binary. Define who owns syntax diagnostics, associations, settings, schema fetching, and `$ref` security. Do not register a second copy beside VS Code's built-in service without a provider plan. |
| Add a Go validator to Prettiest and layer editor operations on it | Keeps validation inside the Go engine and can share LSP/CLI diagnostics. `santhosh-tekuri/jsonschema/v6` is one current candidate whose upstream describes drafts 4, 6, 7, 2019-09, and 2020-12 support. | A validator is not an editor language service. Prettiest would still need associations, schema/resource loading, a dialect policy, URI-based `$ref` resolution, schema-to-instance source ranges, completion, hover, incomplete-document behavior, and LSP capability/diagnostic contracts. Candidate has not been integrated or evaluated here. |

The Microsoft service is the closest source-level reference for VS Code
behavior: it exposes the editing operations directly and is the implementation
behind the built-in editor experience. The Go route is viable for a standalone
validator, but parity requires much more than calling `Validate`. A conversion
from the current lossless CST to ordinary Go maps also needs a contract for
duplicate object members and precise number handling; otherwise validation may
observe different data from the formatter's source-preserving view. [Microsoft
service](https://github.com/microsoft/vscode-json-languageservice)
· [Go validator v6](https://github.com/santhosh-tekuri/jsonschema/tree/v6.0.3)

## Acceptance checks before implementation

If schema intelligence is later approved, first freeze a small editor-visible
contract and verify it against the installed built-in service and the proposed
Prettiest provider:

1. Associate a local inline schema to `**/service.json`; confirm a matching
   file gets enum validation, value completion, and description hover, while a
   nonmatching JSON file does not. Do not add `$schema` to the instance.
2. Repeat with a workspace-local schema file and a local `$defs`/JSON Pointer
   `$ref`. Then test an external `$ref` with network disabled: use only
   preloaded/local content or return a clear unresolved-schema status, never
   report silent success based on an unavailable reference.
3. Open an `untitled` JSON buffer, make an invalid value valid without saving,
   and verify results follow the latest text snapshot and clear stale findings.
   Exercise an unfinished property/value such as `{"mode":"` while requesting
   completion; require the server to stay responsive and document the expected
   suggestions/diagnostics behavior.
4. Verify syntax and schema diagnostics are independently identifiable and
   current-version ranged. Malformed input still gets no formatting edit.
   Confirm the VS Code UI has one intended syntax finding and one formatter,
   with no duplicate provider output.
5. Record the selected dialects and behavior for unsupported dialects,
   vocabularies, unresolved `$ref`, and network retrieval. For VS Code-specific
   behavior, state whether built-in validation remains enabled or is replaced.

These are proposed acceptance checks, not completed tests. No Prettiest source,
product docs, or automated tests were changed by this research note.
