package format

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	gofmt "go/format"
	"go/parser"
	"go/printer"
	"go/scanner"
	"go/token"
	"io"
	"runtime"
	"sort"
	"unicode/utf8"

	"prettiest/internal/parse"
)

const (
	maxGoSourceBytes = 8 << 20
	maxGoASTNodes    = 250_000
	maxGoASTDepth    = 256
	maxGoDiagnostics = 256
)

func formatGo(ctx context.Context, source string) (*Result, error) {
	if ctx == nil {
		return nil, fmt.Errorf("formatting Go source requires a context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > maxGoSourceBytes {
		return nil, fmt.Errorf("formatting Go source exceeds the 8 MiB limit")
	}

	fset := token.NewFileSet()
	file, parseErr := parser.ParseFile(fset, "source.go", source, parser.ParseComments|parser.SkipObjectResolution)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if parseErr != nil {
		diagnostics, err := goParseDiagnostics(ctx, source, parseErr)
		if err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return &Result{Text: source, Diagnostics: diagnostics}, nil
	}
	if file == nil {
		return nil, fmt.Errorf("parser returned neither a file nor an error for Go source")
	}
	structs, err := inspectGoAST(ctx, file)
	if err != nil {
		return nil, fmt.Errorf("inspect Go syntax tree: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	tagsChanged, err := alignGoStructTags(ctx, fset, source, structs)
	if err != nil {
		return nil, fmt.Errorf("align Go struct tags: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ast.SortImports(fset, file)
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	writer := &formatOutputWriter{ctx: ctx}
	if err := printGoFile(writer, fset, file, tagsChanged); err != nil {
		return nil, fmt.Errorf("format Go source: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	formatted := writer.buffer.String()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &Result{Text: formatted, Changed: formatted != source}, nil
}

func printGoFile(dst io.Writer, fset *token.FileSet, file *ast.File, tagsChanged bool) error {
	// Rewritten literals can extend beyond their original token positions.
	// Retain the accepted format.Node path for those files and for toolchains
	// whose internal number-normalization mode we have not verified.
	if tagsChanged || runtime.Version() != "go1.27.1" {
		return gofmt.Node(dst, fset, file)
	}
	// Go 1.27.1 cmd/gofmt/gofmt.go uses this configuration after SortImports.
	// The file belongs to us, so a grouped import needs no defensive AST copy.
	const normalizeNumbers printer.Mode = 1 << 30
	cfg := printer.Config{Mode: printer.UseSpaces | printer.TabIndent | normalizeNumbers, Tabwidth: 8}
	return cfg.Fprint(dst, fset, file)
}

func goParseDiagnostics(ctx context.Context, source string, parseErr error) ([]parse.Diagnostic, error) {
	var parseErrors scanner.ErrorList
	if errors.As(parseErr, &parseErrors) {
		limit := min(len(parseErrors), maxGoDiagnostics)
		diagnostics := make([]parse.Diagnostic, 0, limit)
		for _, parseError := range parseErrors[:limit] {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if parseError == nil {
				continue
			}
			start := parseError.Pos.Offset
			if start < 0 {
				start = 0
			} else if start > len(source) {
				start = len(source)
			}
			end := start
			if start < len(source) {
				_, width := utf8.DecodeRuneInString(source[start:])
				end += width
			}
			diagnostics = append(diagnostics, parse.Diagnostic{
				Code:      "go-syntax",
				Message:   parseError.Msg,
				StartByte: start,
				EndByte:   end,
			})
		}
		if len(diagnostics) > 0 {
			sort.SliceStable(diagnostics, func(left, right int) bool {
				return diagnostics[left].StartByte < diagnostics[right].StartByte
			})
			if err := physicalDiagnosticPoints(ctx, source, diagnostics); err != nil {
				return nil, err
			}
			return diagnostics, nil
		}
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	diagnostics := []parse.Diagnostic{{Code: "go-syntax", Message: parseErr.Error()}}
	if err := physicalDiagnosticPoints(ctx, source, diagnostics); err != nil {
		return nil, err
	}
	return diagnostics, nil
}

type goASTWalkAbort struct {
	err error
}

func inspectGoAST(ctx context.Context, root ast.Node) ([]*ast.StructType, error) {
	nodes := 0
	depth := 0
	var abortErr error
	var structs []*ast.StructType
	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				abort, ok := recovered.(goASTWalkAbort)
				if !ok {
					panic(recovered)
				}
				abortErr = abort.err
			}
		}()

		ast.Inspect(root, func(node ast.Node) bool {
			if node == nil {
				depth--
				return false
			}
			nodes++
			if nodes > maxGoASTNodes {
				panic(goASTWalkAbort{err: fmt.Errorf("syntax tree for Go source exceeds %d AST nodes", maxGoASTNodes)})
			}
			depth++
			if depth > maxGoASTDepth {
				panic(goASTWalkAbort{err: fmt.Errorf("syntax tree for Go source exceeds depth %d", maxGoASTDepth)})
			}
			if err := ctx.Err(); err != nil {
				panic(goASTWalkAbort{err: err})
			}
			if structType, ok := node.(*ast.StructType); ok {
				structs = append(structs, structType)
			}
			return true
		})
	}()
	if abortErr != nil {
		return nil, abortErr
	}
	return structs, nil
}
