package format

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/ast"
	gofmt "go/format"
	"go/parser"
	"go/scanner"
	"go/token"
	"sort"
	"unicode/utf8"

	"prettiest/internal/parse"
	"prettiest/internal/syntax"
)

const (
	maxGoSourceBytes = 8 << 20
	maxGoASTNodes    = 250_000
	maxGoASTDepth    = 256
	maxGoDiagnostics = 256
)

func formatGo(ctx context.Context, source string) (*Result, error) {
	if ctx == nil {
		return nil, fmt.Errorf("Go formatter requires a context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > maxGoSourceBytes {
		return nil, fmt.Errorf("Go input exceeds 8 MiB source limit")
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
		return nil, fmt.Errorf("Go parser returned no file and no error")
	}
	structs, err := inspectGoAST(ctx, file)
	if err != nil {
		return nil, fmt.Errorf("inspect Go syntax tree: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := alignGoStructTags(ctx, fset, source, structs); err != nil {
		return nil, fmt.Errorf("align Go struct tags: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ast.SortImports(fset, file)
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	writer := &goOutputWriter{ctx: ctx}
	if err := gofmt.Node(writer, fset, file); err != nil {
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
			if err := goPhysicalPoints(ctx, source, diagnostics); err != nil {
				return nil, err
			}
			return diagnostics, nil
		}
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	diagnostics := []parse.Diagnostic{{Code: "go-syntax", Message: parseErr.Error()}}
	if err := goPhysicalPoints(ctx, source, diagnostics); err != nil {
		return nil, err
	}
	return diagnostics, nil
}

type goDiagnosticEndpoint struct {
	offset     int
	diagnostic int
	isEnd      bool
}

func goPhysicalPoints(ctx context.Context, source string, diagnostics []parse.Diagnostic) error {
	endpoints := make([]goDiagnosticEndpoint, 0, len(diagnostics)*2)
	for index := range diagnostics {
		endpoints = append(endpoints,
			goDiagnosticEndpoint{offset: diagnostics[index].StartByte, diagnostic: index},
			goDiagnosticEndpoint{offset: diagnostics[index].EndByte, diagnostic: index, isEnd: true},
		)
	}
	sort.SliceStable(endpoints, func(left, right int) bool {
		return endpoints[left].offset < endpoints[right].offset
	})

	row, column, scanned := 0, 0, 0
	for _, endpoint := range endpoints {
		if err := ctx.Err(); err != nil {
			return err
		}
		for scanned < endpoint.offset {
			if scanned&4095 == 0 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			if source[scanned] == '\n' {
				row++
				column = 0
			} else {
				column++
			}
			scanned++
		}
		point := syntax.Point{Row: row, Column: column}
		if endpoint.isEnd {
			diagnostics[endpoint.diagnostic].EndPoint = point
		} else {
			diagnostics[endpoint.diagnostic].StartPoint = point
		}
	}
	return nil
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
				panic(goASTWalkAbort{err: fmt.Errorf("Go syntax tree exceeds %d AST nodes", maxGoASTNodes)})
			}
			depth++
			if depth > maxGoASTDepth {
				panic(goASTWalkAbort{err: fmt.Errorf("Go syntax tree exceeds depth %d", maxGoASTDepth)})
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

type goOutputWriter struct {
	ctx    context.Context
	buffer bytes.Buffer
}

func (writer *goOutputWriter) Write(data []byte) (int, error) {
	if err := writer.ctx.Err(); err != nil {
		return 0, err
	}
	if len(data) > MaxOutputBytes-writer.buffer.Len() {
		return 0, fmt.Errorf("formatted output exceeds %d MiB limit", MaxOutputBytes>>20)
	}
	return writer.buffer.Write(data)
}
