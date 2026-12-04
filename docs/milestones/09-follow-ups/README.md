# M09 · Carry-forward work from the scoped baselines

The original task IDs retain their implementation and acceptance evidence. This milestone owns the remaining work listed here. No candidate acquires acceptance through this transfer.

| Origin | Work still owed | Evidence needed to close |
| --- | --- | --- |
| M03-T01–T03 | Historical compiler gaps or deliberate retirement, broader TypeScript printing, scalar formatter and range candidate verification. TSX remains a separate scope decision. | Document upstream boundaries, run representative formatting comparisons, and verify CLI/editor outcomes |
| M04-T01 | Beyond accepted JSON reuse: scanner-aware incremental parsing, lifecycle and cancellation, clean/fresh equivalence, resource cost and edit latency across languages. Includes the existing Go/Swift/CSS/TypeScript inspection and editor candidates. | Differential sequences and retained-memory/latency comparisons on realistic edits |
| M04-T02 | Optional general syntax query/public API compatibility | Separate scope decision before implementation |
| M05-T01–T03 | Broader selection formatting, schema refresh/eviction across multiple roots/windows, SSH verification per newer feature, format code actions, force-format, explicit configuration/exclusion decisions and remaining Terraform LS parity | Feature-level editor and remote evidence. Preserve the accepted local-module, completion, reference count and outline behavior |
| M07-T02–T10, T12–T14 | TOML, CSS, HTML including embedded CSS, Markdown host/fences, plain and templated YAML, JSX, Swift, Go CST, Terraform and Python formatter/lint candidates and broader behavior | Per-language semantic comparison, verification and outstanding coverage. M08 owns new editor intelligence |
| Previously proposed editor features | Markdown-rendered Terraform comments, broader schema-backed language UX | Confirm scope and source semantics; JSON Schema instance editing belongs to M08 JSON |

M06 stays open for comparative performance and release qualification, saved-project lint/capabilities and larger inputs. A release must name the exact included language and formatter slices and verify those promises. Platform builds or a scoped baseline alone do not qualify broader coverage.

On 4 December 2026 the user confirmed resource and data-source type-label completion worked in the 0.0.27 fix (8e7fc3c). Broader Terraform LS and Remote SSH coverage remain open.

On 4 December 2026 the user confirmed that 0.0.28 (bdbcde0) completes fields inside a local Terraform module’s object input in VS Code. The reported example was `office_network`, with `public_ip` and `office_cidrs` declared by the child module.

## Requested language backlog

Each row requests both linting and formatting. The first implementation slice for each language needs a fixture from a real project, a named upstream comparator, and a native Go integration assessment.

| Language | Scope to elaborate |
| --- | --- |
| Vector Remap Language (VRL) | Standalone VRL scripts and embedded configuration expressions |
| Apache Velocity Template Language (VTL) | Template directives, references and preservation of host text |
| templ | Go components with templ markup |
| SQL | Track each dialect separately. Dialect list and order are open |
| Shell | Bash first. Track further shell dialects separately |
| LaTeX | Document commands, environments and compile-independent lint |
| Jinja | Template expressions, blocks, whitespace control and host text |
| Ansible | Extend existing YAML and quoted-substitution coverage to playbook-aware lint and formatting, including Jinja integration |
| GraphQL | Operations, fragments and schema definitions |
| Protocol Buffers | Protocol definition files. Record syntax and edition coverage per slice |

## Proposed cross-language text utilities

Case conversion is a candidate for an explicitly invoked editing command. A native Go function would accept text and a target case and return the transformed text. The CLI could expose it on stdin/stdout as `prettiest transform case --to snake`. An optional `prettiest.transformCase` command under standard LSP `workspace/executeCommand` would let the extension reuse its running server and apply results to selected text in one undo step. Define acronym, digit, Unicode, separator and multiline behavior before implementation. This entry records a proposal.
