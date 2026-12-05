# SIMD and Metal byte-count spike

Run date: 29 November 2026. Research only; no product source changed.

## Result

For an equivalent quote-byte count, Go's ARM64 standard-library path was faster than the scalar Go loop on the 125 KB and 438 KB JSON fixtures. Metal ran correctly on the Apple M4, but a synchronous GPU request was much slower once command submission, waiting, and the CPU-side result reduction were included. The 438 KB Metal request took a median 430 microseconds; Go's standard-library count took 7.13 microseconds.

The experiment does not establish a formatter optimization. Counting quote bytes includes escaped quotes, does not find JSON string boundaries, and does not match the stateful work in the parser. Keep the product native Go and CGO-disabled as recorded in [canonical decisions](../decisions.md). If later profiling points to byte scanning, evaluate Go standard-library scanning at the real lexer boundary first; preserve its contextual token choice, UTF-8 handling, recovery, and work budget in [lexer.go](../../internal/parse/lexer.go#L39) and [M06-T01](../milestones/06-release/M06-T01-performance.md).

## Device and access

- Hardware: Apple M4, 10-core GPU; `system_profiler SPDisplaysDataType` reported Metal support.
- OS and tools: macOS 27.2.1 (build 26B131), Go 1.27.1, Swift 6.4.2, Xcode 27.2.
- The ordinary workspace sandbox returned an empty `MTLCopyAllDevices()` list and nil from `MTLCreateSystemDefaultDevice()`. The narrowly scoped auto-review escalation ran the same local executable without a manual prompt; it found the Apple M4, compiled the shader at runtime, dispatched work, and returned correct results. This records a sandbox boundary, not a device incompatibility.
- `xcrun metal` reported that the optional Metal Toolchain component is absent. The host harness compiled with the installed Swift compiler and used `MTLDevice.makeLibrary(source:options:)` for runtime shader compilation; no toolchain download was needed. Apple documents runtime source compilation and synchronous pipeline creation in [makeLibrary](https://developer.apple.com/documentation/metal/mtldevice/makelibrary%28source%3Aoptions%3A%29) and [makeComputePipelineState](https://developer.apple.com/documentation/metal/mtldevice/makecomputepipelinestate%28function%3A%29).

## Method

The Go harness compares a byte-by-byte scalar loop with `bytes.Count(source, []byte{'"'})`. On Go 1.27.1 ARM64, `bytes.Count` delegates single-byte needles to `internal/bytealg.Count`; the assembly peels an alignment prefix, counts 32-byte chunks with NEON compare and pairwise-add instructions, then handles the tail. This behavior is visible in the pinned [bytes.Count source](https://github.com/golang/go/blob/go1.27.1/src/bytes/bytes.go#L57-L75) and [ARM64 implementation](https://github.com/golang/go/blob/go1.27.1/src/internal/bytealg/count_arm64.s#L20-L89). The 47-byte case may spend most or all of its work in the alignment peel and scalar tail; the longer inputs exercise the vector loop.

Each CPU method had two untimed warmups and nine timed samples. Each sample scanned approximately 64 MiB of input in repeated calls. Methods ran in scalar-then-standard-library order. Go was limited to one P and the benchmark goroutine stayed on one OS thread. The output includes a checksum and each result was checked against the scalar quote count. Full formatter timing used a separate process, one untimed call, then nine calls to the current JSON `format.Format`; output bytes were checked for consistency, not against an upstream golden. File reads were outside timed regions.

The Swift/Metal harness compiles one MSL kernel at runtime. Each GPU thread scans a 256-byte block and writes one partial quote count; the host reduces those partials. Each input had 30 warm requests using a retained device, queue, pipeline, input buffer, and output buffer. Every request copies the input into a shared Metal buffer, creates and encodes a command buffer, commits it, waits for completion, and reduces the partials. The whole-request interval includes upload, command-buffer creation/encoding, commit/wait, and reduction. It excludes process launch, file read, and one-time buffer allocation. The GPU timestamp is Apple’s command-buffer GPU start-to-end interval after `waitUntilCompleted()`, not a shader-instruction-only timer; see [gpuStartTime](https://developer.apple.com/documentation/metal/mtlcommandbuffer/gpustarttime).

## Inputs and results

The quote count is identical in the scalar Go, standard-library Go, and Metal implementations. CPU times are medians per call. Metal ranges are the observed minimum and maximum of the 30 warm request samples.

| Fixture | Input bytes | Quote bytes | Go scalar | Go `bytes.Count` | Metal command-buffer interval | Metal input copy | Metal warm request, median (range) | Metal payload and buffers |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Small JSON | 47 | 8 | 14.71 ns | 8.16 ns | 6.06 µs | 0.08 µs | 112.44 µs (96.29–476.67 µs) | 98 B |
| Layout JSON | 152 | 8 | 51.01 ns | 11.00 ns | 12.71 µs | 0.17 µs | 174.52 µs (164.29–508.96 µs) | 308 B |
| Tree-sitter web lock | 124,947 | 9,100 | 35.08 µs | 2.09 µs | 30.25 µs | 2.02 µs | 408.81 µs (230.00–1,500.58 µs) | 251,850 B |
| npm CLI lock | 437,638 | 37,704 | 120.15 µs | 7.13 µs | 27.81 µs | 6.58 µs | 429.79 µs (308.17–1,276.25 µs) | 882,116 B |

The standard-library path was about 16.8 times faster than the scalar loop on each large lock fixture. On the 438 KB case, the GPU command-buffer interval alone was about 3.9 times the standard-library count time; the complete warm GPU request was about 60 times longer with the default unoptimized Swift host build. This includes a host reduction over 1,710 partial counts. The upload copy alone was close to the CPU count time. Small-input GPU timing was dominated by command submission and waiting. Large GPU samples had substantial upper-tail jitter, so the table includes ranges and should be treated as one-machine measurements.

The same Go harness measured the full formatter separately. The 47-byte fixture formatted in a 55.08 µs median and allocated 138,544 bytes per call. The 437,638-byte npm lock formatted in a 164.92 ms median, returned 436,926 bytes, and allocated 176,581,680 bytes per call. Those are warm in-process measurements from the shared, dirty checkout at HEAD `3caf336`; they are context only and do not attribute time to the quote counter. The checkout had pre-existing uncommitted product changes, so these formatter timings are not a clean-artifact baseline.

## Setup cost and memory

On the first direct Metal run of this shader, device creation took 44.50 ms, queue creation 4.16 ms, source-library compilation 223.68 ms, and pipeline creation 73.59 ms. The first post-setup request took 2.23 ms. Subsequent fresh processes on the same source measured 0.45–0.76 ms for source-library creation and 0.32–0.72 ms for pipeline creation. That change is consistent with compiler or driver caching and initialization effects; this experiment did not isolate which. The first request measurement excludes the device, queue, shader, and pipeline setup stages.

Apple silicon’s `MTLStorageModeShared` resources reside in system memory accessible to both CPU and GPU. The experiment retains the source `Data` and a shared input buffer, plus one 32-bit partial per 256 input bytes. Therefore the reported payload-and-buffer total is two input copies plus the partial-output buffer: 98 bytes for the 47-byte input and 882,116 bytes for the 438 KB input. CPU `bytes.Count` uses the already-resident Go input and creates no Metal-style input or partial-output buffers. See Apple’s [shared storage mode documentation](https://developer.apple.com/documentation/metal/mtlresourceoptions/storagemodeshared); CPU/GPU access must be synchronized, and this harness waits for command-buffer completion before reading output.

Darwin process high-water RSS from `getrusage` was 12,550,144 bytes after setup and 13,336,576 bytes at the end for the 47-byte case; for the 438 KB case it was 12,992,512 and 14,221,312 bytes. These process totals include Swift and Metal runtime memory and do not isolate driver allocations or GPU residency. The CPU full-formatter allocation number is cumulative allocation per call, not peak RSS.

## Limits and interpretation

- This is a byte-count microkernel, not an equivalent formatter implementation or a profile of the parser. The current lexer chooses tokens by parser state, advances through UTF-8 runes, and applies recovery and work limits; raw quote counting cannot replace that behavior.
- The Metal kernel uses a straightforward scalar loop per GPU thread. It is a bounded transfer-and-dispatch probe, not a tuned Metal kernel. The host must still copy input, submit work, wait, and collect output for this request/response shape.
- The Go `bytes.Count` comparison is the useful native SIMD result: it needs no new product dependency or runtime. A change to the actual lexer still needs profile evidence and its own behavioral scope.
- Shared GPU memory is not a separate VRAM transfer on this M4, but the app still holds the Go input and Metal buffer separately. The experiment measured no energy, thermal response, concurrent workload throughput, or sustained multi-file workload.
- No product code, automated tests, or test fixtures changed. The research harness was built and vetted; all four GPU outputs matched independent scalar counts, and the full-format output stayed stable over each measured run.

## Reproduction

From the repository root, build the Go harness offline and compile the Swift host. The build uses the project’s CGO-disabled Go configuration. Output binaries and caches go under `/Volumes/Data/tmp` and `/Volumes/Data/cache`.

    env -u GOROOT GOENV=off GOWORK=off GOTOOLCHAIN=local GOFLAGS= GOEXPERIMENT= GOCACHEPROG= CGO_ENABLED=0 GOCACHE=/Volumes/Data/cache/prettiest-go-build GOMODCACHE=/Volumes/Data/cache/prettiest-gomodcache GOPROXY=off GOTMPDIR=/Volumes/Data/tmp/prettiest-go /opt/homebrew/bin/go build -mod=readonly -o /Volumes/Data/tmp/prettiest-metal-spike/cpu-bench ./docs/research/evidence/vector-metal
    /usr/bin/swiftc -sdk /Volumes/Data/Applications/Xcode.app/Contents/Developer/Platforms/MacOSX.platform/Developer/SDKs/MacOSX.sdk -module-cache-path /Volumes/Data/tmp/prettiest-metal-spike/module-cache docs/research/evidence/vector-metal/metal.swift -framework Metal -o /Volumes/Data/tmp/prettiest-metal-spike/metal-bench

Run the CPU count on each fixture with nine samples; add `-format-only -format-samples 9` to collect the separate full-formatter baseline. Run the Metal executable with 30 samples per fixture:

    /Volumes/Data/tmp/prettiest-metal-spike/cpu-bench -samples 9 internal/format/testdata/upstream/json.input
    /Volumes/Data/tmp/prettiest-metal-spike/cpu-bench -samples 9 internal/format/testdata/json-fixtures/layout/input.json.txt
    /Volumes/Data/tmp/prettiest-metal-spike/cpu-bench -samples 9 internal/format/testdata/json-fixtures/tree-sitter-web-lock/input.json.txt
    /Volumes/Data/tmp/prettiest-metal-spike/cpu-bench -samples 9 internal/format/testdata/json-fixtures/npm-cli-lock/input.json.txt
    /Volumes/Data/tmp/prettiest-metal-spike/cpu-bench -format-only -format-samples 9 internal/format/testdata/upstream/json.input
    /Volumes/Data/tmp/prettiest-metal-spike/cpu-bench -format-only -format-samples 9 internal/format/testdata/json-fixtures/npm-cli-lock/input.json.txt
    /Volumes/Data/tmp/prettiest-metal-spike/metal-bench internal/format/testdata/upstream/json.input 30
    /Volumes/Data/tmp/prettiest-metal-spike/metal-bench internal/format/testdata/json-fixtures/layout/input.json.txt 30
    /Volumes/Data/tmp/prettiest-metal-spike/metal-bench internal/format/testdata/json-fixtures/tree-sitter-web-lock/input.json.txt 30
    /Volumes/Data/tmp/prettiest-metal-spike/metal-bench internal/format/testdata/json-fixtures/npm-cli-lock/input.json.txt 30

In this workspace, the last four commands require direct Metal device access; the default sandbox returns no Metal devices. The research sources are [cpu.go](evidence/vector-metal/cpu.go) and [metal.swift](evidence/vector-metal/metal.swift). Fixture sizes, provenance, and the upstream fixture hashes are recorded in the [JSON fixture README](../../internal/format/testdata/json-fixtures/README.md). The small 47-byte fixture hash is `5d75d2a23eb20deb620f3c1d4d67079efc7e22ae0c62653f5de7493fbb30f145`.

Harness SHA-256: cpu.go `47ffbe6ebd5478dc59a1d56cda13abd7bcf7be65c318a9095f642f23f11e4329`; metal.swift `e796f71ca6ea255f2cfe5536c6dd18483e34ef82d3417bd71a8215514ec4fcf6`.

### Optimized Swift host follow-up

Independent review identified the default Swift host optimization setting as a source of bias in the reduction loop. Rebuilding the same Swift source with `swiftc -O` and repeating the 437,638-byte fixture for 30 warm requests on the M4 returned the same 37,704 quotes. The median full request was 206.71 µs (range 200.75–438.00 µs), with 31.44 µs in the GPU command-buffer interval and 6.10 µs for input copy. The first request after setup took 7.21 ms. Peak process RSS at the end was 14,041,088 bytes. The optimized host brought the observed end-to-end ratio down from 60× to **29×** the 7.13 µs Go SIMD count. These were separate local runs, so the whole difference cannot be assigned to the optimization flag.
