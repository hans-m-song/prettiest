// Command lintworkers measures bounded parallel Python analysis without
// changing the native CLI's serial project traversal.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"prettiest/internal/python"
)

type inputFile struct {
	Path   string `json:"path"`
	Source string `json:"source"`
}

type finding struct {
	Path      string `json:"path"`
	Rule      string `json:"rule"`
	Message   string `json:"message"`
	Line      int    `json:"line"`
	Column    int    `json:"column"`
	EndLine   int    `json:"end_line"`
	EndColumn int    `json:"end_column"`
}

type sample struct {
	WallMS             float64 `json:"wall_ms"`
	FindingCount       int     `json:"finding_count"`
	OrderedFindingsSHA string  `json:"ordered_findings_sha256"`
}

type report struct {
	Workers               int      `json:"workers"`
	InputFiles            int      `json:"input_files"`
	Warmups               int      `json:"warmups"`
	Samples               []sample `json:"samples"`
	SerialReferenceWallMS float64  `json:"serial_reference_wall_ms"`
	SerialReferenceSHA    string   `json:"serial_reference_sha256"`
	AllSamplesMatchSerial bool     `json:"all_samples_match_serial"`
}

func main() {
	manifest := flag.String("manifest", "", "JSON array of source files")
	workers := flag.Int("workers", 1, "maximum concurrent files")
	warmups := flag.Int("warmups", 2, "untimed analysis runs")
	samples := flag.Int("samples", 7, "timed analysis runs")
	flag.Parse()
	if *manifest == "" || *workers < 1 || *warmups < 0 || *samples < 1 {
		fatal("manifest, positive workers/samples and nonnegative warmups are required")
	}

	data, err := os.ReadFile(*manifest)
	if err != nil {
		fatal(err.Error())
	}
	var files []inputFile
	if err := json.Unmarshal(data, &files); err != nil {
		fatal(err.Error())
	}
	if len(files) == 0 {
		fatal("manifest contains no source files")
	}
	for i := range files {
		absolute, err := filepath.Abs(files[i].Path)
		if err != nil {
			fatal(err.Error())
		}
		files[i].Path = absolute
	}

	ctx := context.Background()
	serialStarted := time.Now()
	serial, err := analyze(ctx, files, 1)
	serialElapsed := time.Since(serialStarted)
	if err != nil {
		fatal(err.Error())
	}
	serialHash := hashFindings(serial)
	for range *warmups {
		if _, err := analyze(ctx, files, *workers); err != nil {
			fatal(err.Error())
		}
	}

	result := report{
		Workers:               *workers,
		InputFiles:            len(files),
		Warmups:               *warmups,
		SerialReferenceSHA:    serialHash,
		SerialReferenceWallMS: float64(serialElapsed.Nanoseconds()) / 1e6,
		AllSamplesMatchSerial: true,
		Samples:               make([]sample, 0, *samples),
	}
	for range *samples {
		started := time.Now()
		findings, err := analyze(ctx, files, *workers)
		elapsed := time.Since(started)
		if err != nil {
			fatal(err.Error())
		}
		digest := hashFindings(findings)
		if digest != serialHash {
			result.AllSamplesMatchSerial = false
		}
		result.Samples = append(result.Samples, sample{
			WallMS:             float64(elapsed.Nanoseconds()) / 1e6,
			FindingCount:       len(findings),
			OrderedFindingsSHA: digest,
		})
	}
	if !result.AllSamplesMatchSerial {
		fatal("parallel output differs from the serial result")
	}
	if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
		fatal(err.Error())
	}
}

func analyze(ctx context.Context, files []inputFile, workers int) ([]finding, error) {
	jobs := make(chan int)
	results := make([][]finding, len(files))
	var group sync.WaitGroup
	group.Add(workers)
	for range workers {
		go func() {
			defer group.Done()
			for index := range jobs {
				if err := ctx.Err(); err != nil {
					results[index] = []finding{{Message: err.Error()}}
					continue
				}
				diagnostics, err := python.Lint(ctx, files[index].Source)
				if err != nil {
					results[index] = []finding{{Message: err.Error()}}
					continue
				}
				for _, diagnostic := range diagnostics {
					results[index] = append(results[index], finding{
						Path:      files[index].Path,
						Rule:      diagnostic.Code,
						Message:   diagnostic.Message,
						Line:      diagnostic.StartPoint.Row + 1,
						Column:    diagnostic.StartPoint.Column + 1,
						EndLine:   diagnostic.EndPoint.Row + 1,
						EndColumn: diagnostic.EndPoint.Column + 1,
					})
				}
			}
		}()
	}
	for i := range files {
		jobs <- i
	}
	close(jobs)
	group.Wait()

	all := make([]finding, 0)
	for _, perFile := range results {
		all = append(all, perFile...)
	}
	sort.Slice(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Rule != b.Rule {
			return a.Rule < b.Rule
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Column != b.Column {
			return a.Column < b.Column
		}
		return a.Message < b.Message
	})
	return all, nil
}

func hashFindings(findings []finding) string {
	data, err := json.Marshal(findings)
	if err != nil {
		fatal(err.Error())
	}
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func fatal(message string) {
	fmt.Fprintln(os.Stderr, message)
	os.Exit(2)
}
