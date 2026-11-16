// Command profile-format records CPU and allocation profiles for repeated
// fresh formatting of a deterministic JSON workload.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"strings"
	"syscall"
	"time"

	"prettiest/internal/format"
	"prettiest/internal/parse"
)

const (
	defaultIterations = 20
	maxIterations     = 1000
	defaultRecords    = 256
	maxRecords        = 5000
)

type record struct {
	ID     int    `json:"id"`
	Active bool   `json:"active"`
	Name   string `json:"name"`
	Values [3]int `json:"values"`
	Nested detail `json:"nested"`
}

type detail struct {
	Group string   `json:"group"`
	Items []string `json:"items"`
}

type workload struct {
	Records []record `json:"records"`
}

type summary struct {
	GoVersion               string             `json:"goVersion"`
	Language                string             `json:"language"`
	Policy                  string             `json:"policy"`
	RequestedIterations     int                `json:"requestedIterations"`
	CompletedIterations     int                `json:"completedIterations"`
	RecordCount             int                `json:"recordCount"`
	InputBytes              int                `json:"inputBytes"`
	InputSHA256             string             `json:"inputSHA256"`
	ElapsedNanoseconds      int64              `json:"elapsedNanoseconds"`
	AllocatedBytes          uint64             `json:"allocatedBytes"`
	AllocationMethod        string             `json:"allocationMethod"`
	AllocationProfileMethod string             `json:"allocationProfileMethod"`
	OutputBytes             int                `json:"outputBytes"`
	OutputSHA256            string             `json:"outputSHA256"`
	Diagnostics             []parse.Diagnostic `json:"diagnostics"`
	Status                  string             `json:"status"`
	Error                   string             `json:"error,omitempty"`
	CPUProfile              string             `json:"cpuProfile"`
	AllocationProfile       string             `json:"allocationProfile"`
}

func main() {
	os.Exit(run())
}

func run() int {
	iterations := flag.Int("iterations", defaultIterations, "format iterations (1..1000)")
	records := flag.Int("records", defaultRecords, "nested JSON records (1..5000)")
	out := flag.String("out", "", "new output directory for profiles and summary")
	flag.Parse()
	if flag.NArg() != 0 {
		return fail("unexpected positional arguments")
	}
	if *iterations < 1 || *iterations > maxIterations {
		return fail("-iterations must be between 1 and 1000")
	}
	if *records < 1 || *records > maxRecords {
		return fail("-records must be between 1 and 5000")
	}
	if *out == "" {
		return fail("-out is required")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	result, err := profile(ctx, *iterations, *records, *out)
	if err != nil {
		fmt.Fprintln(os.Stderr, "profile-format:", err)
		return 1
	}
	if result.Status == "canceled" {
		return 130
	}
	if result.Status == "error" {
		return 1
	}
	return 0
}

func profile(ctx context.Context, iterations, records int, output string) (*summary, error) {
	source, err := makeWorkload(records)
	if err != nil {
		return nil, fmt.Errorf("generate workload: %w", err)
	}
	directory, err := createOutputDirectory(output)
	if err != nil {
		return nil, err
	}
	sourceText := string(source)

	cpuFile, err := createProfileFile(directory, "cpu.pprof")
	if err != nil {
		return nil, err
	}
	if err := pprof.StartCPUProfile(cpuFile); err != nil {
		_ = cpuFile.Close()
		return nil, fmt.Errorf("start CPU profile: %w", err)
	}

	inputHash := sha256.Sum256(source)
	report := &summary{
		GoVersion:               runtime.Version(),
		Language:                "json",
		Policy:                  format.PolicyVersion,
		RequestedIterations:     iterations,
		RecordCount:             records,
		InputBytes:              len(source),
		InputSHA256:             hex.EncodeToString(inputHash[:]),
		AllocationMethod:        "runtime.MemStats TotalAlloc delta during the timed formatter loop; includes CPU profiling overhead",
		AllocationProfileMethod: "runtime/pprof sampled cumulative process allocations; includes setup and the final profile GC",
		Diagnostics:             []parse.Diagnostic{},
		Status:                  "completed",
		CPUProfile:              "cpu.pprof",
		AllocationProfile:       "allocs.pprof",
	}

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	var lastOutput string
	for i := 0; i < iterations; i++ {
		if err := ctx.Err(); err != nil {
			setFailure(report, err)
			break
		}
		formatted, err := format.Format(ctx, "json", sourceText)
		if err != nil {
			setFailure(report, err)
			break
		}
		if formatted == nil {
			setFailure(report, errors.New("formatter returned no result"))
			break
		}
		lastOutput = formatted.Text
		report.Diagnostics = formatted.Diagnostics
		report.CompletedIterations++
	}
	report.ElapsedNanoseconds = time.Since(start).Nanoseconds()
	runtime.ReadMemStats(&after)
	if after.TotalAlloc >= before.TotalAlloc {
		report.AllocatedBytes = after.TotalAlloc - before.TotalAlloc
	}

	pprof.StopCPUProfile()
	if err := cpuFile.Close(); err != nil {
		return nil, fmt.Errorf("close CPU profile: %w", err)
	}
	runtime.GC()
	if report.CompletedIterations > 0 {
		outputHash := sha256.Sum256([]byte(lastOutput))
		report.OutputBytes = len(lastOutput)
		report.OutputSHA256 = hex.EncodeToString(outputHash[:])
	}
	if err := writeAllocationProfile(directory); err != nil {
		return nil, err
	}
	if err := writeSummary(directory, report); err != nil {
		return nil, err
	}
	if err := json.NewEncoder(os.Stdout).Encode(report); err != nil {
		return nil, fmt.Errorf("write summary to stdout: %w", err)
	}
	return report, nil
}

func makeWorkload(count int) ([]byte, error) {
	input := workload{Records: make([]record, count)}
	for i := range input.Records {
		input.Records[i] = record{
			ID:     i,
			Active: i%2 == 0,
			Name:   fmt.Sprintf("record %d e\u0301 界 👩‍💻", i),
			Values: [3]int{i, i + 1, i + 2},
			Nested: detail{
				Group: fmt.Sprintf("group-%d", i%8),
				Items: []string{"first", "second", "third"},
			},
		}
	}
	return json.Marshal(input)
}

func createOutputDirectory(value string) (string, error) {
	absolute, err := filepath.Abs(value)
	if err != nil {
		return "", fmt.Errorf("resolve output directory: %w", err)
	}
	if protectedPath(absolute) {
		return "", errors.New("output directory cannot include a protected path component")
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(absolute))
	if err != nil {
		return "", fmt.Errorf("resolve output parent: %w", err)
	}
	directory := filepath.Join(parent, filepath.Base(absolute))
	if protectedPath(directory) {
		return "", errors.New("output directory cannot include a protected path component")
	}
	if _, err := os.Lstat(directory); err == nil {
		return "", errors.New("output directory already exists")
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("inspect output directory: %w", err)
	}
	if err := os.Mkdir(directory, 0700); err != nil {
		return "", fmt.Errorf("create output directory: %w", err)
	}
	return directory, nil
}

func protectedPath(value string) bool {
	for _, component := range strings.Split(filepath.Clean(value), string(os.PathSeparator)) {
		component = strings.ToLower(component)
		if component == ".aws" || component == ".gcp" || component == ".oci" || component == ".config" || component == ".ssh" || component == "secrets.yaml" || strings.HasPrefix(component, ".env") {
			return true
		}
	}
	return false
}

func createProfileFile(directory, name string) (*os.File, error) {
	path := filepath.Join(directory, name)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, fmt.Errorf("create %s: %w", name, err)
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		_ = file.Close()
		return nil, fmt.Errorf("%s is not a regular file", name)
	}
	return file, nil
}

func writeAllocationProfile(directory string) error {
	return writeExclusiveFile(directory, "allocs.pprof", func(file *os.File) error {
		return pprof.Lookup("allocs").WriteTo(file, 0)
	})
}

func writeSummary(directory string, report *summary) error {
	return writeExclusiveFile(directory, "summary.json", func(file *os.File) error {
		encoder := json.NewEncoder(file)
		encoder.SetIndent("", "  ")
		return encoder.Encode(report)
	})
}

func writeExclusiveFile(directory, name string, write func(*os.File) error) error {
	file, err := createProfileFile(directory, name)
	if err != nil {
		return err
	}
	writeErr := write(file)
	closeErr := file.Close()
	if writeErr != nil {
		return fmt.Errorf("write %s: %w", name, writeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close %s: %w", name, closeErr)
	}
	return nil
}

func setFailure(report *summary, err error) {
	report.Error = err.Error()
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		report.Status = "canceled"
		return
	}
	report.Status = "error"
}

func fail(message string) int {
	fmt.Fprintln(os.Stderr, "profile-format:", message)
	return 2
}
