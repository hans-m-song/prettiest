# B01 source review

Date: 2026-11-16. Baseline: documentation commit `f18df11` plus the B01 working
copy. Review phase: implementation, before user acceptance. No automated tests
were added or run. This record supports [M01-T01](../milestones/01-json-cli/M01-T01-grammar-compilation.md);
the task owns status and acceptance evidence.

An independent read-only reviewer inspected the grammar decoder, normalization,
LR/DFA generation, table seam, CLI, JSON provenance and source notices. Follow-up
source review verified corrections; final runtime inspection is recorded below.

| Finding | Disposition |
| --- | --- |
| Published tree slices could be mutated | Private snapshot storage; node access copies child slices; parser transfers exclusive builder ownership |
| Generated artifact lacked the complete associated manifest | JSON provenance now records pin/delta/digest/artifact/version/features and links the scope document; generated header links the manifest documentation |
| SIGINT could leave stdin read blocked | Standalone command selects on cancellation while its input goroutine owns the read |
| Regex instructions could allocate before the NFA guard | Validated regex AST is preflighted before simplification/compilation; postcheck retained |
| Nested lexical precedence was accepted despite documented rejection | Second root wrapper now fails at its rule path |
| SIGINT could leave final stdout delivery blocked | Final dump copy also selects on command cancellation |

The independent reviewer classified these six findings P2 and closed their
corrections on source evidence. Additional main-agent findings were corrected:
initial parser state versus start-symbol confusion, irrelevant DFA paths causing
repeated scanning, hidden-repeat copying, and unbounded extra-child searches.

A subsequent P2 finding in comment-only extra attachment was also corrected:
each extra, containment descent and merge path now charges work and polls
cancellation. The final source pass confirmed exclusive fragment ownership,
copied reader children, valid contextual Live metadata, and the cancellation
checks. It reported no outstanding substantiated defects for B01.

Candidate `B01-0ef91f70` is identified by the full digest in the task. Parent
build/static evidence and manual walkthroughs are recorded there separately from
reviewer evidence. Source review does not establish runtime equivalence,
performance or user acceptance.
