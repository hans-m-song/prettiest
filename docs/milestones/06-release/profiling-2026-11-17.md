# JSON formatter allocation profile — 2026-11-17

This is a local performance investigation of an unaccepted candidate. It is not
a correctness test, a release benchmark or a comparison with Prettier.

The deterministic workload contains 256 nested records (38,509 UTF-8 bytes),
formatted 50 times through the fresh shared `format.Format` path with policy
`json-1`. The host is Apple M4, 24 GiB, macOS 27.0.1 arm64, Go 1.27.1. CPU and
allocation profiling add overhead; the timing is not an uninstrumented latency.
No CPU isolation, fixed GC setting or controlled machine load was applied.

| Measurement | Before buffer sizing | After buffer sizing |
| --- | ---: | ---: |
| Completed iterations | 50 | 50 |
| Timed-loop elapsed | 1.601 s | 1.540 s |
| TotalAlloc delta | 2,903,952,408 bytes | 2,348,483,432 bytes |
| Allocated bytes per iteration | 58,079,048 | 46,969,669 |

The initial sampled allocation profile attributes about 30% of flat allocated
space to recovery tree compaction, followed by node-arena growth at about 20%.
These sampled proportions differ from exact `TotalAlloc`. CPU samples include
substantial runtime/GC/system activity; they do not prove a single cause of wall
latency. The change sizes existing compaction buffers from a bounded selected-stack
hint, preserving traversal and published trees. Independent source review found
no substantiated defect; build/vet/gofmt/diff checks passed. The hint applies only
to cost-zero recovery and is capped by the arena and 65,536 nodes. Error recovery
retains its prior allocation path.

The measured allocation delta fell 19.1% on this workload. Both runs produced the
same final output size/hash and no diagnostics. One instrumented run per variant
does not establish a wall-time improvement or a general performance advantage.
The current largest sampled allocation site is node-arena growth; further tuning
requires broader workloads and acceptance/protection evidence.

Before-change identities (source preserved at checkpoint `fe61acf`):

- Profiler binary SHA256: `eb66f385708a326165f356c4750cfedb8b82b7b93db353b9ac59ae7926a385d7`.
- `internal/parse/recovery.go` SHA256: `64db503b4854a2abdee8c7cf90ba5d863bf53e231a90a8b4ea7ccdd9d9a67ad3`.
- Profiler source SHA256: `e67dc91ac0b2a95cb834334f0782c9450db8ea7e8c19ee953f30cc82cf00f473`.
- Input SHA256: `9d70d37fa86b0319a843cff323bc2e3753ef7a35ddfeecbc44c99232dd6c410d`.
- Output SHA256: `1c870a5e3a91f263521f157ad1cf4f53d4584e587903096b63c0339c9b40bfc5`.

After-change profiler binary SHA256:
`056997d8f1cad60efac29f7618f3a7f2c7d66885a9fdaa5d344fe956b584443d`.
After `recovery.go` SHA256:
`bf775b5a0ed1d24bffa2c93ae10da60e7699c00bc12324c2fb7dda950ca7dbe6`.
The after variant is `fe61acf` plus the retained
[capacity-only patch](profiling-2026-11-17/compaction-capacity.patch).
It is also checked in as `1e07f0c` on local branch
`evidence/compaction-profile-2026-11-17`.
Both binaries were rebuilt in an isolated checkout with forced Go settings and
matched these exact hashes. Later incremental/compiler work is outside this
paired allocation measurement.

Retained local evidence: [summary](profiling-2026-11-17/before/summary.json),
[CPU profile](profiling-2026-11-17/before/cpu.pprof),
[allocation profile](profiling-2026-11-17/before/allocs.pprof).
After: [summary](profiling-2026-11-17/after/summary.json),
[CPU profile](profiling-2026-11-17/after/cpu.pprof),
[allocation profile](profiling-2026-11-17/after/allocs.pprof).
The allocation profile is sampled cumulative process allocation after a final
GC; it includes setup. The summary's `allocatedBytes` is the exact timed-loop
`runtime.MemStats.TotalAlloc` delta, including profiling overhead. Neither is RSS.

Reproduce on a new output directory:

```sh
go build -trimpath -buildvcs=false -o bin/profile-format ./scripts/profile-format
profile_root=$(mktemp -d /tmp/prettiest-profile.XXXXXX)
./bin/profile-format -iterations 50 -records 256 -out "$profile_root/run"
go tool pprof -top ./bin/profile-format "$profile_root/run/cpu.pprof"
go tool pprof -top -alloc_space ./bin/profile-format "$profile_root/run/allocs.pprof"
```

The output directory must not exist. The tool records output hashes and final
diagnostics for human inspection; it contains no golden-output assertions.
Full M06 remains incomplete while broader release coverage is missing.
