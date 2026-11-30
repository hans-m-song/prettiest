package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"

	"prettiest/internal/files"
	formatting "prettiest/internal/format"
	"prettiest/internal/languages"
	"prettiest/internal/parse"
)

func runFormat(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("format", flag.ContinueOnError)
	flags.SetOutput(stderr)
	language := flags.String("language", "", "built-in language override")
	stdinPath := flags.String("stdin-filepath", "", "language/exclusion context for stdin; never read as a file")
	force := flags.Bool("force", false, "bypass built-in directory exclusions")
	workers := flags.Int("workers", 0, "parallel Go report-only formatting checks (1-3 workers)")
	write := flags.Bool("write", false, "atomically replace completed valid files")
	stream := flags.Bool("stream", false, "format one large JSON input with bounded memory")
	flags.Usage = func() {
		_, _ = io.WriteString(stderr, `Usage:
  prettiest format [--language ID] [--stdin-filepath PATH] [--force] [FILE]
  prettiest format --stream [--language json] [--stdin-filepath PATH] [--force] [FILE]
  prettiest format --workers 3 FILE_OR_DIR...
  prettiest format [--write] [--language ID] [--force] FILE_OR_DIR...

Without --write, stdin or one file prints formatted text. Multiple files or a
directory report paths needing formatting to stderr. Exit 1 means changes are
needed. Invalid input or an operational failure exits 2.
--stream accepts one JSON file or stdin and stages all output before printing.
It is report-only; --write is unsupported.
Ansible, CSS, HTML, JSX, Markdown, Swift, Terraform, TOML, TypeScript and YAML support explicit files and stdin.
--workers is for report-only checks of multiple Go files. It accepts 1 through 3; the default is serial.

Flags:
`)
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	workersSpecified := false
	flags.Visit(func(current *flag.Flag) {
		workersSpecified = workersSpecified || current.Name == "workers"
	})
	if workersSpecified && (*workers < 1 || *workers > 3) {
		return fail(stderr, "--workers must be between 1 and 3")
	}
	if *workers > 0 && (*write || *stream) {
		return fail(stderr, "--workers is supported only for report-only file checks")
	}
	operands := flags.Args()
	if len(operands) > 0 && *stdinPath != "" {
		return fail(stderr, "--stdin-filepath is only valid when reading stdin")
	}
	if *stream {
		if *write {
			return fail(stderr, "--write is not supported with --stream")
		}
		return runStreamFormat(ctx, operands, stdin, stdout, stderr, *language, *stdinPath, *force)
	}
	fromStdin := len(operands) == 0
	if fromStdin && *write {
		return fail(stderr, "--write requires file or directory operands")
	}
	explicitOnly := false
	if name, ok := languages.ResolveCLIFormatting(*language, ""); ok {
		_, discoverable := languages.ResolveDiscoveredFormatting(name, "")
		explicitOnly = !discoverable
	}
	if explicitOnly {
		for _, path := range operands {
			if !*force && files.Excluded(path) {
				continue
			}
			if info, err := os.Stat(path); err == nil && info.IsDir() {
				return fail(stderr, fmt.Sprintf("%q: %s formatting requires an explicit file or stdin", path, *language))
			}
		}
	}
	singleFile := false
	if !*write && len(operands) == 1 {
		info, err := os.Stat(operands[0])
		singleFile = err != nil || !info.IsDir()
	}
	if fromStdin || singleFile {
		if *workers > 0 {
			return fail(stderr, "--workers requires multiple files or a directory")
		}
		path := *stdinPath
		if singleFile {
			path = operands[0]
		}
		excluded := !*force && path != "" && files.Excluded(path)
		name, err := formatLanguage(*language, path)
		if err != nil && !excluded {
			return fail(stderr, err)
		}
		limit := formatting.SourceLimit(name)
		if excluded {
			limit = formatting.MaxSourceBytes
		}
		var source string
		if fromStdin {
			source, err = readSource(ctx, stdin, limit)
		} else {
			var snapshot *files.Snapshot
			snapshot, err = files.Read(ctx, path, limit)
			if err == nil {
				source = snapshot.Source()
			}
		}
		if err != nil {
			return fail(stderr, err)
		}
		if excluded {
			if _, err := fmt.Fprintf(stderr, "skipping excluded input %q\n", path); err != nil {
				return 2
			}
			if err := copyDump(ctx, stdout, strings.NewReader(source)); err != nil {
				return fail(stderr, err)
			}
			return 0
		}
		if path == "" {
			path = "<stdin>"
		}
		result, err := formatting.Format(ctx, name, source)
		if err != nil {
			return fail(stderr, fmt.Sprintf("%q: %v", path, err))
		}
		return emitFormatResult(ctx, path, result, stdout, stderr)
	}
	// Only the CLI directory languages have a discovery filter. Explicit-only
	// formatters have already rejected directory operands above.
	filter := *language
	if explicitOnly {
		filter = ""
	}
	var entries []files.Entry
	err := files.Walk(ctx, operands, *force, filter, func(entry files.Entry) bool {
		entries = append(entries, entry)
		return true
	})
	if err != nil {
		return fail(stderr, err)
	}
	if *workers > 0 {
		if len(entries) < 2 {
			return fail(stderr, "--workers requires multiple Go files")
		}
		for _, entry := range entries {
			if entry.Err != nil || (entry.Excluded && !*force) {
				continue
			}
			name, err := formatLanguage(*language, entry.Path)
			if err != nil || name != "go" {
				return fail(stderr, "--workers supports only Go files")
			}
		}
		return checkGoFiles(ctx, entries, *workers, *force, stderr)
	}
	status := 0
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return fail(stderr, err)
		}
		if entry.Err != nil {
			status = fail(stderr, entry.Err)
			continue
		}
		if entry.Excluded && !*force {
			if _, err := fmt.Fprintf(stderr, "skipping excluded input %q\n", entry.Path); err != nil {
				return 2
			}
			continue
		}
		name, err := formatLanguage(*language, entry.Path)
		if err != nil {
			status = fail(stderr, err)
			continue
		}
		snapshot, err := files.Read(ctx, entry.Path, formatting.SourceLimit(name))
		if err != nil {
			status = fail(stderr, err)
			continue
		}
		result, err := formatting.Format(ctx, name, snapshot.Source())
		if err != nil {
			status = fail(stderr, fmt.Sprintf("%q: %v", entry.Path, err))
			continue
		}
		if len(result.Diagnostics) > 0 {
			if err := formatDiagnostics(ctx, entry.Path, result.Diagnostics, stderr); err != nil {
				return 2
			}
			status = 2
			continue
		}
		if !*write {
			if result.Changed {
				if _, err := fmt.Fprintf(stderr, "%q needs formatting\n", entry.Path); err != nil {
					return 2
				}
				status = max(status, 1)
			}
			continue
		}
		if err := files.Write(ctx, snapshot, result.Text); err != nil {
			status = fail(stderr, err)
			continue
		}
		if result.Changed {
			_, err = fmt.Fprintf(stderr, "formatted %q\n", entry.Path)
		} else {
			_, err = fmt.Fprintf(stderr, "unchanged %q\n", entry.Path)
		}
		if err != nil {
			return 2
		}
	}
	return status
}

type goFileCheck struct {
	changed     bool
	diagnostics []parse.Diagnostic
	err         error
}

func checkGoFiles(ctx context.Context, entries []files.Entry, workers int, force bool, stderr io.Writer) int {
	// A small lookahead keeps the worker pool busy while bounding retained results.
	window := workers * 2
	jobs := make(chan int, window)
	results := make([]chan goFileCheck, window)
	for index := range results {
		results[index] = make(chan goFileCheck, 1)
	}
	var group sync.WaitGroup
	for range workers {
		group.Add(1)
		go func() {
			defer group.Done()
			for index := range jobs {
				results[index%window] <- checkGoFile(ctx, entries[index].Path)
			}
		}()
	}

	stopWorkers := func() {
		close(jobs)
		group.Wait()
	}
	dispatch := func(index int) {
		entry := entries[index]
		if entry.Err != nil {
			results[index%window] <- goFileCheck{err: entry.Err}
		} else if entry.Excluded && !force {
			results[index%window] <- goFileCheck{}
		} else {
			jobs <- index
		}
	}
	nextDispatch := 0
	for nextDispatch < len(entries) && nextDispatch < window {
		dispatch(nextDispatch)
		nextDispatch++
	}

	status := 0
	for index, entry := range entries {
		if err := ctx.Err(); err != nil {
			stopWorkers()
			return fail(stderr, err)
		}
		var result goFileCheck
		select {
		case result = <-results[index%window]:
		case <-ctx.Done():
			stopWorkers()
			return fail(stderr, ctx.Err())
		}
		if entry.Err != nil {
			status = fail(stderr, entry.Err)
		} else if entry.Excluded && !force {
			if _, err := fmt.Fprintf(stderr, "skipping excluded input %q\n", entry.Path); err != nil {
				stopWorkers()
				return 2
			}
		} else if result.err != nil {
			status = fail(stderr, result.err)
		} else if len(result.diagnostics) > 0 {
			if err := formatDiagnostics(ctx, entry.Path, result.diagnostics, stderr); err != nil {
				stopWorkers()
				return 2
			}
			status = 2
		} else if result.changed {
			if _, err := fmt.Fprintf(stderr, "%q needs formatting\n", entry.Path); err != nil {
				stopWorkers()
				return 2
			}
			status = max(status, 1)
		}
		if nextDispatch < len(entries) {
			if err := ctx.Err(); err != nil {
				stopWorkers()
				return fail(stderr, err)
			}
			dispatch(nextDispatch)
			nextDispatch++
		}
	}
	stopWorkers()
	return status
}

func checkGoFile(ctx context.Context, path string) goFileCheck {
	snapshot, err := files.Read(ctx, path, formatting.SourceLimit("go"))
	if err != nil {
		return goFileCheck{err: err}
	}
	result, err := formatting.Format(ctx, "go", snapshot.Source())
	if err != nil {
		return goFileCheck{err: fmt.Errorf("%q: %v", path, err)}
	}
	return goFileCheck{changed: result.Changed, diagnostics: result.Diagnostics}
}

func formatLanguage(override, path string) (string, error) {
	if name, supported := languages.ResolveCLIFormatting(override, path); supported {
		return name, nil
	}
	if override != "" {
		return "", fmt.Errorf("unsupported formatting language %q", override)
	}
	if path == "" {
		return "", fmt.Errorf("specify --language ansible, css, go, html, javascriptreact, json, markdown, python, swift, terraform, toml, typescript, or yaml, or --stdin-filepath for stdin")
	}
	return "", fmt.Errorf("unsupported input %q; use --language to select a supported formatter explicitly", path)
}

func emitFormatResult(ctx context.Context, label string, result *formatting.Result, stdout, stderr io.Writer) int {
	if err := ctx.Err(); err != nil {
		return fail(stderr, err)
	}
	if err := copyDump(ctx, stdout, strings.NewReader(result.Text)); err != nil {
		return fail(stderr, err)
	}
	if err := formatDiagnostics(ctx, label, result.Diagnostics, stderr); err != nil {
		return 2
	}
	if len(result.Diagnostics) > 0 {
		return 2
	}
	if result.Changed {
		return 1
	}
	return 0
}

func formatDiagnostics(ctx context.Context, label string, diagnostics []parse.Diagnostic, stderr io.Writer) error {
	for _, diagnostic := range diagnostics {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(stderr, "%q: %s at row %d, byte column %d (bytes %d:%d): %s\n", label, diagnostic.Code, diagnostic.StartPoint.Row, diagnostic.StartPoint.Column, diagnostic.StartByte, diagnostic.EndByte, diagnostic.Message); err != nil {
			return err
		}
	}
	return nil
}
