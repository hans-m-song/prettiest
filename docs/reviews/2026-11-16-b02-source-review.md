# B02 source review

Date: 2026-11-16. Baseline: accepted/protected B01 commit `be264ff`.
B02 implementation is authorized; user acceptance remains separate. Review is
read-only source inspection with formatting/static checks, not automated tests.
[M01-T02](../milestones/01-json-cli/M01-T02-fault-tolerant-parsing.md) owns delivery
status, candidate identity and manual evidence.

## Runtime and tree pass

An independent reviewer compared the JSON recovery path with the pinned
Tree-sitter parser.c, stack.c and subtree.c. Findings drove these corrections:

- Replace capped whole-stack copies with shared graph nodes and eight recursive
  predecessor links; merge potential-reduction branches beneath an ERROR head.
- Bound global temporary heads, preserve first successful missing insertion,
  charge source-sized copies/loops/sorts and compact only the selected tree.
- Separate skipped direct-visible cost from descendant progress counts; refund
  nested internal ERROR extents/progress and use graph stack positions for
  missing/discontinuity anchors.
- Include the paused comparison surcharge and retain unpaused peer versions
  when resuming a paused candidate.
- Preserve the pinned 64-iterator frontier cap/order, positive-error-cost tie
  choice and endpoint deduplication before allocating recovery heads.

The final targeted graph pass found no outstanding substantiated defect in these
areas. It checked source formatting and unchanged test files; it ran no builds
or automated tests. Parent integration checks/manual observations are separate.

A parent finding in failed lexical progress was also corrected and independently
rechecked: recovery now resumes after the consumed prefix of a failed scan,
matching parser.c's current-position behavior. Unfinished comments do not cause
repeated scans or recognition of interior JSON. Strict Parse errors are unchanged.

## Compiler pass

A separate reviewer compared generated recovery eligibility and its NFA-product
analysis with the pinned generator. The review confirmed inline separator
prefixes, implicit precedence, following/coincident relations, continued prefix
traversal and the equivalence of split character intervals for ORed conflict
status. A small uncharged state-key/owner-scan finding was corrected and
independently rechecked.

Ordinary generated parser/lexer data matches B01 byte-for-byte after normalizing
version 1 to 2 and removing RecoveryTokens. The recovery set excludes
string_content, retains escape_sequence and includes the expected structural
tokens/extras. No token-name special cases are used.

Candidate `B02-c26ea80c` is identified by the complete digest in the task.
Source review does not establish full Tree-sitter behavioral equivalence,
performance, resource guarantees or user acceptance. B02 automated protection
must wait for explicit acceptance.
