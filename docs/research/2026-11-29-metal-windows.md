# Apple M4 Metal window and threadgroup sweep

Run date: 29 November 2026. Research only; no product code or existing fixture was changed.

## Result

Go's ARM64 `bytes.Count` remained the better path for the tested formatter-sized inputs. With the 438 KB npm lockfile, the 101-sample repeated Metal winner took 171 µs including a shared-buffer copy and 179 µs with the input retained, versus 6.8 µs for one Go SIMD count. The 1.645 MB pair of workspace lockfiles took 183–205 µs on Metal in the 21-sample sweep, versus 25.5 µs for Go `bytes.Count` and 16.8 µs for the measured 8-worker Go batch.

At 32 MiB, the retained-buffer Metal result was close to a serial Go count but did not beat the CPU worker batch. In the independent 101-sample repeat, Go took 564 µs serially and 332 µs with four workers. Metal took 548 µs with a previously populated shared buffer and 1.371 ms when it copied the bytes into Metal buffers each batch. The serial and resident p10–p90 intervals overlap; treat their small median difference as unresolved. Metal's resident result was still 1.65 times slower than the Go four-worker batch.

The resident result is a lower bound for a CPU-to-GPU request when the bytes already exist in a reusable Metal buffer. On Apple silicon, shared Metal buffers use system memory accessible by both CPU and GPU; this harness's “upload” is a host `memcpy` into a second shared buffer, not a discrete-VRAM transfer. A producer that writes directly into a shared input could avoid that copy, but this experiment did not add such a path to Prettiest. [Apple's shared-storage documentation](https://developer.apple.com/documentation/metal/mtlresourceoptions/storagemodeshared) describes the unified-memory model and the required synchronization.

## Independent winner repeats

These runs used 101 timed samples per configuration, with 10 Metal and 5 CPU warmups. CPU and Metal read the same SHA-256-identified snapshot and count the same bytes. Worker windows use the same integer boundaries on both sides. CPU batch timings average repeated batches per sample to reduce timer noise; each individual batch still scans the full listed dataset once.

| Dataset and work | Go serial | Go worker batch | Metal copy each batch | Metal retained input |
| --- | ---: | ---: | ---: | ---: |
| npm CLI lock, 437,638 B / 37,704 quotes | 6.8 µs [6.8–6.9] | 6.9 µs, 1 worker [6.9–7.1]; 9.4 µs, 2 workers [9.0–9.5] | 171.2 µs [158.7–245.8], vector tile 256 B, 1 worker, threadgroup 512 | 178.5 µs [167.4–192.0], vector tile 256 B, 2 workers, threadgroup 256 |
| Synthetic lockfile batch, 33,554,432 B / 2,190,067 quotes | 563.7 µs [548.0–594.1] | 332.1 µs, 4 workers [306.9–451.3] | 1,370.8 µs [1,308.0–2,113.8], vector tile 16 B, 4 workers, threadgroup 64; input copy median 763.6 µs | 547.8 µs [529.7–693.0], vector tile 64 B, 4 workers, threadgroup 32 |

Bracketed ranges are p10–p90 across the 101 raw samples. The unfiltered sample arrays, per-batch GPU spans, upload intervals and buffer sizes are preserved in [the npm Metal winner-repeat JSON](evidence/tuning-gpu/results/metal_npm_cli_winner_repeat.json), [the paired Go JSON](evidence/tuning-gpu/results/cpu_npm_cli_winner_repeat.json), and the corresponding [32 MiB Metal](evidence/tuning-gpu/results/metal_synthetic_32m_winner_repeat.json) and [Go](evidence/tuning-gpu/results/cpu_synthetic_32m_winner_repeat.json) results.

The exact winner candidates were selected in a separate 51-sample threadgroup sweep and then repeated. Their rankings moved somewhat between processes: for example, the npm retained-input winner was 118 µs at 2 workers and threadgroup 256 in the 51-sample sweep, then 179 µs for that same configuration in the 101-sample repeat. The slowdown relative to CPU remains large in both runs. For 32 MiB, the repeated upload result was within 4% of the 51-sample winner; the resident medians were within 3%. Read the raw samples for tails and variation.

## Broad window and worker sweep

The first matrix used 21 timed samples, two warmups, and a 128-thread Metal threadgroup. It compared scalar per-thread scans at 64/256/1,024 B per thread with a vectorized `uint4`/SIMD-group-reduction kernel at 16/64/256 B per thread. Each dataset was split into 1, 2, 4, or 8 contiguous windows, and all worker windows together contained exactly the same bytes as the single Go serial count. For the Metal columns, this table shows the fastest observed configuration across the tested GPU kernel variants and worker counts; it is a tuning result, so the selected medians are optimistic estimates.

| Dataset | Bytes | Go serial `bytes.Count` | Go 8-worker batch | Metal copy each batch | Metal retained input |
| --- | ---: | ---: | ---: | ---: | ---: |
| Small JSON | 47 | 7 ns | 2.3 µs | 148.4 µs (vector, 1 worker) | 141.9 µs (scalar, 1 worker) |
| npm CLI lock | 437,638 | 6.8 µs | 6.7 µs | 151.8 µs (vector, 1 worker) | 151.0 µs (vector, 1 worker) |
| Two workspace lockfiles as one byte batch | 1,645,132 | 25.5 µs | 16.8 µs | 204.5 µs (vector, 2 workers) | 182.5 µs (vector, 2 workers) |
| Synthetic repeated lockfile batch | 33,554,432 | 565.3 µs | 295.7 µs | 1,406.7 µs (vector, 2 workers) | 546.1 µs (vector, 4 workers) |

The full per-sample matrix for all eight datasets is in [the raw result directory](evidence/tuning-gpu/results/). It includes the 152 B layout sample, 125 KB Tree-sitter lock, both individual workspace lockfiles and every configuration. [The audit summary](evidence/tuning-gpu/results/audit-summary.json) confirms that all 14 CPU/Metal result pairs used the same input paths, lengths, hashes and window boundaries; every recorded Go and Metal quote count matched its scalar oracle.

## Threadgroup sweep

The M4 reported a Metal execution width of 32 threads and a pipeline maximum of 1,024 threads per threadgroup. The follow-up swept 32, 64, 128, 256 and 512 threads, all valid multiples of the reported execution width. Apple recommends sizing compute threadgroups as multiples of `threadExecutionWidth`; the tested widths and pipeline limits are recorded in the [npm sweep](evidence/tuning-gpu/results/metal_npm_cli_threadgroup.json) and [32 MiB sweep](evidence/tuning-gpu/results/metal_synthetic_32m_threadgroup.json). [Apple: `threadExecutionWidth`](https://developer.apple.com/documentation/metal/mtlcomputepipelinestate/threadexecutionwidth) · [Apple: SIMD groups and threadgroups](https://developer.apple.com/documentation/metal/creating-threads-and-threadgroups).

| Dataset | Mode | Best tested window / launch | 51-sample median |
| --- | --- | --- | ---: |
| npm CLI lock | Copy each batch | Vector 256 B, 1 worker, 512 threads | 142.6 µs |
| npm CLI lock | Retained input | Vector 256 B, 2 workers, 256 threads | 118.3 µs |
| 32 MiB synthetic | Copy each batch | Vector 16 B, 4 workers, 64 threads | 1,316.2 µs |
| 32 MiB synthetic | Retained input | Vector 64 B, 4 workers, 32 threads | 537.0 µs |

The vector kernel loads aligned 16-byte `uint4` values and uses `simd_sum` to reduce each SIMD group before writing a partial count. The 16 B tile makes neighboring lanes read neighboring 16-byte vectors. Larger tile widths make each thread loop over multiple vectors, so neighboring lanes access wider-spaced tile starts; the measurements do not establish one universally coalesced tile. The scalar kernel writes one partial per thread, while the vector kernel writes one partial per SIMD group and reduces fewer values on the host.

## Inputs, memory and limits

The 47 B input and lockfile fixture provenance is recorded in the [JSON fixture README](../../internal/format/testdata/json-fixtures/README.md): Tree-sitter `3fb7be49145acfb07e33b61ed5689e2b6771b2e9` and npm CLI `v12.2.2` are upstream snapshots. The two workspace pnpm lockfiles were present as untracked files in the dirty checkout; no upstream provenance is claimed for them. Their sizes and SHA-256 digests, plus every other input hash, are recorded in the raw JSON. The 32 MiB input repeats the two lockfiles as raw bytes 21 times, truncates to exactly 33,554,432 bytes, and inserts no separators. It is a scale probe, not a valid JSON document. Its output hash and generation inputs are in [synthetic-batch.json](evidence/tuning-gpu/synthetic-batch.json).

| Case | Explicit Metal input and partial buffers | Process high-water RSS |
| --- | ---: | ---: |
| npm winner repeat, 438 KB | 438,016 B | 15 MB Metal; 6 MB Go |
| 32 MiB resident winner repeat | 33,619,968 B | 148 MB Metal; 73 MB Go |

The buffer totals are per configuration and include shared input buffers plus partial-count outputs. The process RSS includes Swift/Go and Metal runtime memory; `getrusage` does not isolate driver allocations or GPU residency. The Metal harness scopes autorelease pools around samples and configurations to bound command-buffer object retention. CPU memory stays essentially at the input plus runtime and worker state; its hot `bytes.Count` scan allocates no per-call buffer.

This is a byte-count microkernel, not a formatter or parser benchmark. Quote bytes include escaped quotes. Prettiest's lexer selects tokens by parser state, handles UTF-8, and applies recovery behavior; raw quote counts cannot replace that work ([`lexer.next`](../../internal/parse/lexer.go#L39)). The Metal host submits the window command buffers serially from one CPU thread, then waits for the batch and reduces counts; worker counts vary GPU queue depth rather than host encoding parallelism. File read, device discovery, runtime shader compilation, pipeline setup and Metal buffer allocation are outside the warm timings. The GPU batch time includes a CPU copy when selected, command encoding/submission, waiting and host reduction. The batch GPU span uses the earliest command-buffer start and latest end timestamps ([Apple: `gpuStartTime`](https://developer.apple.com/documentation/metal/mtlcommandbuffer/gpustarttime)). The runs do not measure formatter latency, sustained multi-file throughput, energy or thermal behavior.

The scope remains research: product behavior is still defined to stay native Go and CGO-disabled ([canonical decisions](../decisions.md)). No product edit or automated test was made.

## Reproduction and evidence

The research harness sources are [cpu_sweep.go](evidence/tuning-gpu/cpu_sweep.go), [metal_sweep.swift](evidence/tuning-gpu/metal_sweep.swift), [make_synthetic_batch.py](evidence/tuning-gpu/make_synthetic_batch.py) and [audit_results.py](evidence/tuning-gpu/audit_results.py). Go 1.27.1 on Darwin/arm64 uses `bytes.Count` for the native SIMD comparison; the pinned implementation is visible in the [Go `bytes.Count` source](https://github.com/golang/go/blob/go1.27.1/src/bytes/bytes.go#L57-L75) and [ARM64 byte-count assembly](https://github.com/golang/go/blob/go1.27.1/src/internal/bytealg/count_arm64.s#L20-L89). The MSL source is compiled at runtime with Swift 6.4.2; GPU dispatch required the reviewed local device-access path because the ordinary workspace sandbox returned no Metal device.

The synthetic batch can be rebuilt from the two workspace files with:

```sh
python3 docs/research/evidence/tuning-gpu/make_synthetic_batch.py \
  --size 33554432 \
  --output /Volumes/Data/tmp/prettiest-metal-windows/inputs/synthetic-lockfile-32m.bin \
  pnpm-lock.json pnpm-lock-2.json
```

After building the Go and Swift harnesses into `/Volumes/Data/tmp/prettiest-metal-windows/`, rerun the same inputs with the arguments stored in the result labels. The width sweeps use `--threadgroups 32,64,128,256,512`; the broad matrix uses `--threadgroups 128`. Run `python3 docs/research/evidence/tuning-gpu/audit_results.py docs/research/evidence/tuning-gpu/results` to verify paired hashes, equal bytes/windows and oracle counts.
