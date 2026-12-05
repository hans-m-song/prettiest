# GoTreeSitter and native Tree-sitter through PureGo

Measured on 20 November 2026 on macOS arm64 with Go 1.27.1. Both scratch Go executables were built with `CGO_ENABLED=0`. GoTreeSitter v0.57.0 is one executable. PureGo v0.11.3 loads a separate arm64 library built with Clang `-O2` from upstream Tree-sitter v0.27.2 and generated JSON and TypeScript sources. The measured native build uses the raw upstream grammar revisions listed in GoTreeSitter's lock. A second native build uses Prettiest's pins. The GoTreeSitter release also applies its own grammar fixes. Both implementations ran through the scratch harness. [GoTreeSitter release](https://github.com/odvcencio/gotreesitter/releases/tag/v0.57.0) · [GoTreeSitter grammar lock](https://github.com/odvcencio/gotreesitter/blob/v0.57.0/grammars/languages.lock) · [Prettiest source pins](../milestones/00-contracts/upstream-sources.md)

## Fresh parsing and traversal

| Fixture | Backend and walk | Parse | Walk | Parse plus walk | Peak RSS |
| --- | --- | ---: | ---: | ---: | ---: |
| TypeScript compiler parser.ts | GoTreeSitter | 84.47 ms | 8.11 ms | 92.39 ms | 68.0 MiB |
| Same TypeScript file | Native via PureGo, one record per call | 18.42 ms | 27.15 ms | 45.44 ms | 22.9 MiB |
| Same TypeScript file | Native via PureGo, 256 records per call | 18.28 ms | 9.07 ms | 27.36 ms | 18.7 MiB |
| npm lockfile | GoTreeSitter | 54.53 ms | 3.79 ms | 58.31 ms | 52.2 MiB |
| Same lockfile | Native via PureGo, one record per call | 10.29 ms | 29.14 ms | 39.54 ms | 18.2 MiB |
| Same lockfile | Native via PureGo, 256 records per call | 10.27 ms | 8.07 ms | 18.37 ms | 13.7 MiB |

Each configuration ran in six fresh processes with eight iterations per process. Timing medians omit the first two iterations per process. Peak RSS is the median per-process maximum reported by Darwin `wait4` and includes setup and all iterations. Walks included anonymous nodes, node and field names, byte spans, depth, child counts, and named, extra, ERROR, and MISSING flags. The batched walk sent the same records to Go and computed the same digest as the one-record walk. A native-only walk and digest completed parse plus walk in 24.21 ms on TypeScript and 15.24 ms on JSON. That variant avoids handing node records to Go. Measurements do not include building a formatter document or emitting formatted text. [TypeScript fixture](https://github.com/microsoft/TypeScript/blob/v5.9.3/src/compiler/parser.ts) · [Raw timings, bounds, hashes and RSS](/Volumes/Data/tmp/prettiest-parser-spike.zoMD3x/benchmark.json)

## Incremental edit sessions

| Fixture and edit | GoTreeSitter median / p95 | Native via PureGo median / p95 | Peak RSS, GoTreeSitter / native |
| --- | ---: | ---: | ---: |
| TypeScript, whitespace | 77.13 / 79.68 ms | 0.128 / 0.145 ms | 121.8 / 18.3 MiB |
| TypeScript, identifier | 78.72 / 82.81 ms | 0.127 / 0.141 ms | 122.0 / 18.3 MiB |
| Lockfile, whitespace | 97.94 / 105.71 ms | 0.200 / 0.228 ms | 249.9 / 13.3 MiB |
| Lockfile, package key | 97.98 / 105.97 ms | 0.199 / 0.271 ms | 289.7 / 13.3 MiB |

Each configuration ran five sessions of 32 alternating one-byte insertions and deletions near the middle of the file. Each session kept one prior tree and released it after the reparse. Timing includes the tree edit and parse, and omits the first two edits in each session. No traversal was timed during these sessions. The two edit patterns sample a fixed location each and do not model all editor workloads. Timings come from the pre-batch build, whose edit path is the same. [Unmodified first sweep](/Volumes/Data/tmp/prettiest-parser-spike.zoMD3x/pre-batch/benchmark.json)

GoTreeSitter reported old-tree reuse on all 160 measured JSON edits per edit pattern. On the first two whitespace edits, its profiling API counted 296,976 reused bytes and about 12 ms of reuse-cursor work. TypeScript reported no old-tree reuse on either pattern. The first two profiled TypeScript edits recorded zero reused bytes and the reason `recovery_frontier_unproven`. In a separate diagnostic run with forced GC at checkpoints, GoTreeSitter's post-GC heap went from 62.7 to 119.5 MiB over 64 TypeScript edits and from 48.0 to 121.4 MiB over 64 JSON edits. These figures include the live tree and parser state. RSS accumulated to 144.5 and 283.1 MiB respectively in that diagnostic run. They are not evidence of an unbounded leak. [TypeScript reuse](/Volumes/Data/tmp/prettiest-parser-spike.zoMD3x/ts-reuse.jsonl) · [JSON reuse](/Volumes/Data/tmp/prettiest-parser-spike.zoMD3x/json-reuse.jsonl) · [TypeScript heap](/Volumes/Data/tmp/prettiest-parser-spike.zoMD3x/ts-retained.txt) · [JSON heap](/Volumes/Data/tmp/prettiest-parser-spike.zoMD3x/json-retained.txt)

## Tree agreement

The two large unedited fixtures yielded identical exposed node records between GoTreeSitter and both native builds, with 96,791 TypeScript nodes and 119,041 JSON nodes. Both edited versions and the undo matched between backends and against fresh parsing. The two small malformed examples matched as well. In the valid TypeScript control, both native builds produced a MISSING `!` for the generic tagged template `tag<string[]>` followed by a template literal. GoTreeSitter parsed it cleanly, consistent with the documented grammar fix shipped in v0.57.0. This is a concrete grammar difference and does not generalise to a full corpus. [Tree audit](/Volumes/Data/tmp/prettiest-parser-spike.zoMD3x/audit.json) · [GoTreeSitter tagged template fix](https://github.com/odvcencio/gotreesitter/pull/1515)

The two-language scratch binaries measured 15.31 MiB for GoTreeSitter and 3.90 MiB plus a 1.55 MiB arm64 dylib for PureGo. Native Tree-sitter with a batched Go bridge led on speed and memory in this spike. GoTreeSitter fits a one-file distribution and already includes a correction to one valid syntax case. A native adoption decision still needs to resolve the dylib packaging requirement and grammar updates. [D04 distribution decision](../decisions.md#agreed-direction)

The executable harness, bridge and dependencies are retained in [scratch](/Volumes/Data/tmp/prettiest-parser-spike.zoMD3x/bench.py). With the built artifacts present, run `python3 bench.py audit` or `python3 bench.py measure` from that directory. [Shared Go harness](/Volumes/Data/tmp/prettiest-parser-spike.zoMD3x/main.go) · [GoTreeSitter adapter](/Volumes/Data/tmp/prettiest-parser-spike.zoMD3x/gts.go) · [PureGo adapter](/Volumes/Data/tmp/prettiest-parser-spike.zoMD3x/native.go) · [C bridge](/Volumes/Data/tmp/prettiest-parser-spike.zoMD3x/bridge.c.txt) · [Module pins](/Volumes/Data/tmp/prettiest-parser-spike.zoMD3x/go.mod)
