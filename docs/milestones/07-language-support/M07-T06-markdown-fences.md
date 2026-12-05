# M07-T06: Format Markdown fenced code

- Status: implemented candidate awaiting user verification.
- Outcome: format one complete JSON value inside closed, top-level `json` fences.
- Dependencies: M07-T05 host slice and the built-in JSON formatter.

## Implemented scope

The formatter removes up to the opening fence indentation from each child line, formats the child through the normal JSON formatter, restores indentation, and maps output newlines to the host convention. It edits only the child span. It preserves the fence lines unless output could close the current fence early, in which case it lengthens both delimiter runs. Unknown, unlabeled, nested, quoted, indented, and unclosed fences remain unchanged. Invalid JSON fences remain byte-for-byte intact while supported host headings may still be formatted.

The child formatter existing size and parse limits apply. Recursive Markdown delegation and other child languages are outside this slice.

## Scope

Start with one complete JSON value in a closed, top-level `json` fence. Use the
existing built-in formatter and stage its result as an edit to the host. Keep a
per-line offset map when removing indentation, then restore prefixes and make
sure the formatted content cannot close the fence early. Preserve unknown,
unlabeled and unclosed fences verbatim. The proposed fallback for
invalid or oversized children is to preserve the entire fence while formatting
the valid Markdown around it. Approve this policy explicitly before implementation.
Propagate operational errors and cancellation without committing an edit.

Expand top-level fences in a subsequent slice to accepted child formatters
with explicit aliases (`yaml`/`yml`, Terraform/`hcl`, Swift, Go).
Keep fences inside lists and quotes opaque.
Only enable a label after accepting its formatter and verifying its complete
input contract for fences. Go needs an explicit adapter before fragments such as
function bodies can be formatted. TypeScript needs a formatter first. Share
work and output limits across host and children, and exclude recursive Markdown
delegation initially.

Do not introduce partial formatting inside malformed host documents, unbounded recursion, dynamic plugins, or new language aliases without evidence.

## Manual verification and status

Manual CLI review covered valid and invalid JSON, unknown and unclosed fences, tilde fences, nested and quoted examples, indented top-level fences, CRLF input, and front matter. Closing-line indentation and trailing spaces were preserved. A second formatting pass produced byte-identical output. Build, vet, and diff checks passed. Automated tests and user acceptance are pending.

[Milestone](README.md) · [Roadmap](../../roadmap.md)
