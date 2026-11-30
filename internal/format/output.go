package format

import (
	"bytes"
	"context"
	"fmt"
	"sort"

	"prettiest/internal/parse"
	"prettiest/internal/syntax"
)

type formatOutputWriter struct {
	ctx    context.Context
	buffer bytes.Buffer
}

func (writer *formatOutputWriter) Write(data []byte) (int, error) {
	if err := writer.ctx.Err(); err != nil {
		return 0, err
	}
	if len(data) > MaxOutputBytes-writer.buffer.Len() {
		return 0, fmt.Errorf("formatted output exceeds %d MiB limit", MaxOutputBytes>>20)
	}
	return writer.buffer.Write(data)
}

type diagnosticEndpoint struct {
	offset     int
	diagnostic int
	isEnd      bool
}

func physicalDiagnosticPoints(ctx context.Context, source string, diagnostics []parse.Diagnostic) error {
	endpoints := make([]diagnosticEndpoint, 0, len(diagnostics)*2)
	for index := range diagnostics {
		endpoints = append(endpoints,
			diagnosticEndpoint{offset: diagnostics[index].StartByte, diagnostic: index},
			diagnosticEndpoint{offset: diagnostics[index].EndByte, diagnostic: index, isEnd: true},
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
