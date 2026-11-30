package format

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"

	"prettiest/internal/parse"
)

// Validate table redefinitions and duplicate keys before editing any bytes.
// The expression parser then supplies original key spans, including quoted
// and dotted keys, without serializing values through a Go representation.
func formatTOML(ctx context.Context, source string) (*Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	raw := []byte(source)
	var tables map[string]any
	if err := toml.Unmarshal(raw, &tables); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		d := parse.Diagnostic{Code: "toml-syntax", Message: err.Error()}
		var invalid *toml.DecodeError
		if errors.As(err, &invalid) {
			line, col := invalid.Position()
			offset := 0
			for ; line > 1; line-- {
				next := strings.IndexByte(source[offset:], '\n')
				if next < 0 {
					break
				}
				offset += next + 1
			}
			d.StartByte = min(len(source), offset+max(0, col-1))
			d.EndByte = d.StartByte
		}
		ds := []parse.Diagnostic{d}
		if err := physicalDiagnosticPoints(ctx, source, ds); err != nil {
			return nil, err
		}
		return &Result{Text: source, Diagnostics: ds}, nil
	}

	var parser unstable.Parser
	parser.Reset(raw)
	var out strings.Builder
	cursor := 0
	for parser.NextExpression() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		expr := parser.Expression()
		if expr.Kind != unstable.KeyValue {
			continue
		}
		keys := expr.Key()
		var end int
		for keys.Next() {
			span := keys.Node().Raw
			end = int(span.Offset + span.Length)
		}
		pos := end
		for pos < len(source) && (source[pos] == ' ' || source[pos] == '\t') {
			pos++
		}
		if pos >= len(source) || source[pos] != '=' {
			return nil, fmt.Errorf("invalid TOML assignment span")
		}
		pos++
		for pos < len(source) && (source[pos] == ' ' || source[pos] == '\t') {
			pos++
		}
		if source[end:pos] == " = " {
			continue
		}
		out.WriteString(source[cursor:end])
		out.WriteString(" = ")
		cursor = pos
	}
	if err := parser.Error(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if cursor == 0 {
		return &Result{Text: source}, nil
	}
	out.WriteString(source[cursor:])
	return &Result{Text: out.String(), Changed: true}, nil
}
