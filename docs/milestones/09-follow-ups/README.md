# M09 · Carry-forward work from the scoped baselines

The original task IDs retain their implementation and acceptance evidence. This milestone owns the remaining work listed here. No candidate acquires acceptance through this transfer.

| Origin | Work still owed | Evidence needed to close |
| --- | --- | --- |
| M03-T01–T03 | Historical compiler gaps or deliberate retirement, broader TypeScript printing, scalar formatter and range candidate verification. TSX remains a separate scope decision. | Document upstream boundaries, run representative formatting comparisons, and verify CLI/editor outcomes |
| M04-T01 | Beyond accepted JSON reuse: scanner-aware incremental parsing, lifecycle and cancellation, clean/fresh equivalence, resource cost and edit latency across languages. Includes the existing Go/Swift/CSS/TypeScript inspection and editor candidates. | Differential sequences and retained-memory/latency comparisons on realistic edits |
| M04-T02 | Optional general syntax query/public API compatibility | Separate scope decision before implementation |
| M05-T01–T03 | Broader selection formatting, resource/data type-label completion acceptance, schema refresh/eviction across multiple roots/windows, SSH verification per newer feature, format code actions, force-format, explicit configuration/exclusion decisions and remaining Terraform LS parity | Feature-level editor and remote evidence. Preserve the accepted local-module, completion, reference count and outline behavior |
| M07-T02–T10, T12–T14 | TOML, CSS, HTML including embedded CSS, Markdown host/fences, plain and templated YAML, JSX, Swift, Go CST, Terraform and Python formatter/lint candidates and broader behavior | Per-language semantic comparison, verification and outstanding coverage. M08 owns new editor intelligence |
| Previously proposed editor features | Markdown-rendered Terraform comments, broader schema-backed language UX | Confirm scope and source semantics; JSON Schema instance editing belongs to M08 JSON |

M06 stays open for comparative performance and release qualification, saved-project lint/capabilities and larger inputs. A release must name the exact included language and formatter slices and verify those promises. Platform builds or a scoped baseline alone do not qualify broader coverage.
