package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"runtime/debug"
	"strconv"
	"strings"
)

func runCommandLine(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("prettiest", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {}

	var gcPercent *int
	var memoryLimit *int64
	flags.Func("gc-percent", "Go GC target percentage or off", func(value string) error {
		percent := -1
		if value != "off" {
			number, err := strconv.ParseInt(value, 10, 32)
			if err != nil || number < 0 {
				return fmt.Errorf("expected a nonnegative percentage or off")
			}
			percent = int(number)
		}
		gcPercent = &percent
		return nil
	})
	flags.Func("memory-limit", "soft Go runtime memory budget or off", func(value string) error {
		limit, err := parseMemoryLimit(value)
		if err != nil {
			return err
		}
		memoryLimit = &limit
		return nil
	})
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return run(ctx, nil, stdin, stdout, stderr)
		}
		return 2
	}
	if memoryLimit != nil {
		debug.SetMemoryLimit(*memoryLimit)
	}
	if gcPercent != nil {
		debug.SetGCPercent(*gcPercent)
	}
	return run(ctx, flags.Args(), stdin, stdout, stderr)
}

func parseMemoryLimit(value string) (int64, error) {
	if value == "off" {
		return math.MaxInt64, nil
	}
	end := strings.IndexFunc(value, func(char rune) bool { return char < '0' || char > '9' })
	if end < 0 {
		end = len(value)
	}
	var shift uint
	switch value[end:] {
	case "", "B":
	case "KiB":
		shift = 10
	case "MiB":
		shift = 20
	case "GiB":
		shift = 30
	case "TiB":
		shift = 40
	default:
		return 0, fmt.Errorf("use bytes or the suffix B, KiB, MiB, GiB, or TiB")
	}
	bytes, err := strconv.ParseUint(value[:end], 10, 63)
	if err != nil || bytes == 0 || bytes > math.MaxInt64>>shift {
		return 0, fmt.Errorf("memory limit must be a positive size within the Go runtime range")
	}
	return int64(bytes << shift), nil
}
