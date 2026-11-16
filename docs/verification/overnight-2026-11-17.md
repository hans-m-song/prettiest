# Overnight candidate verification — 2026-11-17

This is an implementation candidate, not a user-accepted release. The authorized
run ends at 04:00 Australia/Brisbane on 2026-11-17 (18:00 UTC on 2026-11-16).
M01 was previously accepted. M02/M03/M04/M06 acceptance remains separate from
source implementation, independent review and build checks.

| Milestone | Usable candidate slice | Still incomplete |
| --- | --- | --- |
| M02 | JSON formatting, synchronization and diagnostics over stdio | User acceptance and automated protection |
| M03 | Full grammar preflight; integer/named precedence and alias compilation | Full TypeScript compiler, scanner, parsing and formatting |
| M04 | JSON suffix reuse in inspection and the LSP engine | TypeScript/scanner-aware reuse and broader equivalence evidence |
| M06 | Local macOS arm64 packaging and JSON measurement tooling | Broader release coverage and release acceptance |

All steps below are manual checks. No automated tests were added or run during
the overnight implementation phase. A package runs without Go; the M03 developer
compiler steps require the source checkout and Go 1.27.1.

## Start with the JSON CLI

Choose one starting point. From the source checkout:

```sh
go build -o bin/prettiest ./cmd/prettiest
prettiest_bin=./bin/prettiest
```

Or, from the standalone package directory:

```sh
prettiest_bin=./prettiest
shasum -a 256 -c PAYLOAD-SHA256SUMS
```

Then run:

```sh
printf '%s\n' '{"a":1,"b":[2,3]}' | "$prettiest_bin" format --language json
```

Expected: `{ "a": 1, "b": [2, 3] }` and a final newline. No Go toolchain is
needed to run the package. Python is only needed for the manual LSP helper.

## M02 slice: unsaved-buffer formatting over stdio

Start the supplied manual client. It sends only calls you enter and prints each
response/notification; it contains no pass/fail assertions or automatic scenario.

```sh
# From the checkout:
python3 docs/verification/lsp-session.py "$prettiest_bin"
# From a package that includes the helper:
python3 lsp-session.py "$prettiest_bin"
```

At the `>>>` prompt, paste each step. Notifications can arrive between replies.

1. Initialize, then announce readiness:

   ```python
   _ = request('initialize', {'processId':None,'rootUri':None,'capabilities':{'textDocument':{'publishDiagnostics':{'versionSupport':True}}}}, 'init')
   send('initialized', {})
   ```

   Expect UTF-16, incremental text synchronization and document formatting
   capabilities. No unsupported completion/range-formatting capability appears.

2. Open unsaved JSON and format with deliberately different editor options:

   ```python
   uri = 'untitled:review.json'
   send('textDocument/didOpen', {'textDocument':{'uri':uri,'languageId':'json','version':1,'text':'{"a":1,"b":[2,3]}'}})
   opts = {'tabSize':8,'insertSpaces':False}
   _ = request('textDocument/formatting', {'textDocument':{'uri':uri},'options':opts}, 'format1')
   ```

   Expect empty diagnostics and one replacement edit whose newText matches the
   CLI example. Its range ends at line0, character17. The server has no file to
   read/write for this URI; edits are returned to the client, not applied to disk.

3. Introduce an error, then repair it:

   ```python
   send('textDocument/didChange', {'textDocument':{'uri':uri,'version':2},'contentChanges':[{'text':'{"a":1'}]})
   _ = request('textDocument/formatting', {'textDocument':{'uri':uri},'options':opts}, 'broken')
   send('textDocument/didChange', {'textDocument':{'uri':uri,'version':3},'contentChanges':[{'text':'{"a":1}'}]})
   _ = request('textDocument/formatting', {'textDocument':{'uri':uri},'options':opts}, 'fixed')
   ```

   Broken text gets diagnostics and `result: []`, with no invented close brace.
   The repaired version clears diagnostics and returns `{ "a": 1 }\n`.

4. Verify UTF-16 and sequential changes:

   ```python
   send('textDocument/didOpen', {'textDocument':{'uri':'untitled:unicode.json','languageId':'json','version':1,'text':'{"s":"😀","n":1}'}})
   send('textDocument/didChange', {'textDocument':{'uri':'untitled:unicode.json','version':2},'contentChanges':[{'range':{'start':{'line':0,'character':11},'end':{'line':0,'character':12}},'text':'count'},{'range':{'start':{'line':0,'character':18},'end':{'line':0,'character':19}},'text':'42'}]})
   _ = request('textDocument/formatting', {'textDocument':{'uri':'untitled:unicode.json'},'options':opts}, 'unicode')
   ```

   Expect `{ "s": "😀", "count": 42 }\n`, replacement end character21.
   The emoji uses two UTF-16 units; the second change uses the first change's state.

5. Close/reopen, then cleanly exit:

   ```python
   send('textDocument/didClose', {'textDocument':{'uri':uri}})
   send('textDocument/didOpen', {'textDocument':{'uri':uri,'languageId':'json','version':1,'text':'{"reopened":true}'}})
   _ = request('textDocument/formatting', {'textDocument':{'uri':uri},'options':opts}, 'reopened')
   finish()
   exit()
   ```

   Closing clears owned diagnostics. Reopening at version1 works because server
   generations distinguish lifetimes. Shutdown returns null; process exits0.

For a generic editor, launch `[absolute_path_to_prettiest, "lsp", "--stdio"]`
for JSON documents. UTF-16 and full/ranged didChange are supported. Configuration
files/client style overrides, range formatting and a dedicated VS Code extension
are outside this candidate. Built-in `.git`/`node_modules` URI paths get no edits.

## M03 slice: full pinned grammar frontend and preflight

This slice inventories and validates the complete non-TSX input. It does not
provide TypeScript tables, runtime trees or formatting. A blocker result is the
expected honest result, not advertised TypeScript support.

```sh
go build -o bin/grammar-gen ./cmd/grammar-gen
compiler_dir=$(mktemp -d /tmp/prettiest-compiler.XXXXXX)
./bin/grammar-gen -grammar grammars/typescript/grammar.json -check
./bin/grammar-gen -grammar grammars/typescript/grammar.json -check -json > "$compiler_dir/typescript-preflight.json"
```

Expect 229 rules, 10 ordered external scanner IDs, 13 known compiler/runtime blocker
groups and exit2. The human report lists counts and sample paths. The JSON report
includes complete paths and the exact grammar digest. `compilerVerified` remains
false. `-check` emits no Go tables and rejects `-out`; the ordinary generator
continues to reject unsupported TypeScript constructs.

Full TypeScript compilation, ambiguity handling, Go scanner integration and
language printing remain work. JSON generation/output is unchanged by this
frontend slice. Do not use `.ts`/`.tsx` files as a supported formatter input.

### M03 compiler slice: static integer precedence

From the checkout:

```sh
./bin/grammar-gen -grammar docs/milestones/03-typescript/examples/static-expression.json -extended -out "$compiler_dir/expression.go"
```

Expect a Go table with 9 symbols, 6 productions, 11 parse states and 6 lexer states.
The example uses left-associative +/* and right-associative ^ with different
precedence. Repeating the command produces the same bytes. The default strict
mode rejects its PREC_LEFT; `-extended -check` is rejected. This is build-time
compiler functionality, not a dynamically loaded application language or a
TypeScript runtime. Unsupported metadata still fails explicitly.

### M03 compiler slice: production-edge aliases

```sh
./bin/grammar-gen -grammar docs/milestones/03-typescript/examples/production-edges.json -extended -out "$compiler_dir/alias.go"
```

Expect version 3 tables with 8 symbols, 2 productions, 8 parse states and 6 lexer
states. Open the generated file: the `entry` field aliases the hidden pair to
named `pair`; the inner adjacent alias is overridden by named `renamed`; `;`
becomes anonymous `punctuation`, while `!` has its own named `bang` alias.
Aliases annotate production edges rather than adding grammar productions.
Repeating generation gives identical bytes. Default strict mode rejects ALIAS.
Aliases inside lexical tokens or extras reject explicitly. This check inspects
compiler output; runtime alias conformance and hidden-token MISSING insertion
are not established by it. Existing JSON generation remains version 2.

### M03 compiler slice: ordered named precedence

```sh
./bin/grammar-gen -grammar docs/milestones/03-typescript/examples/named-expression.json -extended -out "$compiler_dir/named-expression.go"
```

Expect 9 symbols, 6 productions, 11 parse states and 6 lexer states. The input's
ordered group gives `power` priority over `multiply`, then `add`; it keeps the
integer example's left/right associativity. The generated SHA256 is
`4c64c78c965d4be2f5fee211494eb4557ae97c38efedfe7b9bee87da48b38abc`.
The compiler preserves ordered group relationships rather than assigning global
ranks. Unrelated groups can leave ambiguity unresolved. Contradictory direct
relationships reject explicitly. No GLR or named lexical precedence is added.

### M03 compiler slice: reject indirect recursion

```sh
./bin/grammar-gen -grammar docs/milestones/03-typescript/examples/indirect-cycle.json -extended -out "$compiler_dir/cycle.go"
```

Expect exit 2 with a grammar path and `a -> b -> a`; no Go table is emitted.
This productive grammar would otherwise allow reductions around a cycle.
Direct self edges are not rejected by this guard, although unresolved conflicts
can still reject them. This compiler check does not add TypeScript runtime support.

For a direct self-reference resolved by negative precedence:

```sh
./bin/grammar-gen -grammar docs/milestones/03-typescript/examples/self-start.json -extended -out "$compiler_dir/self-start.go"
```

Expect 3 symbols, 2 productions, 3 parse states and 2 lexer states. EOF Accept
wins over the negative self reduction. This uses a distinct augmented identity;
zero/default or unrelated named/default ties still produce explicit conflicts.

### M03 compiler slice: counted lexical repetition

```sh
./bin/grammar-gen -grammar docs/milestones/03-typescript/examples/counted-tokens.json -extended -out "$compiler_dir/counted.go"
```

Expect 5 symbols, 1 production, 5 parse states and 8 lexer states, generated SHA256
`04ffca77c2e96910f9594c55bdfa997be29b023e973363b3b98d0572efb4cc83`.
The patterns use exact, finite-range and unbounded repetition. Without
`-extended`, Repeat is rejected. Expansion is bounded before allocation;
zero-width tokens and over-budget patterns fail explicitly. Go's counted-repeat
limit of 1000 and its nested-product checks remain a declared restriction.
Other unsupported regex semantics still block full TypeScript compilation.

## M04 slice: prove actual JSON parser-work reuse

1. Create two disposable inputs:

   ```sh
   probe_dir=$(mktemp -d /tmp/prettiest-reuse.XXXXXX)
   printf '%s' '{"change":1,"tail":{"x":[1,2,3],"str":"a😀"}}' > "$probe_dir/before.json"
   printf '%s' '{"change":100,"tail":{"x":[1,2,3],"str":"a😀"}}' > "$probe_dir/after.json"
   ```

2. Compare the fresh and incremental summaries:

   ```sh
   "$prettiest_bin" inspect --summary --incremental "$probe_dir/after.json"
   "$prettiest_bin" inspect --summary --previous "$probe_dir/before.json" "$probe_dir/after.json"
   ```

   The 49-byte example should report 2 reused subtrees/33 bytes and 32 cloned nodes.
   Lexer inspection falls from 133 to 39 bytes; parser dispatches from 66 to 23.
   Reused spans really skip descendant parsing, while copying/publication still
   takes work. These counters are not a claim of proportional wall-time speedup.

3. Inspect the actual new tree, or save JSON for a direct comparison:

   ```sh
   "$prettiest_bin" inspect --previous "$probe_dir/before.json" "$probe_dir/after.json"
   "$prettiest_bin" inspect --json --incremental "$probe_dir/after.json" > "$probe_dir/fresh-tree.json"
   "$prettiest_bin" inspect --json --previous "$probe_dir/before.json" "$probe_dir/after.json" > "$probe_dir/reused-tree.json"
   ```

   Compare source, root, nodes, complete and diagnostics. Reuse/recovery counters
   describe different work and are expected to differ. Introducing a missing
   comma or comment should report a fresh fallback with0reused spans; formatting
   invalid JSON still preserves it and returns no LSP edits.

4. Verify a later edit inside a previously reused root:

   ```sh
   printf '%s\n' '{"head":1,"tail":[{"a":1},{"b":[2,3]},{"c":4}]}' > "$probe_dir/first.json"
   printf '%s\n' '{"head":100,"tail":[{"a":1},{"b":[2,3]},{"c":4}]}' > "$probe_dir/middle.json"
   printf '%s\n' '{"head":100,"tail":[{"a":100},{"b":[2,3]},{"c":4}]}' > "$probe_dir/last.json"
   "$prettiest_bin" inspect --summary --previous "$probe_dir/first.json" --previous "$probe_dir/middle.json" "$probe_dir/last.json"
   "$prettiest_bin" inspect --summary --incremental "$probe_dir/last.json"
   ```

   The first edit changes the head; the next changes `a` inside the reused tail.
   Expect 2 reused subtrees/18 bytes on the final 52-byte source, 58 nodes and no
   syntax diagnostics. Inspected bytes/dispatches are 103/52 versus fresh 163/82.
   `--previous` accepts up to 16 snapshots in oldest-first order; the counters
   describe the final transition. Use `--json` or the normal tree view to inspect
   final positions and fields.

5. Verify unchanged snapshots and undo:

   ```sh
   "$prettiest_bin" inspect --summary --previous "$probe_dir/middle.json" "$probe_dir/middle.json"
   "$prettiest_bin" inspect --summary --previous "$probe_dir/first.json" --previous "$probe_dir/middle.json" --previous "$probe_dir/last.json" "$probe_dir/middle.json"
   ```

   The unchanged 50-byte snapshot reuses one whole tree with zero clones, lexer
   bytes and dispatches. The undo transition still reuses two subtrees/18 bytes
   and reports 101 inspected bytes/52 dispatches. Unchanged snapshots share
   immutable tree storage; changed-source suffix reuse copies nodes.

Limits: scannerless deterministic JSON only; conservative suffix eligibility;
edited-source node copying. Cache bounds can omit reuse metadata. Runtime/table
validation and source equality scanning still take work on an unchanged snapshot.
Full TypeScript/scanner-aware M04 is incomplete.

## M06 slice: local candidate package

From the checkout on macOS arm64 with Go 1.27.1 and Python 3.10+:

```sh
package_root=$(mktemp -d /tmp/prettiest-package.XXXXXX)
python3 scripts/package-candidate.py --guide docs/verification/overnight-2026-11-17.md --helper docs/verification/lsp-session.py --output-dir "$package_root"
cd "$package_root/prettiest-darwin-arm64"
shasum -a 256 -c SHA256SUMS
./prettiest --help
```

The directory includes the standalone binary, source/build manifest, all retained
notices, this guide, manual LSP helper, checksums and a deterministic tar.gz.
The package is built without runtime source/grammar files or a JavaScript runtime.
`--replace` preserves an earlier package as a named backup, including added notes.
Building is local only; it neither installs globally nor publishes anything.

The package directory's `SHA256SUMS` covers its payload and the tar.gz. The
archive includes `PAYLOAD-SHA256SUMS`; after extracting into a new directory,
run `shasum -a 256 -c PAYLOAD-SHA256SUMS` inside it. The payload list excludes
itself and the archive, avoiding circular checksums.

### M06 measurements

From the source checkout, measure the delivered frozen candidate:

```sh
measure_root=$(mktemp -d /tmp/prettiest-measure.XXXXXX)
python3 scripts/measure-candidate.py --binary dist/overnight-2026-11-17/prettiest-darwin-arm64/prettiest --output "$measure_root/results.json" --samples 5
```

Expect `status: completed`, five CLI/LSP samples, exact binary/driver/workload
hashes, raw timings, median, nearest-rank p95 and peak RSS. The 38,661-byte
workload uses 256 nested records; LSP sessions record diagnostics and edits for
inspection. This is performance-only, without output goldens or conformance
assertions. A new report path is required. `--no-memory` skips macOS process
metrics when unavailable. Filesystem cache/load are uncontrolled; with five
samples p95 is simply the largest sample. No general speedup follows from it.

CPU/allocation profiling commands and before/after data are in the checkout at
`docs/milestones/06-release/profiling-2026-11-17.md`. One instrumented workload
recorded 19.1% lower allocation after bounded compaction buffer sizing; this does
not establish a wall-time benefit. Profiling requires Go and is optional for
basic CLI/LSP verification.

The delivered package target is
`dist/overnight-2026-11-17/prettiest-darwin-arm64`; its manifest and checksum lists
identify the exact source and files. Overall M03/M04/M06 remain incomplete where
TypeScript and scanner-aware coverage is missing. User acceptance is pending.
