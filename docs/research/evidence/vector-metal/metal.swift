import Darwin
import Foundation
import Metal

private let bytesPerThread = 256
private let threadgroupWidth = 128
private let quoteByte: UInt8 = 34

private let shaderSource = #"""
#include <metal_stdlib>
using namespace metal;

kernel void count_quotes(
    device const uchar *input [[buffer(0)]],
    device uint *counts [[buffer(1)]],
    constant uint &input_length [[buffer(2)]],
    uint thread_id [[thread_position_in_grid]]) {
    uint start = thread_id * 256;
    if (start >= input_length) {
        return;
    }
    uint end = min(start + 256, input_length);
    uint count = 0;
    for (uint index = start; index < end; index++) {
        count += input[index] == 34 ? 1 : 0;
    }
    counts[thread_id] = count;
}
"""#

private struct StageSummary: Encodable {
    let samplesNS: [UInt64]
    let medianNS: UInt64

    enum CodingKeys: String, CodingKey {
        case samplesNS = "samples_ns"
        case medianNS = "median_ns"
    }
}

private struct WarmSummary: Encodable {
    let inputUpload: StageSummary
    let submitWaitAndReduce: StageSummary
    let gpuExecution: StageSummary?
    let wholeRequest: StageSummary

    enum CodingKeys: String, CodingKey {
        case inputUpload = "input_upload"
        case submitWaitAndReduce = "submit_wait_and_reduce"
        case gpuExecution = "gpu_execution_timestamp"
        case wholeRequest = "whole_request_upload_plus_submit_wait_reduce"
    }
}

private struct Report: Encodable {
    let device: String
    let inputPath: String
    let inputBytes: Int
    let expectedQuotes: UInt32
    let actualQuotes: UInt32
    let correct: Bool
    let bytesPerThread: Int
    let threadgroupWidth: Int
    let partialCount: Int
    let inputBufferBytes: Int
    let outputBufferBytes: Int
    let explicitPayloadAndBufferBytes: Int
    let deviceCreationNS: UInt64
    let commandQueueCreationNS: UInt64
    let libraryCompileNS: UInt64
    let pipelineCreationNS: UInt64
    let bufferAllocationNS: UInt64
    let firstUploadNS: UInt64
    let firstSubmitWaitNS: UInt64
    let firstGPUExecutionNS: UInt64?
    let firstReductionNS: UInt64
    let firstRequestTotalNS: UInt64
    let warm: WarmSummary
    let peakRSSAfterSetupBytes: Int64
    let peakRSSAtEndBytes: Int64
    let processLaunchAndFileReadIncluded: Bool

    enum CodingKeys: String, CodingKey {
        case device
        case inputPath = "input_path"
        case inputBytes = "input_bytes"
        case expectedQuotes = "expected_quotes"
        case actualQuotes = "actual_quotes"
        case correct
        case bytesPerThread = "bytes_per_thread"
        case threadgroupWidth = "threadgroup_width"
        case partialCount = "partial_count"
        case inputBufferBytes = "input_buffer_bytes"
        case outputBufferBytes = "output_buffer_bytes"
        case explicitPayloadAndBufferBytes = "explicit_payload_and_buffer_bytes"
        case deviceCreationNS = "device_creation_ns"
        case commandQueueCreationNS = "command_queue_creation_ns"
        case libraryCompileNS = "library_compile_ns"
        case pipelineCreationNS = "pipeline_creation_ns"
        case bufferAllocationNS = "buffer_allocation_ns"
        case firstUploadNS = "first_upload_ns"
        case firstSubmitWaitNS = "first_submit_wait_ns"
        case firstGPUExecutionNS = "first_gpu_execution_timestamp_ns"
        case firstReductionNS = "first_reduction_ns"
        case firstRequestTotalNS = "first_request_total_ns"
        case warm
        case peakRSSAfterSetupBytes = "peak_rss_after_setup_bytes"
        case peakRSSAtEndBytes = "peak_rss_at_end_bytes"
        case processLaunchAndFileReadIncluded = "process_launch_and_file_read_included"
    }
}

private struct DispatchResult {
    let count: UInt32
    let submitWaitNS: UInt64
    let gpuExecutionNS: UInt64?
    let reductionNS: UInt64
}

private func now() -> UInt64 {
    DispatchTime.now().uptimeNanoseconds
}

private func median(_ values: [UInt64]) -> UInt64 {
    let sorted = values.sorted()
    if sorted.count % 2 == 1 {
        return sorted[sorted.count / 2]
    }
    return (sorted[sorted.count / 2 - 1] + sorted[sorted.count / 2]) / 2
}

private func summarize(_ values: [UInt64]) -> StageSummary {
    StageSummary(samplesNS: values, medianNS: median(values))
}

private func peakRSSBytes() -> Int64 {
    var usage = rusage()
    guard getrusage(RUSAGE_SELF, &usage) == 0 else { return -1 }
    return Int64(usage.ru_maxrss)
}

private func dispatch(
    queue: MTLCommandQueue,
    pipeline: MTLComputePipelineState,
    input: MTLBuffer,
    partials: MTLBuffer,
    inputLength: UInt32,
    partialCount: Int
) throws -> DispatchResult {
    let submitStart = now()
    guard let commandBuffer = queue.makeCommandBuffer() else {
        throw NSError(domain: "vector-metal", code: 1, userInfo: [NSLocalizedDescriptionKey: "could not create command buffer"])
    }
    guard let encoder = commandBuffer.makeComputeCommandEncoder() else {
        throw NSError(domain: "vector-metal", code: 2, userInfo: [NSLocalizedDescriptionKey: "could not create compute encoder"])
    }
    encoder.setComputePipelineState(pipeline)
    encoder.setBuffer(input, offset: 0, index: 0)
    encoder.setBuffer(partials, offset: 0, index: 1)
    var length = inputLength
    encoder.setBytes(&length, length: MemoryLayout<UInt32>.size, index: 2)
    let groups = (partialCount + threadgroupWidth - 1) / threadgroupWidth
    encoder.dispatchThreadgroups(
        MTLSize(width: groups, height: 1, depth: 1),
        threadsPerThreadgroup: MTLSize(width: threadgroupWidth, height: 1, depth: 1)
    )
    encoder.endEncoding()
    commandBuffer.commit()
    commandBuffer.waitUntilCompleted()
    let submitWaitNS = now() - submitStart
    guard commandBuffer.status == .completed else {
        throw commandBuffer.error ?? NSError(domain: "vector-metal", code: 3, userInfo: [NSLocalizedDescriptionKey: "command buffer did not complete"])
    }

    var gpuExecutionNS: UInt64?
    if commandBuffer.gpuStartTime > 0 && commandBuffer.gpuEndTime >= commandBuffer.gpuStartTime {
        gpuExecutionNS = UInt64((commandBuffer.gpuEndTime - commandBuffer.gpuStartTime) * 1_000_000_000)
    }

    let reductionStart = now()
    let values = partials.contents().assumingMemoryBound(to: UInt32.self)
    var count: UInt32 = 0
    for index in 0..<partialCount {
        count += values[index]
    }
    let reductionNS = now() - reductionStart
    return DispatchResult(count: count, submitWaitNS: submitWaitNS, gpuExecutionNS: gpuExecutionNS, reductionNS: reductionNS)
}

private func run(inputPath: String, sampleCount: Int) throws -> Report {
    let inputURL = URL(fileURLWithPath: inputPath)
    let data = try Data(contentsOf: inputURL)
    guard !data.isEmpty else {
        throw NSError(domain: "vector-metal", code: 4, userInfo: [NSLocalizedDescriptionKey: "input is empty"])
    }
    guard data.count <= Int(UInt32.max) else {
        throw NSError(domain: "vector-metal", code: 5, userInfo: [NSLocalizedDescriptionKey: "input exceeds the UInt32 kernel length"])
    }

    let expected = data.withUnsafeBytes { raw -> UInt32 in
        var count: UInt32 = 0
        for byte in raw.bindMemory(to: UInt8.self) where byte == quoteByte {
            count += 1
        }
        return count
    }

    let deviceStart = now()
    guard let device = MTLCreateSystemDefaultDevice() else {
        throw NSError(domain: "vector-metal", code: 6, userInfo: [NSLocalizedDescriptionKey: "MTLCreateSystemDefaultDevice returned nil"])
    }
    let deviceCreationNS = now() - deviceStart

    let queueStart = now()
    guard let queue = device.makeCommandQueue() else {
        throw NSError(domain: "vector-metal", code: 7, userInfo: [NSLocalizedDescriptionKey: "could not create command queue"])
    }
    let commandQueueCreationNS = now() - queueStart

    let libraryStart = now()
    let library = try device.makeLibrary(source: shaderSource, options: nil)
    let libraryCompileNS = now() - libraryStart
    guard let function = library.makeFunction(name: "count_quotes") else {
        throw NSError(domain: "vector-metal", code: 8, userInfo: [NSLocalizedDescriptionKey: "compiled library did not contain count_quotes"])
    }

    let pipelineStart = now()
    let pipeline = try device.makeComputePipelineState(function: function)
    let pipelineCreationNS = now() - pipelineStart

    let partialCount = (data.count + bytesPerThread - 1) / bytesPerThread
    let inputBufferBytes = data.count
    let outputBufferBytes = partialCount * MemoryLayout<UInt32>.size
    let allocationStart = now()
    guard let inputBuffer = device.makeBuffer(length: inputBufferBytes, options: .storageModeShared),
          let partials = device.makeBuffer(length: outputBufferBytes, options: .storageModeShared) else {
        throw NSError(domain: "vector-metal", code: 9, userInfo: [NSLocalizedDescriptionKey: "could not allocate shared buffers"])
    }
    let bufferAllocationNS = now() - allocationStart
    let peakRSSAfterSetupBytes = peakRSSBytes()

    let firstRequestStart = now()
    let firstUploadStart = now()
    _ = data.withUnsafeBytes { raw in
        memcpy(inputBuffer.contents(), raw.baseAddress!, data.count)
    }
    let firstUploadNS = now() - firstUploadStart
    let first = try dispatch(
        queue: queue,
        pipeline: pipeline,
        input: inputBuffer,
        partials: partials,
        inputLength: UInt32(data.count),
        partialCount: partialCount
    )
    let firstRequestTotalNS = now() - firstRequestStart
    guard first.count == expected else {
        throw NSError(domain: "vector-metal", code: 10, userInfo: [NSLocalizedDescriptionKey: "GPU count \(first.count), expected \(expected)"])
    }

    var uploadSamples: [UInt64] = []
    var submitWaitSamples: [UInt64] = []
    var gpuSamples: [UInt64] = []
    var totalSamples: [UInt64] = []
    for _ in 0..<sampleCount {
        let totalStart = now()
        let uploadStart = now()
        _ = data.withUnsafeBytes { raw in
            memcpy(inputBuffer.contents(), raw.baseAddress!, data.count)
        }
        uploadSamples.append(now() - uploadStart)
        let warm = try dispatch(
            queue: queue,
            pipeline: pipeline,
            input: inputBuffer,
            partials: partials,
            inputLength: UInt32(data.count),
            partialCount: partialCount
        )
        guard warm.count == expected else {
            throw NSError(domain: "vector-metal", code: 11, userInfo: [NSLocalizedDescriptionKey: "warm GPU count \(warm.count), expected \(expected)"])
        }
        submitWaitSamples.append(warm.submitWaitNS + warm.reductionNS)
        if let gpuNS = warm.gpuExecutionNS {
            gpuSamples.append(gpuNS)
        }
        totalSamples.append(now() - totalStart)
    }

    return Report(
        device: device.name,
        inputPath: inputURL.path,
        inputBytes: data.count,
        expectedQuotes: expected,
        actualQuotes: first.count,
        correct: first.count == expected,
        bytesPerThread: bytesPerThread,
        threadgroupWidth: threadgroupWidth,
        partialCount: partialCount,
        inputBufferBytes: inputBufferBytes,
        outputBufferBytes: outputBufferBytes,
        explicitPayloadAndBufferBytes: data.count + inputBufferBytes + outputBufferBytes,
        deviceCreationNS: deviceCreationNS,
        commandQueueCreationNS: commandQueueCreationNS,
        libraryCompileNS: libraryCompileNS,
        pipelineCreationNS: pipelineCreationNS,
        bufferAllocationNS: bufferAllocationNS,
        firstUploadNS: firstUploadNS,
        firstSubmitWaitNS: first.submitWaitNS,
        firstGPUExecutionNS: first.gpuExecutionNS,
        firstReductionNS: first.reductionNS,
        firstRequestTotalNS: firstRequestTotalNS,
        warm: WarmSummary(
            inputUpload: summarize(uploadSamples),
            submitWaitAndReduce: summarize(submitWaitSamples),
            gpuExecution: gpuSamples.isEmpty ? nil : summarize(gpuSamples),
            wholeRequest: summarize(totalSamples)
        ),
        peakRSSAfterSetupBytes: peakRSSAfterSetupBytes,
        peakRSSAtEndBytes: peakRSSBytes(),
        processLaunchAndFileReadIncluded: false
    )
}

private func main() {
    let args = CommandLine.arguments
    guard args.count == 2 || args.count == 3 else {
        fputs("usage: metal-bench INPUT [SAMPLES]\n", stderr)
        exit(2)
    }
    let sampleCount = args.count == 3 ? Int(args[2]) ?? 30 : 30
    guard sampleCount >= 3 else {
        fputs("samples must be at least 3\n", stderr)
        exit(2)
    }
    do {
        let report = try run(inputPath: args[1], sampleCount: sampleCount)
        let encoder = JSONEncoder()
        encoder.outputFormatting = [.prettyPrinted, .sortedKeys]
        let output = try encoder.encode(report)
        print(String(decoding: output, as: UTF8.self))
    } catch {
        fputs("Metal spike failed: \(error)\n", stderr)
        exit(1)
    }
}

main()
