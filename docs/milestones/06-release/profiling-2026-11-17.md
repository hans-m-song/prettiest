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
| Completed iterations | 50 | Pending |
| Timed-loop elapsed | 1.601 s | Pending |
| TotalAlloc delta | 2,903,952,408 bytes | Pending |
| Allocated bytes per iteration | 58,079,048 | Pending |

The initial sampled allocation profile attributes about 30% of flat allocated
space to recovery tree compaction, followed by node-arena growth at about 20%.
These sampled proportions differ from exact `TotalAlloc`. CPU samples include
substantial runtime/GC/system activity; they do not prove a single cause of wall
latency. The proposed change sizes existing compaction buffers from a bounded
selected-stack hint, preserving traversal and published trees.

Before-change identities:

- Profiler binary SHA256: `eb66f385708a326165f356c4750cfedb8b82b7b93db353b9ac59ae7926a385d7`.
- `internal/parse/recovery.go` SHA256: `64db503b4854a2abdee8c7cf90ba5d863bf53e231a90a8b4ea7ccdd9d9a67ad3`.
- Profiler source SHA256: `e67dc91ac0b2a95cb834334f0782c9450db8ea7e8c19ee953f30cc82cf00f473`.
- Input SHA256: `9d70d37fa86b0319a843cff323bc2e3753ef7a35ddfeecbc44c99232dd6c410d`.
- Output SHA256: `1c870a5e3a91f263521f157ad1cf4f53d4584e587903096b63c0339c9b40bfc5`.

Retained local evidence: [summary](profiling-2026-11-17/before/summary.json),
[CPU profile](profiling-2026-11-17/before/cpu.pprof),
[allocation profile](profiling-2026-11-17/before/allocs.pprof).
The allocation profile is sampled cumulative process allocation after a final
GC; it includes setup. The summary's `allocatedBytes` is the exact timed-loop
`runtime.MemStats.TotalAlloc` delta, including profiling overhead. Neither is RSS.

Reproduce on a new output directory:

```sh
go build -trimpath -buildvcs=false -o bin/profile-format ./scripts/profile-format
./bin/profile-format -iterations 50 -records 256 -out /tmp/prettiest-format-profile-new
go tool pprof -top ./bin/profile-format /tmp/prettiest-format-profile-new/cpu.pprof
go tool pprof -top -alloc_space ./bin/profile-format /tmp/prettiest-format-profile-new/allocs.pprof
```

The output directory must not exist. The tool records output hashes and final
diagnostics for human inspection; it contains no golden-output assertions.
After-change measurements and their limits will be recorded before claiming a
benefit. Full M06 remains incomplete while broader release coverage is missing.
