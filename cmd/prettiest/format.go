package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"prettiest/internal/files"
	formatting "prettiest/internal/format"
	"prettiest/internal/parse"
)

func runFormat(ctx context.Context, command string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	language := flags.String("language", "", "built-in language override")
	stdinPath := flags.String("stdin-filepath", "", "language/exclusion context for stdin; never read as a file")
	force := flags.Bool("force", false, "bypass built-in .git and node_modules exclusions")
	write := false
	if command == "format" {
		flags.BoolVar(&write, "write", false, "atomically replace completed valid files")
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	operands := flags.Args()
	if len(operands) > 0 && *stdinPath != "" {
		fmt.Fprintln(stderr, "--stdin-filepath is only valid when reading stdin")
		return 2
	}
	if len(operands) == 0 {
		if write {
			fmt.Fprintln(stderr, "--write requires file or directory operands")
			return 2
		}
		input, err := readSource(ctx, stdin)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		if len(input) > formatting.MaxSourceBytes {
			fmt.Fprintln(stderr, "input exceeds 64 MiB source limit")
			return 2
		}
		label := *stdinPath
		if label == "" {
			label = "<stdin>"
		}
		if !*force && *stdinPath != "" && files.Excluded(*stdinPath) {
			if _, err := fmt.Fprintf(stderr, "skipping excluded input %q\n", label); err != nil {
				return 2
			}
			if command == "format" {
				if err := copyDump(ctx, stdout, strings.NewReader(string(input))); err != nil {
					fmt.Fprintln(stderr, err)
					return 2
				}
			}
			return 0
		}
		name, err := formatLanguage(*language, *stdinPath)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		result, err := formatting.Format(ctx, name, string(input))
		if err != nil {
			fmt.Fprintf(stderr, "%q: %v\n", label, err)
			return 2
		}
		return emitFormatResult(ctx, label, command, result, stdout, stderr)
	}
	if command == "format" && !write {
		if len(operands) != 1 {
			fmt.Fprintln(stderr, "stdout formatting requires one file; use --write for multiple files or directories")
			return 2
		}
		path := operands[0]
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			fmt.Fprintln(stderr, "stdout formatting requires one file; use --write for directories")
			return 2
		}
		snapshot, err := files.Read(ctx, path, formatting.MaxSourceBytes)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		if !*force && files.Excluded(path) {
			if _, err := fmt.Fprintf(stderr, "skipping excluded input %q\n", path); err != nil {
				return 2
			}
			if err := copyDump(ctx, stdout, strings.NewReader(snapshot.Source())); err != nil {
				fmt.Fprintln(stderr, err)
				return 2
			}
			return 0
		}
		name, err := formatLanguage(*language, path)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		result, err := formatting.Format(ctx, name, snapshot.Source())
		if err != nil {
			fmt.Fprintf(stderr, "%q: %v\n", path, err)
			return 2
		}
		return emitFormatResult(ctx, path, command, result, stdout, stderr)
	}
	entries, err := files.Expand(ctx, operands, *force)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	status := 0
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		if entry.Err != nil {
			fmt.Fprintln(stderr, entry.Err)
			status = 2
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
			fmt.Fprintln(stderr, err)
			status = 2
			continue
		}
		snapshot, err := files.Read(ctx, entry.Path, formatting.MaxSourceBytes)
		if err != nil {
			fmt.Fprintln(stderr, err)
			status = 2
			continue
		}
		result, err := formatting.Format(ctx, name, snapshot.Source())
		if err != nil {
			fmt.Fprintf(stderr, "%q: %v\n", entry.Path, err)
			status = 2
			continue
		}
		if len(result.Diagnostics) > 0 {
			if err := formatDiagnostics(ctx, entry.Path, result.Diagnostics, stderr); err != nil {
				return 2
			}
			status = 2
			continue
		}
		if command == "check" {
			if result.Changed {
				if _, err := fmt.Fprintf(stderr, "%q needs formatting\n", entry.Path); err != nil {
					return 2
				}
				status = max(status, 1)
			}
			continue
		}
		if err := files.Write(ctx, snapshot, result.Text); err != nil {
			fmt.Fprintln(stderr, err)
			status = 2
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

func formatLanguage(override, path string) (string, error) {
	if override != "" {
		if override != "json" {
			return "", fmt.Errorf("unsupported formatting language %q", override)
		}
		return override, nil
	}
	if strings.EqualFold(filepath.Ext(path), ".json") {
		return "json", nil
	}
	if path == "" {
		return "", fmt.Errorf("specify --language json or --stdin-filepath name.json for stdin")
	}
	return "", fmt.Errorf("unsupported input %q; use --language json to select JSON explicitly", path)
}

func emitFormatResult(ctx context.Context, label, command string, result *formatting.Result, stdout, stderr io.Writer) int {
	if err := ctx.Err(); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if command == "format" {
		if err := copyDump(ctx, stdout, strings.NewReader(result.Text)); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
	}
	if err := formatDiagnostics(ctx, label, result.Diagnostics, stderr); err != nil {
		return 2
	}
	if len(result.Diagnostics) > 0 {
		return 2
	}
	if command == "check" && result.Changed {
		if _, err := fmt.Fprintf(stderr, "%q needs formatting\n", label); err != nil {
			return 2
		}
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
