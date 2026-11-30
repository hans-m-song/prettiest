package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"unicode/utf8"

	"prettiest/internal/files"
	"prettiest/internal/languages"
	"prettiest/internal/lsp"
	"prettiest/internal/parse"
	"prettiest/internal/syntax"
	tslang "prettiest/internal/typescript"
)

const maxSourceBytes = 64 << 20
const maxOutputBytes = 128 << 20

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	status := runCommandLine(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(status)
}

// A failed operation still exits 2 if the diagnostic writer has also failed.
func fail(stderr io.Writer, message any) int {
	_, _ = fmt.Fprintln(stderr, message)
	return 2
}

const usage = `Usage:
  prettiest [--gc-percent PERCENT] [--memory-limit SIZE] COMMAND [ARGS...]
  prettiest format [--language ansible|css|go|html|javascriptreact|json|markdown|python|swift|terraform|toml|typescript|yaml] [--stdin-filepath PATH] [--force] [FILE]
  prettiest format --stream [--language json] [--stdin-filepath PATH] [--force] [FILE]
  prettiest format [--write] [--language ansible|css|go|html|javascriptreact|json|markdown|python|swift|terraform|toml|typescript|yaml] [--force] FILE_OR_DIR...
  prettiest lint [--language ID] [--provider NAME] [--json] (FILE... | --workspace DIR)
  prettiest capabilities [--language ID] [--json]
  prettiest inspect [--language go|gotemplate|json|swift|typescript] [--json | --summary] [--incremental] [--previous PATH]... [FILE]
  prettiest lsp [--stdio]

Without --write, format prints stdin or one formatted file. With multiple files or a
directory it reports paths needing formatting to stderr. Lint checks saved files
and projects with built-in JSON and Terraform diagnostics or external tools.
Run a command with --help for its options.
Ansible, CSS, HTML, JSX, Markdown, Swift, Terraform, TOML, TypeScript and YAML formatting accepts explicit files and stdin.
Stream mode accepts supported JSON objects from one file or stdin.
Inspection snapshot options apply to JSON.

Exit codes: 0 success, 1 formatting changes needed or lint findings,
2 malformed format input, invalid usage or operational failure.
Put flags before file operands.
Put runtime flags before the command. --gc-percent sets the Go GC target.
--memory-limit sets a soft Go runtime memory budget, e.g. 512MiB.
Both accept off. Omitted flags use the Go runtime defaults or environment.
`

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "help" {
		if _, err := io.WriteString(stdout, usage); err != nil {
			return fail(stderr, err)
		}
		return 0
	}
	switch args[0] {
	case "lint":
		return runLint(ctx, args[1:], stdout, stderr)
	case "capabilities":
		return runCapabilities(args[1:], stdout, stderr)
	case "lsp":
		flags := flag.NewFlagSet("lsp", flag.ContinueOnError)
		flags.SetOutput(stderr)
		stdio := flags.Bool("stdio", true, "serve LSP over stdin/stdout")
		if err := flags.Parse(args[1:]); err != nil {
			if err == flag.ErrHelp {
				return 0
			}
			return 2
		}
		if flags.NArg() != 0 {
			return fail(stderr, "lsp accepts no file operands")
		}
		if !*stdio {
			return fail(stderr, "lsp supports only stdio")
		}
		return lsp.Run(ctx, stdin, stdout, stderr)
	case "inspect":
		return runInspect(ctx, args[1:], stdin, stdout, stderr)
	case "format":
		return runFormat(ctx, args[1:], stdin, stdout, stderr)
	default:
		return fail(stderr, fmt.Sprintf("unknown command %q; supported commands: format, lint, capabilities, inspect, lsp", args[0]))
	}
}

func runInspect(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("inspect", flag.ContinueOnError)
	flags.SetOutput(stderr)
	languageName := flags.String("language", "", "built-in language; required for stdin")
	asJSON := flags.Bool("json", false, "print a source-backed JSON tree dump")
	var previous []string
	flags.Func("previous", "previous JSON or TypeScript snapshot, oldest first; repeat up to 16 times", func(value string) error {
		if value == "" {
			return fmt.Errorf("previous snapshot path must not be empty")
		}
		if len(previous) == 16 {
			return fmt.Errorf("inspect accepts at most 16 previous snapshots")
		}
		previous = append(previous, value)
		return nil
	})
	incremental := flags.Bool("incremental", false, "capture fresh JSON or TypeScript parser counters")
	summary := flags.Bool("summary", false, "print a short tree summary and available parser-work counters")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() > 1 {
		return fail(stderr, "inspect accepts at most one input file")
	}
	if *summary && *asJSON {
		return fail(stderr, "choose --summary or --json")
	}
	if *languageName == "" && flags.NArg() == 1 {
		*languageName = languages.InspectionLanguage(flags.Arg(0))
	}
	if *languageName == "" {
		return fail(stderr, "specify --language go, gotemplate, json, swift, or typescript for stdin or an unrecognized filename")
	}
	if !languages.SupportsInspection(*languageName) {
		return fail(stderr, fmt.Sprintf("unsupported inspection language %q", *languageName))
	}
	var source string
	if flags.NArg() == 1 {
		file, err := files.Read(ctx, flags.Arg(0), maxSourceBytes)
		if err != nil {
			return fail(stderr, err)
		}
		source = file.Source()
	} else {
		input, err := readSource(ctx, stdin, maxSourceBytes)
		if err != nil {
			return fail(stderr, err)
		}
		source = input
	}
	if *languageName == "gotemplate" {
		if *incremental || len(previous) != 0 {
			return fail(stderr, "template inspection requires a fresh parse")
		}
		result, err := inspectGoTemplate(ctx, source)
		if err != nil {
			return fail(stderr, err)
		}
		return writeInspection(ctx, stdout, stderr, result, *summary, *asJSON)
	}
	if *languageName == "go" || *languageName == "swift" {
		if *incremental || len(previous) != 0 {
			return fail(stderr, "Go and Swift inspection require a fresh parse")
		}
		return writeNativeInspection(ctx, stdout, stderr, *languageName, source, *summary, *asJSON)
	}
	if *languageName == "typescript" {
		if *incremental || len(previous) != 0 {
			var snapshot *tslang.Snapshot
			for _, path := range previous {
				old, readErr := files.Read(ctx, path, maxSourceBytes)
				if readErr != nil {
					if snapshot != nil {
						snapshot.Release()
					}
					return fail(stderr, readErr)
				}
				next, _, reparseErr := tslang.Reparse(ctx, snapshot, []byte(old.Source()))
				if snapshot != nil {
					snapshot.Release()
				}
				if reparseErr != nil {
					return fail(stderr, reparseErr)
				}
				snapshot = next
			}
			tree, diagnostics, reuse, reparseErr := inspectTypeScriptReparse(ctx, source, snapshot)
			if snapshot != nil {
				snapshot.Release()
			}
			if reparseErr != nil {
				return fail(stderr, reparseErr)
			}
			defer tree.Release()
			return writeInspection(ctx, stdout, stderr, inspectionResult{tree: tree, diagnostics: diagnostics, typescriptReuse: reuse}, *summary, *asJSON)
		}
		tree, diagnostics, err := inspectTypeScript(ctx, source)
		if err != nil {
			return fail(stderr, err)
		}
		defer tree.Release()
		return writeInspection(ctx, stdout, stderr, inspectionResult{tree: tree, diagnostics: diagnostics}, *summary, *asJSON)
	}
	language, _ := languages.Lookup(*languageName)
	var err error
	var result *parse.Result
	if len(previous) != 0 {
		var snapshot *parse.Result
		for _, path := range previous {
			old, readErr := files.Read(ctx, path, maxSourceBytes)
			if readErr != nil {
				return fail(stderr, readErr)
			}
			snapshot, err = parse.Reparse(ctx, language, snapshot, old.Source())
			if err != nil {
				return fail(stderr, err)
			}
		}
		result, err = parse.Reparse(ctx, language, snapshot, source)
	} else if *incremental {
		result, err = parse.Reparse(ctx, language, nil, source)
	} else {
		result, err = parse.Recover(ctx, language, source)
	}
	if err != nil {
		return fail(stderr, err)
	}
	if result == nil || !result.Complete || result.Tree == nil {
		return fail(stderr, "inspection did not produce a complete parse result")
	}
	return writeInspection(ctx, stdout, stderr, inspectionResult{
		tree: result.Tree, diagnostics: result.Diagnostics, recovery: &result.Statistics, reuse: result.Reuse,
	}, *summary, *asJSON)
}

type inspectionTree interface {
	Source() string
	Root() int
	Len() int
	Node(int) (syntax.Node, bool)
}

type inspectionResult struct {
	tree            inspectionTree
	diagnostics     []parse.Diagnostic
	recovery        *parse.RecoveryStats
	reuse           *parse.ReuseStats
	typescriptReuse *tslang.Reuse
}

func writeInspection(ctx context.Context, stdout, stderr io.Writer, result inspectionResult, summary, asJSON bool) int {
	var buf bytes.Buffer
	output := &limitedWriter{ctx: ctx, dst: &buf, remaining: maxOutputBytes}
	var err error
	if summary {
		err = printSummary(ctx, output, result)
	} else if asJSON {
		err = printJSON(ctx, output, result)
	} else {
		err = printTree(ctx, output, result.tree)
	}
	if err != nil {
		return fail(stderr, err)
	}
	if err := ctx.Err(); err != nil {
		return fail(stderr, err)
	}
	if err := copyDump(ctx, stdout, &buf); err != nil {
		return fail(stderr, err)
	}
	for _, diagnostic := range result.diagnostics {
		if ctx.Err() != nil {
			return fail(stderr, ctx.Err())
		}
		if _, err := fmt.Fprintf(stderr, "%s at row %d, byte column %d (bytes %d:%d): %s\n", diagnostic.Code, diagnostic.StartPoint.Row, diagnostic.StartPoint.Column, diagnostic.StartByte, diagnostic.EndByte, diagnostic.Message); err != nil {
			return 2
		}
	}
	if len(result.diagnostics) > 0 {
		return 2
	}
	return 0
}

// As with stdin, a blocked output pipe must not trap the standalone command
// after cancellation. The goroutine owns the buffer until process termination.
func copyDump(ctx context.Context, output io.Writer, dump io.Reader) error {
	ready := make(chan error, 1)
	go func() {
		_, err := io.Copy(output, dump)
		ready <- err
	}()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-ready:
		return err
	}
}

// Stdin can block indefinitely. Let the command finish on cancellation even
// when its reader cannot be interrupted; main then terminates the process.
func readSource(ctx context.Context, input io.Reader, limit int) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	type result struct {
		data []byte
		err  error
	}
	ready := make(chan result, 1)
	go func() {
		data, err := io.ReadAll(io.LimitReader(input, int64(limit)+1))
		ready <- result{data: data, err: err}
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case r := <-ready:
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if len(r.data) > limit {
			return "", fmt.Errorf("input exceeds %d MiB source limit", limit>>20)
		}
		return string(r.data), r.err
	}
}

type limitedWriter struct {
	ctx       context.Context
	dst       io.Writer
	remaining int
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	if len(p) > w.remaining {
		return 0, fmt.Errorf("tree dump exceeds 128 MiB output limit")
	}
	n, err := w.dst.Write(p)
	w.remaining -= n
	return n, err
}

// Encode one record at a time rather than first marshaling the entire tree.
func printJSON(ctx context.Context, w io.Writer, result inspectionResult) error {
	tree := result.tree
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	if _, err := io.WriteString(w, "{\"source\":"); err != nil {
		return err
	}
	if err := encoder.Encode(tree.Source()); err != nil {
		return err
	}
	// JSON strings replace invalid UTF-8. Keep an exact byte representation for
	// damaged encoding, alongside the readable source field.
	if !utf8.ValidString(tree.Source()) {
		if _, err := io.WriteString(w, ",\"sourceBytesBase64\":"); err != nil {
			return err
		}
		if err := encoder.Encode(base64.StdEncoding.EncodeToString([]byte(tree.Source()))); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(w, ",\"root\":%d,\"nodes\":[\n", tree.Root()); err != nil {
		return err
	}
	for i := 0; i < tree.Len(); i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if i > 0 {
			if _, err := io.WriteString(w, ","); err != nil {
				return err
			}
		}
		node, ok := tree.Node(i)
		if !ok {
			return fmt.Errorf("invalid tree node %d", i)
		}
		if err := encoder.Encode(node); err != nil {
			return err
		}
	}
	if _, err := io.WriteString(w, "],\"complete\":true,\"diagnostics\":"); err != nil {
		return err
	}
	if err := encoder.Encode(result.diagnostics); err != nil {
		return err
	}
	if result.recovery != nil {
		if _, err := io.WriteString(w, ",\"recovery\":"); err != nil {
			return err
		}
		if err := encoder.Encode(result.recovery); err != nil {
			return err
		}
	}
	if result.reuse != nil {
		if _, err := io.WriteString(w, ",\"reuse\":"); err != nil {
			return err
		}
		if err := encoder.Encode(result.reuse); err != nil {
			return err
		}
	}
	if result.typescriptReuse != nil {
		if _, err := io.WriteString(w, ",\"typescriptIncremental\":"); err != nil {
			return err
		}
		if err := encoder.Encode(result.typescriptReuse); err != nil {
			return err
		}
	}
	_, err := io.WriteString(w, "}\n")
	return err
}

func printSummary(ctx context.Context, w io.Writer, result inspectionResult) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "complete: true; source: %d bytes; nodes: %d; syntax diagnostics: %d\n", len(result.tree.Source()), result.tree.Len(), len(result.diagnostics)); err != nil {
		return err
	}
	if r := result.reuse; r != nil {
		_, err := fmt.Fprintf(w, "incremental: reused %d subtrees / %d bytes; cloned %d nodes\nlexer scanned: %d bytes; parser dispatches: %d\nchanged bytes: %d:%d -> %d:%d; fallback: %s\n", r.ReusedSubtrees, r.ReusedBytes, r.ClonedNodes, r.LexedBytes, r.ParserSteps, r.ChangedStartByte, r.OldEndByte, r.ChangedStartByte, r.NewEndByte, r.FallbackReason)
		return err
	}
	if r := result.typescriptReuse; r != nil {
		_, err := fmt.Fprintf(w, "TypeScript incremental: old-tree route %t; compact reuse %d subtrees / %d bytes; fallback: %s\n", r.OldTreeRoute, r.Subtrees, r.Bytes, r.Fallback)
		return err
	}
	return nil
}

func printTree(ctx context.Context, w io.Writer, tree inspectionTree) error {
	type entry struct {
		id    int
		depth int
		field string
	}
	stack := []entry{{id: tree.Root()}}
	for len(stack) != 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		e := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		n, ok := tree.Node(e.id)
		if !ok {
			return fmt.Errorf("invalid tree node %d", e.id)
		}
		label := n.Type
		if !n.Named {
			label = fmt.Sprintf("%q", label)
		}
		if e.field != "" {
			label = e.field + ": " + label
		}
		if n.Extra {
			label += " (extra)"
		}
		if n.Missing {
			label += " (MISSING)"
		}
		if _, err := fmt.Fprintf(w, "%s%s [%d:%d-%d:%d] bytes=%d:%d", strings.Repeat("  ", e.depth), label, n.StartPoint.Row, n.StartPoint.Column, n.EndPoint.Row, n.EndPoint.Column, n.StartByte, n.EndByte); err != nil {
			return err
		}
		if len(n.Children) == 0 {
			if n.StartByte < 0 || n.EndByte < n.StartByte || n.EndByte > len(tree.Source()) {
				return fmt.Errorf("invalid source range")
			}
			if _, err := fmt.Fprintf(w, " %q", tree.Source()[n.StartByte:n.EndByte]); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintln(w); err != nil {
			return err
		}
		for i := len(n.Children) - 1; i >= 0; i-- {
			child := n.Children[i]
			stack = append(stack, entry{id: child.Node, depth: e.depth + 1, field: child.Field})
		}
	}
	return nil
}
