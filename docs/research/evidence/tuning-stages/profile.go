// Command profile captures warm Python formatting cost on the exact-output subset.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"prettiest/internal/format"
	"runtime"
	"runtime/pprof"
)

func main() {
	if len(os.Args) != 4 {
		panic("usage: profile MANIFEST CPU_PROFILE ALLOC_PROFILE")
	}
	data, err := os.ReadFile(os.Args[1])
	check(err)
	var manifest struct {
		Root  string   `json:"source_root"`
		Files []string `json:"exact_output_match_files"`
	}
	check(json.Unmarshal(data, &manifest))
	if len(manifest.Files) != 54 {
		panic("unexpected corpus size")
	}
	sources := make([]string, len(manifest.Files))
	for i, name := range manifest.Files {
		content, err := os.ReadFile(filepath.Join(manifest.Root, name))
		check(err)
		sources[i] = string(content)
	}
	run := func() {
		for i, source := range sources {
			r, err := format.Format(context.Background(), "python", source)
			check(err)
			if r.Changed || len(r.Diagnostics) > 0 || r.Text != source {
				panic(manifest.Files[i])
			}
		}
	}
	run()
	cpu, err := os.Create(os.Args[2])
	check(err)
	check(pprof.StartCPUProfile(cpu))
	for range 40 {
		run()
	}
	pprof.StopCPUProfile()
	check(cpu.Close())
	runtime.GC()
	allocations, err := os.Create(os.Args[3])
	check(err)
	check(pprof.Lookup("allocs").WriteTo(allocations, 0))
	check(allocations.Close())
	fmt.Println("40 warm passes x 54 exact outputs")
}
func check(err error) {
	if err != nil {
		panic(err)
	}
}
