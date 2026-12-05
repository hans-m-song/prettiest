package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const quoteByte = byte('"')

var quoteNeedle = []byte{quoteByte}

type inputInfo struct {
	Path   string `json:"path"`
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type workerResult struct {
	Workers               int       `json:"workers"`
	WindowBytesMin        int       `json:"window_bytes_min"`
	WindowBytesMax        int       `json:"window_bytes_max"`
	BatchesPerSample      int       `json:"batches_per_sample"`
	SamplesNSPerBatch     []float64 `json:"samples_ns_per_batch"`
	MedianNSPerBatch      float64   `json:"median_ns_per_batch"`
	EffectiveBytesPerSec  float64   `json:"effective_bytes_per_second"`
	OracleVerifiedSamples int       `json:"oracle_verified_samples"`
}

type report struct {
	Label                string         `json:"label"`
	GoVersion            string         `json:"go_version"`
	GOOS                 string         `json:"goos"`
	GOARCH               string         `json:"goarch"`
	Input                []inputInfo    `json:"inputs"`
	DatasetBytes         int            `json:"dataset_bytes"`
	ExpectedQuotes       int            `json:"expected_quotes"`
	OracleVerified       bool           `json:"oracle_verified"`
	SerialSamplesNS      []float64      `json:"serial_bytes_count_samples_ns_per_call"`
	SerialMedianNS       float64        `json:"serial_bytes_count_median_ns_per_call"`
	SerialBytesPerSecond float64        `json:"serial_bytes_count_bytes_per_second"`
	Workers              []workerResult `json:"worker_batches"`
	Samples              int            `json:"samples"`
	Warmups              int            `json:"warmups"`
	PeakRSSBytes         int64          `json:"peak_rss_bytes_after_all_methods"`
}

func scalarCount(src []byte) int {
	count := 0
	for _, b := range src {
		if b == quoteByte {
			count++
		}
	}
	return count
}

func median(values []float64) float64 {
	ordered := append([]float64(nil), values...)
	for i := 1; i < len(ordered); i++ {
		value := ordered[i]
		j := i - 1
		for j >= 0 && ordered[j] > value {
			ordered[j+1] = ordered[j]
			j--
		}
		ordered[j+1] = value
	}
	if len(ordered)%2 == 1 {
		return ordered[len(ordered)/2]
	}
	return (ordered[len(ordered)/2-1] + ordered[len(ordered)/2]) / 2
}

func parseInts(value string) ([]int, error) {
	var result []int
	for _, item := range strings.Split(value, ",") {
		parsed, err := strconv.Atoi(strings.TrimSpace(item))
		if err != nil || parsed < 1 {
			return nil, fmt.Errorf("invalid positive integer %q", item)
		}
		result = append(result, parsed)
	}
	return result, nil
}

func splitWindows(src []byte, workers int) [][]byte {
	windows := make([][]byte, workers)
	for worker := range workers {
		start := worker * len(src) / workers
		end := (worker + 1) * len(src) / workers
		windows[worker] = src[start:end]
	}
	return windows
}

func loadInputs(paths []string) ([]inputInfo, []byte, error) {
	var inputs []inputInfo
	var dataset []byte
	for _, path := range paths {
		contents, err := os.ReadFile(path)
		if err != nil {
			return nil, nil, err
		}
		digest := sha256.Sum256(contents)
		inputs = append(inputs, inputInfo{
			Path:   path,
			Bytes:  len(contents),
			SHA256: hex.EncodeToString(digest[:]),
		})
		dataset = append(dataset, contents...)
	}
	if len(dataset) == 0 {
		return nil, nil, fmt.Errorf("empty input dataset")
	}
	return inputs, dataset, nil
}

func serialBenchmark(src []byte, expected, samples int) ([]float64, float64, error) {
	targetBytes := 64 << 20
	if len(src) >= 8<<20 {
		targetBytes = 256 << 20
	}
	iterations := targetBytes / len(src)
	if iterations < 32 {
		iterations = 32
	}
	if iterations > 2_000_000 {
		iterations = 2_000_000
	}
	for range 2 {
		if got := bytes.Count(src, quoteNeedle); got != expected {
			return nil, 0, fmt.Errorf("serial warmup count %d, expected %d", got, expected)
		}
	}
	values := make([]float64, 0, samples)
	for range samples {
		start := time.Now()
		checksum := 0
		for range iterations {
			checksum += bytes.Count(src, quoteNeedle)
		}
		elapsed := time.Since(start)
		if checksum != expected*iterations {
			return nil, 0, fmt.Errorf("serial checksum %d, expected %d", checksum, expected*iterations)
		}
		values = append(values, float64(elapsed.Nanoseconds())/float64(iterations))
	}
	return values, median(values), nil
}

func workerBenchmark(windows [][]byte, expected, samples, warmups int) (int, []float64, error) {
	jobs := make(chan []byte)
	results := make(chan int, len(windows))
	var workersDone sync.WaitGroup
	for range len(windows) {
		workersDone.Add(1)
		go func() {
			defer workersDone.Done()
			for window := range jobs {
				results <- bytes.Count(window, quoteNeedle)
			}
		}()
	}

	batch := func() error {
		for _, window := range windows {
			jobs <- window
		}
		count := 0
		for range len(windows) {
			count += <-results
		}
		if count != expected {
			return fmt.Errorf("worker batch count %d, expected %d", count, expected)
		}
		return nil
	}

	targetBytes := 16 << 20
	if totalBytes(windows) >= 8<<20 {
		targetBytes = 128 << 20
	}
	repetitions := targetBytes / totalBytes(windows)
	if repetitions < 1 {
		repetitions = 1
	}
	if repetitions > 4096 {
		repetitions = 4096
	}
	runBatches := func(count int) error {
		for range count {
			if err := batch(); err != nil {
				return err
			}
		}
		return nil
	}
	if err := runBatches(warmups); err != nil {
		close(jobs)
		workersDone.Wait()
		return 0, nil, err
	}
	values := make([]float64, 0, samples)
	for range samples {
		start := time.Now()
		if err := runBatches(repetitions); err != nil {
			close(jobs)
			workersDone.Wait()
			return 0, nil, err
		}
		elapsed := time.Since(start)
		values = append(values, float64(elapsed.Nanoseconds())/float64(repetitions))
	}
	close(jobs)
	workersDone.Wait()
	return repetitions, values, nil
}

func totalBytes(windows [][]byte) int {
	total := 0
	for _, window := range windows {
		total += len(window)
	}
	return total
}

func peakRSSBytes() int64 {
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		return -1
	}
	return usage.Maxrss
}

func windowBounds(windows [][]byte) (int, int) {
	minBytes := len(windows[0])
	maxBytes := len(windows[0])
	for _, window := range windows[1:] {
		if len(window) < minBytes {
			minBytes = len(window)
		}
		if len(window) > maxBytes {
			maxBytes = len(window)
		}
	}
	return minBytes, maxBytes
}

func main() {
	label := flag.String("label", "", "human-readable dataset label")
	samples := flag.Int("samples", 21, "timed samples per method")
	warmups := flag.Int("warmups", 2, "untimed warmup batches")
	workerList := flag.String("workers", "1,2,4,8", "comma-separated worker counts")
	flag.Parse()
	if *samples < 3 || *warmups < 0 || flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "usage: cpu-sweep [-label name] [-samples n] [-warmups n] [-workers 1,2,4,8] INPUT...")
		os.Exit(2)
	}

	workers, err := parseInts(*workerList)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	inputs, dataset, err := loadInputs(flag.Args())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	expected := scalarCount(dataset)
	runtime.GOMAXPROCS(1)
	serialSamples, serialMedian, err := serialBenchmark(dataset, expected, *samples)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	workerResults := make([]workerResult, 0, len(workers))
	for _, workerCount := range workers {
		if workerCount > len(dataset) {
			continue
		}
		runtime.GOMAXPROCS(workerCount)
		windows := splitWindows(dataset, workerCount)
		repetitions, values, err := workerBenchmark(windows, expected, *samples, *warmups)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		minWindow, maxWindow := windowBounds(windows)
		medianNS := median(values)
		workerResults = append(workerResults, workerResult{
			Workers:               workerCount,
			WindowBytesMin:        minWindow,
			WindowBytesMax:        maxWindow,
			BatchesPerSample:      repetitions,
			SamplesNSPerBatch:     values,
			MedianNSPerBatch:      medianNS,
			EffectiveBytesPerSec:  float64(len(dataset)) / (medianNS / 1e9),
			OracleVerifiedSamples: *samples + *warmups,
		})
	}

	result := report{
		Label:                *label,
		GoVersion:            runtime.Version(),
		GOOS:                 runtime.GOOS,
		GOARCH:               runtime.GOARCH,
		Input:                inputs,
		DatasetBytes:         len(dataset),
		ExpectedQuotes:       expected,
		OracleVerified:       true,
		SerialSamplesNS:      serialSamples,
		SerialMedianNS:       serialMedian,
		SerialBytesPerSecond: float64(len(dataset)) / (serialMedian / 1e9),
		Workers:              workerResults,
		Samples:              *samples,
		Warmups:              *warmups,
		PeakRSSBytes:         peakRSSBytes(),
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(result); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
