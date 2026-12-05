// Command bench measures in-process Python formatting across an ordered corpus.
// It is research tooling, not part of the Prettiest CLI.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	formatting "prettiest/internal/format"
)

type input struct {
	path        string
	source      string
	inputSHA256 string
}

type outcome struct {
	path            string
	inputBytes      int
	inputSHA256     string
	output          string
	outputSHA256    string
	changed         bool
	diagnostics     json.RawMessage
	diagnosticCount int
	err             string
	referenceEqual  *bool
}

type outcomeRecord struct {
	Path            string `json:"path"`
	InputBytes      int    `json:"input_bytes"`
	InputSHA256     string `json:"input_sha256"`
	OutputSHA256    string `json:"output_sha256"`
	Changed         bool   `json:"changed"`
	DiagnosticCount int    `json:"diagnostic_count"`
	Error           string `json:"error,omitempty"`
	ReferenceEqual  *bool  `json:"reference_equal,omitempty"`
}

type sample struct {
	WallMilliseconds          float64         `json:"wall_ms"`
	UserCPUMilliseconds       float64         `json:"user_cpu_ms"`
	SystemCPUMilliseconds     float64         `json:"system_cpu_ms"`
	TotalAllocBytes           uint64          `json:"total_alloc_bytes"`
	HeapAllocBeforeBytes      uint64          `json:"heap_alloc_before_bytes"`
	HeapAllocAfterBytes       uint64          `json:"heap_alloc_after_bytes"`
	HeapInuseAfterBytes       uint64          `json:"heap_inuse_after_bytes"`
	NumGC                     uint32          `json:"gc_count_delta"`
	OutcomeSHA256             string          `json:"ordered_outcome_sha256"`
	MatchesSequential         *bool           `json:"matches_sequential,omitempty"`
	ReferenceExactOutputFiles int             `json:"reference_exact_output_files"`
	ReferenceMismatchedFiles  int             `json:"reference_mismatched_files"`
	Outcomes                  []outcomeRecord `json:"ordered_outcomes,omitempty"`
}

type configuration struct {
	Workers int      `json:"workers"`
	Warmups int      `json:"warmups"`
	Samples []sample `json:"samples"`
}

type report struct {
	Date              string          `json:"date"`
	GoVersion         string          `json:"go_version"`
	OS                string          `json:"os"`
	Arch              string          `json:"arch"`
	NumCPU            int             `json:"num_cpu"`
	GOMAXPROCS        int             `json:"gomaxprocs"`
	Scope             string          `json:"scope"`
	SourceRoot        string          `json:"source_root"`
	ExpectedRoot      string          `json:"reference_output_root,omitempty"`
	Language          string          `json:"language"`
	InputFileCount    int             `json:"input_file_count"`
	InputBytes        int64           `json:"input_bytes"`
	ManifestSHA256    string          `json:"ordered_input_manifest_sha256"`
	Workers           []int           `json:"worker_counts"`
	OnlyWorkers       int             `json:"only_workers,omitempty"`
	Warmups           int             `json:"warmups"`
	SamplesPerSetting int             `json:"samples_per_setting"`
	Settings          []configuration `json:"settings"`
}

func main() {
	var root, subtree, expectedRoot, workerList, language string
	var onlyWorkers, warmups, samples int
	flag.StringVar(&root, "root", "", "HTTPX project root")
	flag.StringVar(&subtree, "subtree", ".", "relative directory to include, such as httpx or .")
	flag.StringVar(&expectedRoot, "expected-root", "", "reference-formatted copy root; compare exact result bytes when set")
	flag.StringVar(&language, "language", "python", "formatter language: python or go")
	flag.StringVar(&workerList, "workers", "1,2,4,8", "comma-separated worker counts for one comparative process")
	flag.IntVar(&onlyWorkers, "only-workers", 0, "run only this worker count, with no sequential baseline")
	flag.IntVar(&warmups, "warmups", 2, "untimed complete-corpus runs per worker count")
	flag.IntVar(&samples, "samples", 7, "timed complete-corpus runs per worker count")
	flag.Parse()

	if root == "" || warmups < 0 || samples < 1 || onlyWorkers < 0 || onlyWorkers > 256 {
		die("--root is required; warmups must be nonnegative, samples positive, and only-workers nonnegative")
	}
	if language != "python" && language != "go" {
		die("--language must be python or go")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		die("resolve root: %v", err)
	}
	base := root
	if subtree != "." && subtree != "" {
		base = filepath.Join(root, filepath.Clean(subtree))
	}
	if expectedRoot != "" {
		expectedRoot, err = filepath.Abs(expectedRoot)
		if err != nil {
			die("resolve expected root: %v", err)
		}
	}
	inputs, err := loadInputs(root, base, language)
	if err != nil {
		die("load source corpus: %v", err)
	}
	if len(inputs) == 0 {
		die("no %s inputs found under %s", language, base)
	}

	workers := []int{1, 2, 4, 8}
	if onlyWorkers > 0 {
		workers = []int{onlyWorkers}
	} else if workerList != "" {
		workers, err = parseWorkers(workerList)
		if err != nil {
			die("parse --workers: %v", err)
		}
	}
	manifestHash := hashManifest(inputs)
	var reference []outcome
	if onlyWorkers == 0 {
		reference, err = formatCorpus(inputs, 1, language)
		if err != nil {
			die("sequential reference failed: %v", err)
		}
	}

	result := report{
		Date:      time.Now().Format("2006-01-02"),
		GoVersion: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH,
		NumCPU: runtime.NumCPU(), GOMAXPROCS: runtime.GOMAXPROCS(0),
		Scope: filepath.ToSlash(filepath.Clean(subtree)), SourceRoot: root, Language: language,
		ExpectedRoot: expectedRoot, InputFileCount: len(inputs),
		InputBytes: inputBytes(inputs), ManifestSHA256: manifestHash,
		Workers: workers, OnlyWorkers: onlyWorkers, Warmups: warmups,
		SamplesPerSetting: samples,
	}

	configurations := make(map[int]*configuration, len(workers))
	for _, workerCount := range workers {
		configurations[workerCount] = &configuration{Workers: workerCount, Warmups: warmups}
	}
	for warmup := 0; warmup < warmups; warmup++ {
		for _, workerCount := range rotatedWorkers(workers, warmup) {
			observed, runErr := formatCorpus(inputs, workerCount, language)
			if runErr != nil {
				die("warmup workers=%d: %v", workerCount, runErr)
			}
			if onlyWorkers == 0 && !sameOutcomes(reference, observed) {
				die("warmup workers=%d changed ordered formatter outcomes", workerCount)
			}
			if expectedRoot != "" {
				checkExpected(inputs, observed, expectedRoot)
			}
			runtime.GC()
			debug.FreeOSMemory()
		}
	}
	recordedOutcomes := make(map[int]bool, len(workers))
	for iteration := 0; iteration < samples; iteration++ {
		for _, workerCount := range rotatedWorkers(workers, iteration) {
			runtime.GC()
			debug.FreeOSMemory()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			cpuBefore, cpuErr := processCPU()
			if cpuErr != nil {
				die("read process CPU before measurement: %v", cpuErr)
			}
			start := time.Now()
			observed, runErr := formatCorpus(inputs, workerCount, language)
			wall := time.Since(start)
			cpuAfter, cpuErr := processCPU()
			if cpuErr != nil {
				die("read process CPU after measurement: %v", cpuErr)
			}
			runtime.ReadMemStats(&after)
			if runErr != nil {
				die("sample workers=%d: %v", workerCount, runErr)
			}
			matchesSequential := true
			if onlyWorkers == 0 {
				matchesSequential = sameOutcomes(reference, observed)
				if !matchesSequential {
					die("sample workers=%d round=%d changed ordered formatter outcomes", workerCount, iteration)
				}
			}
			if expectedRoot != "" {
				checkExpected(inputs, observed, expectedRoot)
			}
			var matchPtr *bool
			if onlyWorkers == 0 {
				matchPtr = &matchesSequential
			}
			measured := summarizeSample(
				observed, wall, cpuAfter[0]-cpuBefore[0], cpuAfter[1]-cpuBefore[1],
				before, after, matchPtr,
			)
			if recordedOutcomes[workerCount] {
				measured.Outcomes = nil
			} else {
				recordedOutcomes[workerCount] = true
			}
			configurations[workerCount].Samples = append(configurations[workerCount].Samples, measured)
		}
	}
	for _, workerCount := range workers {
		result.Settings = append(result.Settings, *configurations[workerCount])
	}

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(result); err != nil {
		die("encode report: %v", err)
	}
}

func rotatedWorkers(workers []int, round int) []int {
	if len(workers) < 2 {
		return append([]int(nil), workers...)
	}
	offset := round % len(workers)
	rotated := make([]int, len(workers))
	for index := range workers {
		rotated[index] = workers[(index+offset)%len(workers)]
	}
	return rotated
}

func loadInputs(root, base, language string) ([]input, error) {
	inputs := make([]input, 0)
	err := filepath.WalkDir(base, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if path != base && isExcludedDirectory(entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		extension := strings.ToLower(filepath.Ext(path))
		if filepath.Dir(path) == base && isLocalResearchScript(entry.Name()) {
			return nil
		}
		switch extension {
		case ".py":
			if language != "python" {
				return nil
			}
		case ".pyi":
			if language != "python" {
				return nil
			}
		case ".go":
			if language != "go" {
				return nil
			}
		default:
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		inputs = append(inputs, input{
			path: filepath.ToSlash(rel), source: string(data), inputSHA256: hashBytes(data),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(inputs, func(i, j int) bool { return inputs[i].path < inputs[j].path })
	return inputs, nil
}

func isExcludedDirectory(name string) bool {
	switch name {
	case ".git", ".venv", "__pycache__", "node_modules", "provider_probe":
		return true
	default:
		return false
	}
}

func isLocalResearchScript(name string) bool {
	switch name {
	case "run_provider_comparison.py", "run_pyrefly_followup.py", "pyrefly_update_probe.py":
		return true
	default:
		return false
	}
}

func parseWorkers(value string) ([]int, error) {
	seen := make(map[int]struct{})
	var workers []int
	for _, raw := range strings.Split(value, ",") {
		var worker int
		if _, err := fmt.Sscanf(strings.TrimSpace(raw), "%d", &worker); err != nil || worker < 1 || worker > 256 {
			return nil, fmt.Errorf("invalid worker count %q", raw)
		}
		if _, ok := seen[worker]; ok {
			return nil, fmt.Errorf("duplicate worker count %d", worker)
		}
		seen[worker] = struct{}{}
		workers = append(workers, worker)
	}
	return workers, nil
}

func formatCorpus(inputs []input, workerCount int, language string) ([]outcome, error) {
	results := make([]outcome, len(inputs))
	if workerCount == 1 {
		for index, item := range inputs {
			results[index] = formatOne(item, language)
		}
		return results, firstError(results)
	}

	jobs := make(chan int)
	var workers sync.WaitGroup
	workers.Add(workerCount)
	for worker := 0; worker < workerCount; worker++ {
		go func() {
			defer workers.Done()
			for index := range jobs {
				results[index] = formatOne(inputs[index], language)
			}
		}()
	}
	for index := range inputs {
		jobs <- index
	}
	close(jobs)
	workers.Wait()
	return results, firstError(results)
}

func formatOne(item input, language string) outcome {
	result := outcome{
		path: item.path, inputBytes: len(item.source), inputSHA256: item.inputSHA256,
	}
	formatted, err := formatting.Format(context.Background(), language, item.source)
	if err != nil {
		result.err = err.Error()
		return result
	}
	result.output = formatted.Text
	result.outputSHA256 = hashBytes([]byte(formatted.Text))
	result.changed = formatted.Changed
	result.diagnosticCount = len(formatted.Diagnostics)
	result.diagnostics, err = json.Marshal(formatted.Diagnostics)
	if err != nil {
		result.err = fmt.Sprintf("serialize diagnostics: %v", err)
	}
	return result
}

func firstError(outcomes []outcome) error {
	for _, item := range outcomes {
		if item.err != "" {
			return fmt.Errorf("%s: %s", item.path, item.err)
		}
	}
	return nil
}

func sameOutcomes(left, right []outcome) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		a, b := left[i], right[i]
		if a.path != b.path || a.inputBytes != b.inputBytes || a.inputSHA256 != b.inputSHA256 ||
			a.output != b.output || a.outputSHA256 != b.outputSHA256 || a.changed != b.changed ||
			string(a.diagnostics) != string(b.diagnostics) || a.diagnosticCount != b.diagnosticCount || a.err != b.err {
			return false
		}
	}
	return true
}

func checkExpected(inputs []input, outcomes []outcome, expectedRoot string) {
	for i, item := range inputs {
		expectedPath := filepath.Join(expectedRoot, filepath.FromSlash(item.path))
		expected, err := os.ReadFile(expectedPath)
		equal := err == nil && string(expected) == outcomes[i].output
		outcomes[i].referenceEqual = &equal
	}
}

func summarizeSample(outcomes []outcome, wall time.Duration, userCPU, systemCPU time.Duration, before, after runtime.MemStats, matches *bool) sample {
	items := make([]outcomeRecord, len(outcomes))
	var sameCount, mismatches int
	for i, item := range outcomes {
		items[i] = outcomeRecord{
			Path: item.path, InputBytes: item.inputBytes, InputSHA256: item.inputSHA256,
			OutputSHA256: item.outputSHA256, Changed: item.changed,
			DiagnosticCount: item.diagnosticCount, Error: item.err,
			ReferenceEqual: item.referenceEqual,
		}
		if item.referenceEqual != nil && *item.referenceEqual {
			sameCount++
		} else if item.referenceEqual != nil {
			mismatches++
		}
	}
	return sample{
		WallMilliseconds:      float64(wall.Microseconds()) / 1000,
		UserCPUMilliseconds:   float64(userCPU.Microseconds()) / 1000,
		SystemCPUMilliseconds: float64(systemCPU.Microseconds()) / 1000,
		TotalAllocBytes:       after.TotalAlloc - before.TotalAlloc,
		HeapAllocBeforeBytes:  before.HeapAlloc,
		HeapAllocAfterBytes:   after.HeapAlloc,
		HeapInuseAfterBytes:   after.HeapInuse,
		NumGC:                 after.NumGC - before.NumGC,
		OutcomeSHA256:         hashOutcomes(outcomes), MatchesSequential: matches,
		ReferenceExactOutputFiles: sameCount, ReferenceMismatchedFiles: mismatches,
		Outcomes: items,
	}
}

func hashOutcomes(outcomes []outcome) string {
	hash := sha256.New()
	for _, item := range outcomes {
		_, _ = fmt.Fprintf(hash, "%s\x00%d\x00%s\x00%s\x00%t\x00%s\x00%s\n",
			item.path, item.inputBytes, item.inputSHA256, item.outputSHA256, item.changed,
			item.diagnostics, item.err)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func hashManifest(inputs []input) string {
	hash := sha256.New()
	for _, item := range inputs {
		_, _ = fmt.Fprintf(hash, "%s\x00%d\x00%s\n", item.path, len(item.source), item.inputSHA256)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func inputBytes(inputs []input) int64 {
	var total int64
	for _, item := range inputs {
		total += int64(len(item.source))
	}
	return total
}

func hashBytes(value []byte) string {
	sum := sha256.Sum256(value)
	return hex.EncodeToString(sum[:])
}

func processCPU() ([2]time.Duration, error) {
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		return [2]time.Duration{}, err
	}
	return [2]time.Duration{
		time.Duration(usage.Utime.Sec)*time.Second + time.Duration(usage.Utime.Usec)*time.Microsecond,
		time.Duration(usage.Stime.Sec)*time.Second + time.Duration(usage.Stime.Usec)*time.Microsecond,
	}, nil
}

func die(format string, values ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", values...)
	os.Exit(1)
}
