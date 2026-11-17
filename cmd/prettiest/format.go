package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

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
	force := flags.Bool("force", false, "bypass built-in .git and node_modules exclusions")
	write := flags.Bool("write", false, "atomically replace completed valid files")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage:")
		fmt.Fprintln(stderr, "  prettiest format [--language ID] [--stdin-filepath PATH] [--force] [FILE]")
		fmt.Fprintln(stderr, "  prettiest format [--language ID] [--force] FILE_OR_DIR...")
		fmt.Fprintln(stderr, "  prettiest format --write [--language ID] [--force] FILE_OR_DIR...")
		fmt.Fprintln(stderr, "\nWithout --write, stdin or one file prints formatted text; multiple files or a directory report paths needing formatting to stderr. Files are never changed unless --write is set.")
		fmt.Fprintln(stderr, "Exit codes: 0 no changes needed or --write succeeded; 1 report-only formatting changes needed; 2 malformed input, usage, or operational failure.")
		fmt.Fprintln(stderr, "\nFlags:")
		flags.PrintDefaults()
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
		if *write {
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
			if err := copyDump(ctx, stdout, strings.NewReader(string(input))); err != nil {
				fmt.Fprintln(stderr, err)
				return 2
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
		return emitFormatResult(ctx, label, result, stdout, stderr)
	}
	if !*write && len(operands) == 1 {
		path := operands[0]
		if info, err := os.Stat(path); err != nil || !info.IsDir() {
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
			return emitFormatResult(ctx, path, result, stdout, stderr)
		}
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
	if name, supported := languages.ResolveFormatting(override, path); supported {
		return name, nil
	}
	if override != "" {
		return "", fmt.Errorf("unsupported formatting language %q", override)
	}
	if path == "" {
		return "", fmt.Errorf("specify --language json or go, or --stdin-filepath for stdin")
	}
	return "", fmt.Errorf("unsupported input %q; use --language json or go to select a formatter explicitly", path)
}

func emitFormatResult(ctx context.Context, label string, result *formatting.Result, stdout, stderr io.Writer) int {
	if err := ctx.Err(); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if err := copyDump(ctx, stdout, strings.NewReader(result.Text)); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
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
