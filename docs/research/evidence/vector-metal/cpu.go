package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	formatpkg "prettiest/internal/format"
)

const targetQuote = byte('"')

var countSink int
var quoteNeedle = []byte{targetQuote}

type kernelResult struct {
	Name           string    `json:"name"`
	ExpectedQuotes int       `json:"expected_quotes"`
	SamplesNS      []float64 `json:"samples_ns_per_call"`
	MedianNS       float64   `json:"median_ns_per_call"`
	MiBPerSecond   float64   `json:"mib_per_second"`
	Iterations     int       `json:"iterations_per_sample"`
}

type formatResult struct {
	SamplesNS       []float64 `json:"samples_ns_per_call"`
	MedianNS        float64   `json:"median_ns_per_call"`
	OutputBytes     int       `json:"output_bytes"`
	Changed         bool      `json:"changed"`
	TotalAllocBytes uint64    `json:"average_total_alloc_bytes_per_call"`
}

type report struct {
	GoVersion      string         `json:"go_version"`
	GOOS           string         `json:"goos"`
	GOARCH         string         `json:"goarch"`
	GOMAXPROCS     int            `json:"gomaxprocs"`
	InputPath      string         `json:"input_path"`
	InputBytes     int            `json:"input_bytes"`
	ExpectedQuotes int            `json:"expected_quotes"`
	ChecksumSink   int            `json:"checksum_sink"`
	Kernel         []kernelResult `json:"kernel_results"`
	Format         *formatResult  `json:"format_result,omitempty"`
}

func scalarCount(src []byte) int {
	count := 0
	for _, value := range src {
		if value == targetQuote {
			count++
		}
	}
	return count
}

func median(values []float64) float64 {
	copyValues := append([]float64(nil), values...)
	for i := 1; i < len(copyValues); i++ {
		value := copyValues[i]
		j := i - 1
		for j >= 0 && copyValues[j] > value {
			copyValues[j+1] = copyValues[j]
			j--
		}
		copyValues[j+1] = value
	}
	if len(copyValues)%2 == 1 {
		return copyValues[len(copyValues)/2]
	}
	return (copyValues[len(copyValues)/2-1] + copyValues[len(copyValues)/2]) / 2
}

func measureKernel(name string, src []byte, expected, iterations, samples int, fn func([]byte) int) (kernelResult, error) {
	for range 2 {
		if got := fn(src); got != expected {
			return kernelResult{}, fmt.Errorf("%s warmup count %d, expected %d", name, got, expected)
		}
	}
	values := make([]float64, 0, samples)
	for sample := 0; sample < samples; sample++ {
		start := time.Now()
		checksum := 0
		for range iterations {
			checksum += fn(src)
		}
		elapsed := time.Since(start)
		countSink = checksum
		if checksum != expected*iterations {
			return kernelResult{}, fmt.Errorf("%s sample count %d, expected %d", name, checksum, expected*iterations)
		}
		values = append(values, float64(elapsed.Nanoseconds())/float64(iterations))
	}
	medianNS := median(values)
	return kernelResult{
		Name:           name,
		ExpectedQuotes: expected,
		SamplesNS:      values,
		MedianNS:       medianNS,
		MiBPerSecond:   float64(len(src)) / (medianNS / 1e9) / (1024 * 1024),
		Iterations:     iterations,
	}, nil
}

func measureFormat(src []byte, samples int) (*formatResult, error) {
	input := string(src)
	first, err := formatpkg.Format(context.Background(), "json", input)
	if err != nil {
		return nil, err
	}
	if first == nil {
		return nil, fmt.Errorf("formatter returned nil result")
	}
	expectedText := first.Text
	values := make([]float64, 0, samples)
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	for sample := 0; sample < samples; sample++ {
		start := time.Now()
		result, err := formatpkg.Format(context.Background(), "json", input)
		elapsed := time.Since(start)
		if err != nil {
			return nil, err
		}
		if result == nil || result.Text != expectedText {
			return nil, fmt.Errorf("format output changed between samples")
		}
		runtime.KeepAlive(result.Text)
		values = append(values, float64(elapsed.Nanoseconds()))
	}
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	medianNS := median(values)
	return &formatResult{
		SamplesNS:       values,
		MedianNS:        medianNS,
		OutputBytes:     len(expectedText),
		Changed:         first.Changed,
		TotalAllocBytes: (after.TotalAlloc - before.TotalAlloc) / uint64(samples),
	}, nil
}

func main() {
	wantFormat := flag.Bool("format", false, "also measure the complete JSON formatter")
	formatOnly := flag.Bool("format-only", false, "measure only the complete JSON formatter")
	samples := flag.Int("samples", 7, "number of timed samples per kernel")
	formatSamples := flag.Int("format-samples", 5, "number of timed complete formatter calls")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: cpu-bench [-format|-format-only] [-samples N] [-format-samples N] INPUT")
		os.Exit(2)
	}
	if *samples < 3 || *formatSamples < 1 {
		fmt.Fprintln(os.Stderr, "samples must be at least 3 and format-samples at least 1")
		os.Exit(2)
	}
	runtime.GOMAXPROCS(1)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	path := flag.Arg(0)
	src, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if len(src) == 0 {
		fmt.Fprintln(os.Stderr, "input is empty")
		os.Exit(1)
	}
	expected := scalarCount(src)
	results := []kernelResult{}
	if !*formatOnly {
		iterations := (64 << 20) / len(src)
		if iterations < 64 {
			iterations = 64
		}
		if iterations > 2_000_000 {
			iterations = 2_000_000
		}
		methods := []struct {
			name string
			fn   func([]byte) int
		}{
			{name: "go_scalar", fn: scalarCount},
			{name: "bytes_count_arm64_simd", fn: func(src []byte) int { return bytes.Count(src, quoteNeedle) }},
		}
		results = make([]kernelResult, len(methods))
		for i, method := range methods {
			result, err := measureKernel(method.name, src, expected, iterations, *samples, method.fn)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			results[i] = result
		}
	}
	result := report{
		GoVersion:      runtime.Version(),
		GOOS:           runtime.GOOS,
		GOARCH:         runtime.GOARCH,
		GOMAXPROCS:     runtime.GOMAXPROCS(0),
		InputPath:      strings.TrimPrefix(path, "./"),
		InputBytes:     len(src),
		ExpectedQuotes: expected,
		ChecksumSink:   countSink,
		Kernel:         results,
	}
	if *wantFormat || *formatOnly {
		formatted, err := measureFormat(src, *formatSamples)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		result.Format = formatted
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(result); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
