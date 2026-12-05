// Command profile samples the complete streaming formatter core on verified output.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"runtime/pprof"

	"prettiest/internal/format/jsonstream"
)

func main() {
	if len(os.Args) != 4 {
		panic("usage: profile SOURCE EXPECTED CPU_PROFILE")
	}
	source, err := os.Open(os.Args[1])
	check(err)
	defer func() { _ = source.Close() }()
	info, err := source.Stat()
	check(err)
	reference, err := os.ReadFile(os.Args[2])
	check(err)
	expected := sha256.Sum256(reference)
	profile, err := os.Create(os.Args[3])
	check(err)
	run := func() {
		hash := sha256.New()
		_, err := jsonstream.Format(context.Background(), source, info.Size(), hash)
		check(err)
		if !bytes.Equal(hash.Sum(nil), expected[:]) {
			panic("formatted bytes differed from reference")
		}
	}
	run()
	check(pprof.StartCPUProfile(profile))
	for range 40 {
		run()
	}
	pprof.StopCPUProfile()
	check(profile.Close())
	fmt.Println("40 checked warm outputs")
}
func check(err error) {
	if err != nil {
		panic(err)
	}
}
