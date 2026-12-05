import CryptoKit
import Darwin
import Foundation
import Metal

private let shaderSource = #"""
#include <metal_stdlib>
using namespace metal;

struct Params {
    uint input_length;
    uint work_bytes;
    uint simdgroups_per_threadgroup;
};

inline uint count_word(uint word) {
    return uint((word & 0xffu) == 34u)
        + uint(((word >> 8) & 0xffu) == 34u)
        + uint(((word >> 16) & 0xffu) == 34u)
        + uint(((word >> 24) & 0xffu) == 34u);
}

inline uint count_vector(uint4 words) {
    return count_word(words.x) + count_word(words.y)
        + count_word(words.z) + count_word(words.w);
}

kernel void scalar_count(
    device const uchar *input [[buffer(0)]],
    device uint *partials [[buffer(1)]],
    constant Params &params [[buffer(2)]],
    uint thread_id [[thread_position_in_grid]]) {
    uint start = thread_id * params.work_bytes;
    if (start >= params.input_length) {
        return;
    }
    uint end = min(start + params.work_bytes, params.input_length);
    uint count = 0;
    for (uint index = start; index < end; index++) {
        count += input[index] == 34u ? 1u : 0u;
    }
    partials[thread_id] = count;
}

kernel void coalesced_vector_count(
    device const uchar *input [[buffer(0)]],
    device uint *partials [[buffer(1)]],
    constant Params &params [[buffer(2)]],
    uint thread_id [[thread_position_in_grid]],
    uint group_position [[threadgroup_position_in_grid]],
    uint simdgroup_index [[simdgroup_index_in_threadgroup]],
    uint lane_index [[thread_index_in_simdgroup]]) {
    uint start = thread_id * params.work_bytes;
    uint count = 0;
    if (start < params.input_length) {
        device const uint4 *vectors = reinterpret_cast<device const uint4 *>(input);
        for (uint offset = 0; offset < params.work_bytes; offset += 16u) {
            uint byte_index = start + offset;
            if (byte_index < params.input_length) {
                count += count_vector(vectors[byte_index / 16u]);
            }
        }
    }
    uint group_count = simd_sum(count);
    if (lane_index == 0u) {
        uint output_index = group_position * params.simdgroups_per_threadgroup
            + simdgroup_index;
        partials[output_index] = group_count;
    }
}
"""#

private struct Params {
    var inputLength: UInt32
    var workBytes: UInt32
    var simdgroupsPerThreadgroup: UInt32
}

private struct InputInfo: Encodable {
    let path: String
    let bytes: Int
    let sha256: String
}

private struct Sample: Encodable {
    let batchTotalNS: UInt64
    let inputUploadNS: UInt64
    let submitWaitAndReduceNS: UInt64
    let gpuSpanNS: UInt64?
    let actualQuotes: UInt64
    let correct: Bool

    enum CodingKeys: String, CodingKey {
        case batchTotalNS = "batch_total_ns"
        case inputUploadNS = "input_upload_ns"
        case submitWaitAndReduceNS = "submit_wait_and_reduce_ns"
        case gpuSpanNS = "gpu_span_ns"
        case actualQuotes = "actual_quotes"
        case correct
    }
}

private struct Result: Encodable {
    let kernel: String
    let workBytesPerThread: Int
    let threadgroupWidth: Int
    let workers: Int
    let minWindowBytes: Int
    let maxWindowBytes: Int
    let mode: String
    let datasetBytes: Int
    let bytesInFlight: Int
    let expectedQuotes: UInt64
    let inputBufferBytes: Int
    let outputBufferBytes: Int
    let retainedBufferBytes: Int
    let samples: [Sample]
    let batchMedianNS: UInt64
    let uploadMedianNS: UInt64
    let submitWaitAndReduceMedianNS: UInt64
    let gpuSpanMedianNS: UInt64?
    let effectiveBytesPerSecond: Double
    let oracleVerifiedSamples: Int

    enum CodingKeys: String, CodingKey {
        case kernel
        case workBytesPerThread = "work_bytes_per_thread"
        case threadgroupWidth = "threadgroup_width"
        case workers
        case minWindowBytes = "min_window_bytes"
        case maxWindowBytes = "max_window_bytes"
        case mode
        case datasetBytes = "dataset_bytes"
        case bytesInFlight = "bytes_in_flight_per_batch"
        case expectedQuotes = "expected_quotes"
        case inputBufferBytes = "input_buffer_bytes_total"
        case outputBufferBytes = "output_buffer_bytes_total"
        case retainedBufferBytes = "retained_buffer_bytes_total"
        case samples
        case batchMedianNS = "batch_median_ns"
        case uploadMedianNS = "upload_median_ns"
        case submitWaitAndReduceMedianNS = "submit_wait_and_reduce_median_ns"
        case gpuSpanMedianNS = "gpu_span_median_ns"
        case effectiveBytesPerSecond = "effective_bytes_per_second"
        case oracleVerifiedSamples = "oracle_verified_samples"
    }
}

private struct Report: Encodable {
    let label: String
    let device: String
    let registryID: UInt64
    let hasUnifiedMemory: Bool
    let threadExecutionWidth: Int
    let threadgroupWidth: Int
    let simdgroupsPerThreadgroup: Int
    let testedThreadgroupWidths: [Int]
    let maxThreadsPerThreadgroup: [String: Int]
    let input: [InputInfo]
    let datasetBytes: Int
    let expectedQuotes: UInt64
    let oracleVerified: Bool
    let samplesPerConfiguration: Int
    let warmupsPerConfiguration: Int
    let results: [Result]
    let peakRSSAtStartBytes: Int64
    let peakRSSAtEndBytes: Int64

    enum CodingKeys: String, CodingKey {
        case label
        case device
        case registryID = "registry_id"
        case hasUnifiedMemory = "has_unified_memory"
        case threadExecutionWidth = "thread_execution_width"
        case threadgroupWidth = "threadgroup_width"
        case simdgroupsPerThreadgroup = "simdgroups_per_threadgroup"
        case testedThreadgroupWidths = "tested_threadgroup_widths"
        case maxThreadsPerThreadgroup = "max_threads_per_threadgroup"
        case input
        case datasetBytes = "dataset_bytes"
        case expectedQuotes = "expected_quotes"
        case oracleVerified = "oracle_verified"
        case samplesPerConfiguration = "samples_per_configuration"
        case warmupsPerConfiguration = "warmups_per_configuration"
        case results
        case peakRSSAtStartBytes = "peak_rss_at_start_bytes"
        case peakRSSAtEndBytes = "peak_rss_at_end_bytes"
    }
}

private struct Window {
    let start: Int
    let length: Int
    let expected: UInt64
}

private struct Slot {
    let window: Window
    let input: MTLBuffer
    let partials: MTLBuffer
    let partialCount: Int
    let paddedInputBytes: Int
    let outputBytes: Int
}

private struct Dispatch {
    let commandBuffer: MTLCommandBuffer
    let slot: Slot
}

private struct SampleMetrics {
    let batchTotalNS: UInt64
    let inputUploadNS: UInt64
    let submitWaitAndReduceNS: UInt64
    let gpuSpanNS: UInt64?
    let actualQuotes: UInt64
}

private struct Configuration {
    let kernelName: String
    let workBytes: Int
    let threadgroupWidth: Int
    let workers: Int
    let mode: String
}

private func now() -> UInt64 {
    DispatchTime.now().uptimeNanoseconds
}

private func median(_ values: [UInt64]) -> UInt64 {
    let sorted = values.sorted()
    guard !sorted.isEmpty else { return 0 }
    if sorted.count.isMultiple(of: 2) {
        return (sorted[sorted.count / 2 - 1] + sorted[sorted.count / 2]) / 2
    }
    return sorted[sorted.count / 2]
}

private func peakRSSBytes() -> Int64 {
    var usage = rusage()
    guard getrusage(RUSAGE_SELF, &usage) == 0 else { return -1 }
    return Int64(usage.ru_maxrss)
}

private func roundUp(_ value: Int, to alignment: Int) -> Int {
    max(alignment, ((value + alignment - 1) / alignment) * alignment)
}

private func parseInts(_ value: String, option: String) throws -> [Int] {
    let parsed = value.split(separator: ",").compactMap { Int($0.trimmingCharacters(in: .whitespaces)) }
    guard !parsed.isEmpty, parsed.allSatisfy({ $0 > 0 }) else {
        throw NSError(domain: "metal-sweep", code: 1, userInfo: [NSLocalizedDescriptionKey: "invalid positive integer list for \(option)"])
    }
    return parsed
}

private func parseStrings(_ value: String) -> [String] {
    value.split(separator: ",").map { $0.trimmingCharacters(in: .whitespaces) }
}

private func scalarCount(_ bytes: UnsafeBufferPointer<UInt8>) -> UInt64 {
    var count: UInt64 = 0
    for byte in bytes where byte == 34 {
        count += 1
    }
    return count
}

private func windows(in data: Data, workers: Int) -> [Window] {
    (0..<workers).map { worker in
        let start = worker * data.count / workers
        let end = (worker + 1) * data.count / workers
        let expected = data.withUnsafeBytes { raw -> UInt64 in
            let bytes = raw.bindMemory(to: UInt8.self)
            var count: UInt64 = 0
            for index in start..<end where bytes[index] == 34 {
                count += 1
            }
            return count
        }
        return Window(start: start, length: end - start, expected: expected)
    }
}

private func loadInputs(_ paths: [String]) throws -> (infos: [InputInfo], data: Data) {
    var infos: [InputInfo] = []
    var combined = Data()
    for path in paths {
        let data = try Data(contentsOf: URL(fileURLWithPath: path), options: .mappedIfSafe)
        let digest = SHA256.hash(data: data)
        infos.append(InputInfo(
            path: path,
            bytes: data.count,
            sha256: digest.map { String(format: "%02x", $0) }.joined()
        ))
        combined.append(data)
    }
    guard !combined.isEmpty else {
        throw NSError(domain: "metal-sweep", code: 2, userInfo: [NSLocalizedDescriptionKey: "empty input dataset"])
    }
    return (infos, combined)
}

private func makePipeline(device: MTLDevice, library: MTLLibrary, name: String) throws -> MTLComputePipelineState {
    guard let function = library.makeFunction(name: name) else {
        throw NSError(domain: "metal-sweep", code: 3, userInfo: [NSLocalizedDescriptionKey: "missing kernel \(name)"])
    }
    return try device.makeComputePipelineState(function: function)
}

private func makeSlots(
    device: MTLDevice,
    data: Data,
    windows: [Window],
    kernelName: String,
    workBytes: Int,
    threadgroupWidth: Int,
    simdgroupsPerThreadgroup: Int
) throws -> [Slot] {
    let isVector = kernelName == "coalesced_vector_count"
    let groupWidth = threadgroupWidth
    return try windows.map { window in
        let paddedInputBytes = roundUp(window.length, to: workBytes)
        let threadCount = (window.length + workBytes - 1) / workBytes
        let groupCount = (threadCount + groupWidth - 1) / groupWidth
        let partialCount = isVector ? groupCount * simdgroupsPerThreadgroup : threadCount
        let outputBytes = max(MemoryLayout<UInt32>.size, partialCount * MemoryLayout<UInt32>.size)
        guard let input = device.makeBuffer(length: paddedInputBytes, options: .storageModeShared),
              let partials = device.makeBuffer(length: outputBytes, options: .storageModeShared) else {
            throw NSError(domain: "metal-sweep", code: 4, userInfo: [NSLocalizedDescriptionKey: "could not allocate buffers"])
        }
        memset(input.contents(), 0, paddedInputBytes)
        data.withUnsafeBytes { raw in
            let bytes = raw.bindMemory(to: UInt8.self)
            memcpy(input.contents(), bytes.baseAddress!.advanced(by: window.start), window.length)
        }
        return Slot(
            window: window,
            input: input,
            partials: partials,
            partialCount: partialCount,
            paddedInputBytes: paddedInputBytes,
            outputBytes: outputBytes
        )
    }
}

private func runSample(
    queue: MTLCommandQueue,
    pipeline: MTLComputePipelineState,
    data: Data,
    slots: [Slot],
    workBytes: Int,
    threadgroupWidth: Int,
    simdgroupsPerThreadgroup: Int,
    mode: String
) throws -> SampleMetrics {
    let batchStart = now()
    var uploadNS: UInt64 = 0
    if mode == "upload" {
        let uploadStart = now()
        data.withUnsafeBytes { raw in
            let bytes = raw.bindMemory(to: UInt8.self)
            for slot in slots {
                memcpy(
                    slot.input.contents(),
                    bytes.baseAddress!.advanced(by: slot.window.start),
                    slot.window.length
                )
            }
        }
        uploadNS = now() - uploadStart
    }

    let submitStart = now()
    var dispatches: [Dispatch] = []
    dispatches.reserveCapacity(slots.count)
    for slot in slots {
        guard let commandBuffer = queue.makeCommandBuffer(),
              let encoder = commandBuffer.makeComputeCommandEncoder() else {
            throw NSError(domain: "metal-sweep", code: 5, userInfo: [NSLocalizedDescriptionKey: "could not create command buffer or encoder"])
        }
        encoder.setComputePipelineState(pipeline)
        encoder.setBuffer(slot.input, offset: 0, index: 0)
        encoder.setBuffer(slot.partials, offset: 0, index: 1)
        var params = Params(
            inputLength: UInt32(slot.window.length),
            workBytes: UInt32(workBytes),
            simdgroupsPerThreadgroup: UInt32(simdgroupsPerThreadgroup)
        )
        encoder.setBytes(&params, length: MemoryLayout<Params>.stride, index: 2)
        let threadCount = (slot.window.length + workBytes - 1) / workBytes
        let groupCount = (threadCount + threadgroupWidth - 1) / threadgroupWidth
        encoder.dispatchThreadgroups(
            MTLSize(width: groupCount, height: 1, depth: 1),
            threadsPerThreadgroup: MTLSize(width: threadgroupWidth, height: 1, depth: 1)
        )
        encoder.endEncoding()
        commandBuffer.commit()
        dispatches.append(Dispatch(commandBuffer: commandBuffer, slot: slot))
    }

    for dispatch in dispatches {
        dispatch.commandBuffer.waitUntilCompleted()
        guard dispatch.commandBuffer.status == .completed else {
            throw dispatch.commandBuffer.error ?? NSError(domain: "metal-sweep", code: 6, userInfo: [NSLocalizedDescriptionKey: "command buffer failed"])
        }
    }

    var actual: UInt64 = 0
    var earliestGPUStart: TimeInterval?
    var latestGPUEnd: TimeInterval?
    for dispatch in dispatches {
        let values = dispatch.slot.partials.contents().assumingMemoryBound(to: UInt32.self)
        for index in 0..<dispatch.slot.partialCount {
            actual += UInt64(values[index])
        }
        let commandBuffer = dispatch.commandBuffer
        if commandBuffer.gpuStartTime > 0 && commandBuffer.gpuEndTime >= commandBuffer.gpuStartTime {
            earliestGPUStart = min(earliestGPUStart ?? commandBuffer.gpuStartTime, commandBuffer.gpuStartTime)
            latestGPUEnd = max(latestGPUEnd ?? commandBuffer.gpuEndTime, commandBuffer.gpuEndTime)
        }
    }
    let reduceEnd = now()
    let gpuSpan: UInt64?
    if let earliestGPUStart, let latestGPUEnd {
        gpuSpan = UInt64((latestGPUEnd - earliestGPUStart) * 1_000_000_000)
    } else {
        gpuSpan = nil
    }
    return SampleMetrics(
        batchTotalNS: reduceEnd - batchStart,
        inputUploadNS: uploadNS,
        submitWaitAndReduceNS: reduceEnd - submitStart,
        gpuSpanNS: gpuSpan,
        actualQuotes: actual
    )
}

private func runConfiguration(
    device: MTLDevice,
    queue: MTLCommandQueue,
    pipelines: [String: MTLComputePipelineState],
    data: Data,
    expectedQuotes: UInt64,
    configuration: Configuration,
    samples: Int,
    warmups: Int
) throws -> Result {
    guard let pipeline = pipelines[configuration.kernelName] else {
        throw NSError(domain: "metal-sweep", code: 7, userInfo: [NSLocalizedDescriptionKey: "pipeline missing"])
    }
    let split = windows(in: data, workers: configuration.workers)
    let slots = try makeSlots(
        device: device,
        data: data,
        windows: split,
        kernelName: configuration.kernelName,
        workBytes: configuration.workBytes,
        threadgroupWidth: configuration.threadgroupWidth,
        simdgroupsPerThreadgroup: configuration.threadgroupWidth / pipeline.threadExecutionWidth
    )
    let simdgroupsPerThreadgroup = configuration.threadgroupWidth / pipeline.threadExecutionWidth
    for _ in 0..<warmups {
        let warm = try autoreleasepool {
            try runSample(
                queue: queue,
                pipeline: pipeline,
                data: data,
                slots: slots,
                workBytes: configuration.workBytes,
                threadgroupWidth: configuration.threadgroupWidth,
                simdgroupsPerThreadgroup: simdgroupsPerThreadgroup,
                mode: configuration.mode
            )
        }
        guard warm.actualQuotes == expectedQuotes else {
            throw NSError(domain: "metal-sweep", code: 8, userInfo: [NSLocalizedDescriptionKey: "warmup count mismatch for \(configuration.kernelName), tile \(configuration.workBytes), workers \(configuration.workers)"])
        }
    }

    var rawSamples: [Sample] = []
    rawSamples.reserveCapacity(samples)
    for _ in 0..<samples {
        let measurement = try autoreleasepool {
            try runSample(
                queue: queue,
                pipeline: pipeline,
                data: data,
                slots: slots,
                workBytes: configuration.workBytes,
                threadgroupWidth: configuration.threadgroupWidth,
                simdgroupsPerThreadgroup: simdgroupsPerThreadgroup,
                mode: configuration.mode
            )
        }
        let correct = measurement.actualQuotes == expectedQuotes
        guard correct else {
            throw NSError(domain: "metal-sweep", code: 9, userInfo: [NSLocalizedDescriptionKey: "count \(measurement.actualQuotes), expected \(expectedQuotes)"])
        }
        rawSamples.append(Sample(
            batchTotalNS: measurement.batchTotalNS,
            inputUploadNS: measurement.inputUploadNS,
            submitWaitAndReduceNS: measurement.submitWaitAndReduceNS,
            gpuSpanNS: measurement.gpuSpanNS,
            actualQuotes: measurement.actualQuotes,
            correct: correct
        ))
    }

    let windowSizes = split.map(\.length)
    let inputBytes = slots.reduce(0) { $0 + $1.paddedInputBytes }
    let outputBytes = slots.reduce(0) { $0 + $1.outputBytes }
    let batchMedian = median(rawSamples.map(\.batchTotalNS))
    let gpuSamples = rawSamples.compactMap(\.gpuSpanNS)
    return Result(
        kernel: configuration.kernelName,
        workBytesPerThread: configuration.workBytes,
        threadgroupWidth: configuration.threadgroupWidth,
        workers: configuration.workers,
        minWindowBytes: windowSizes.min() ?? 0,
        maxWindowBytes: windowSizes.max() ?? 0,
        mode: configuration.mode,
        datasetBytes: data.count,
        bytesInFlight: data.count,
        expectedQuotes: expectedQuotes,
        inputBufferBytes: inputBytes,
        outputBufferBytes: outputBytes,
        retainedBufferBytes: inputBytes + outputBytes,
        samples: rawSamples,
        batchMedianNS: batchMedian,
        uploadMedianNS: median(rawSamples.map(\.inputUploadNS)),
        submitWaitAndReduceMedianNS: median(rawSamples.map(\.submitWaitAndReduceNS)),
        gpuSpanMedianNS: gpuSamples.isEmpty ? nil : median(gpuSamples),
        effectiveBytesPerSecond: Double(data.count) / (Double(batchMedian) / 1_000_000_000),
        oracleVerifiedSamples: samples + warmups
    )
}

private func parseArguments() throws -> (label: String, samples: Int, warmups: Int, workers: [Int], kernels: [String], scalarTiles: [Int], vectorTiles: [Int], threadgroups: [Int], modes: [String], paths: [String]) {
    let arguments = Array(CommandLine.arguments.dropFirst())
    var options: [String: String] = [:]
    var paths: [String] = []
    var index = 0
    while index < arguments.count {
        let argument = arguments[index]
        if argument.hasPrefix("--") {
            guard index + 1 < arguments.count else {
                throw NSError(domain: "metal-sweep", code: 10, userInfo: [NSLocalizedDescriptionKey: "missing value for \(argument)"])
            }
            options[argument] = arguments[index + 1]
            index += 2
        } else {
            paths.append(argument)
            index += 1
        }
    }
    guard !paths.isEmpty else {
        throw NSError(domain: "metal-sweep", code: 11, userInfo: [NSLocalizedDescriptionKey: "usage: metal-sweep [--label label] [--samples n] [--warmups n] [--workers 1,2,4,8] [--kernels scalar,vector] [--modes upload,resident] [--scalar-tiles 64,256,1024] [--vector-tiles 16,64,256] [--threadgroups 128] INPUT..."])
    }
    let samples = Int(options["--samples"] ?? "21") ?? 21
    let warmups = Int(options["--warmups"] ?? "2") ?? 2
    guard samples >= 3 && warmups >= 0 else {
        throw NSError(domain: "metal-sweep", code: 12, userInfo: [NSLocalizedDescriptionKey: "samples must be at least 3 and warmups cannot be negative"])
    }
    let workers = try parseInts(options["--workers"] ?? "1,2,4,8", option: "--workers")
    let kernels = parseStrings(options["--kernels"] ?? "scalar,vector")
    guard !kernels.isEmpty && kernels.allSatisfy({ $0 == "scalar" || $0 == "vector" }) else {
        throw NSError(domain: "metal-sweep", code: 17, userInfo: [NSLocalizedDescriptionKey: "kernels must be scalar or vector"])
    }
    let scalarTiles = try parseInts(options["--scalar-tiles"] ?? "64,256,1024", option: "--scalar-tiles")
    let vectorTiles = try parseInts(options["--vector-tiles"] ?? "16,64,256", option: "--vector-tiles")
    let threadgroups = try parseInts(options["--threadgroups"] ?? "128", option: "--threadgroups")
    guard scalarTiles.allSatisfy({ $0 % 16 == 0 }) && vectorTiles.allSatisfy({ $0 % 16 == 0 }) else {
        throw NSError(domain: "metal-sweep", code: 13, userInfo: [NSLocalizedDescriptionKey: "tile sizes must be multiples of 16 bytes"])
    }
    let modes = parseStrings(options["--modes"] ?? "upload,resident")
    guard modes.allSatisfy({ $0 == "upload" || $0 == "resident" }) else {
        throw NSError(domain: "metal-sweep", code: 14, userInfo: [NSLocalizedDescriptionKey: "modes must be upload or resident"])
    }
    return (
        options["--label"] ?? "",
        samples,
        warmups,
        workers,
        kernels,
        scalarTiles,
        vectorTiles,
        threadgroups,
        modes,
        paths
    )
}

do {
    let arguments = try parseArguments()
    let loaded = try loadInputs(arguments.paths)
    let data = loaded.data
    let expectedQuotes = data.withUnsafeBytes { raw in scalarCount(raw.bindMemory(to: UInt8.self)) }
    let peakRSSAtStartBytes = peakRSSBytes()

    guard let device = MTLCreateSystemDefaultDevice() else {
        throw NSError(domain: "metal-sweep", code: 15, userInfo: [NSLocalizedDescriptionKey: "MTLCreateSystemDefaultDevice returned nil"])
    }
    guard let queue = device.makeCommandQueue() else {
        throw NSError(domain: "metal-sweep", code: 16, userInfo: [NSLocalizedDescriptionKey: "could not create command queue"])
    }
    let library = try device.makeLibrary(source: shaderSource, options: nil)
    let scalarPipeline = try makePipeline(device: device, library: library, name: "scalar_count")
    let vectorPipeline = try makePipeline(device: device, library: library, name: "coalesced_vector_count")
    let executionWidth = vectorPipeline.threadExecutionWidth
    let defaultThreadgroupWidth = min(128, vectorPipeline.maxTotalThreadsPerThreadgroup)
        / executionWidth * executionWidth
    let defaultSimdgroupsPerThreadgroup = defaultThreadgroupWidth / executionWidth
    let maxThreadsPerThreadgroup = [
        "scalar_count": scalarPipeline.maxTotalThreadsPerThreadgroup,
        "coalesced_vector_count": vectorPipeline.maxTotalThreadsPerThreadgroup,
    ]
    let pipelines = [
        "scalar_count": scalarPipeline,
        "coalesced_vector_count": vectorPipeline,
    ]

    var configurations: [Configuration] = []
    let validWorkers = arguments.workers.filter { $0 <= data.count }
    let kernelVariants = [
        ("scalar", "scalar_count", arguments.scalarTiles),
        ("vector", "coalesced_vector_count", arguments.vectorTiles),
    ].filter { arguments.kernels.contains($0.0) }
    for kernel in kernelVariants {
        let pipeline = pipelines[kernel.1]!
        let supportedThreadgroups = arguments.threadgroups.filter {
            $0 <= pipeline.maxTotalThreadsPerThreadgroup && $0 % pipeline.threadExecutionWidth == 0
        }
        for tile in kernel.2 {
            for groupWidth in supportedThreadgroups {
                for workerCount in validWorkers {
                    for mode in arguments.modes {
                        configurations.append(Configuration(
                            kernelName: kernel.1,
                            workBytes: tile,
                            threadgroupWidth: groupWidth,
                            workers: workerCount,
                            mode: mode
                        ))
                    }
                }
            }
        }
    }

    var results: [Result] = []
    results.reserveCapacity(configurations.count)
    for configuration in configurations {
        let result = try autoreleasepool {
            try runConfiguration(
                device: device,
                queue: queue,
                pipelines: pipelines,
                data: data,
                expectedQuotes: expectedQuotes,
                configuration: configuration,
                samples: arguments.samples,
                warmups: arguments.warmups
            )
        }
        results.append(result)
    }

    let report = Report(
        label: arguments.label,
        device: device.name,
        registryID: device.registryID,
        hasUnifiedMemory: device.hasUnifiedMemory,
        threadExecutionWidth: executionWidth,
        threadgroupWidth: defaultThreadgroupWidth,
        simdgroupsPerThreadgroup: defaultSimdgroupsPerThreadgroup,
        testedThreadgroupWidths: Array(Set(configurations.map(\.threadgroupWidth))).sorted(),
        maxThreadsPerThreadgroup: maxThreadsPerThreadgroup,
        input: loaded.infos,
        datasetBytes: data.count,
        expectedQuotes: expectedQuotes,
        oracleVerified: results.allSatisfy({ $0.oracleVerifiedSamples == arguments.samples + arguments.warmups }),
        samplesPerConfiguration: arguments.samples,
        warmupsPerConfiguration: arguments.warmups,
        results: results,
        peakRSSAtStartBytes: peakRSSAtStartBytes,
        peakRSSAtEndBytes: peakRSSBytes()
    )
    let encoder = JSONEncoder()
    encoder.outputFormatting = [.prettyPrinted, .sortedKeys]
    let output = try encoder.encode(report)
    print(String(decoding: output, as: UTF8.self))
} catch {
    fputs("metal-sweep: \(error.localizedDescription)\n", stderr)
    exit(1)
}

