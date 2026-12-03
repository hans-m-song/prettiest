package lsp

import (
	"context"
	"fmt"
	"strings"

	"github.com/pelletier/go-toml/v2/unstable"
)

// TOML sections are reported in source order. Repeated array-table headers are
// distinct outlines, so their children always refer to the correct instance.
func tomlOutline(ctx context.Context, source string) ([]outlineSymbol, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > maxOutlineSourceBytes {
		return nil, fmt.Errorf("TOML outline source exceeds 4 MiB")
	}
	var parser unstable.Parser
	parser.Reset([]byte(source))
	var symbols []outlineSymbol
	section := -1
	for count := 0; parser.NextExpression(); count++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if count >= 16384 {
			return nil, fmt.Errorf("TOML outline exceeds 16384 entries")
		}
		expr := parser.Expression()
		if expr.Kind != unstable.KeyValue && expr.Kind != unstable.Table && expr.Kind != unstable.ArrayTable {
			continue
		}
		keys := expr.Key()
		if !keys.Next() {
			continue
		}
		span := outlineSpan{Start: int(keys.Node().Raw.Offset)}
		key := keys.Node()
		for keys.Next() {
			key = keys.Node()
		}
		span.End = int(key.Raw.Offset + key.Raw.Length)
		symbol := outlineSymbol{Name: source[span.Start:span.End], Selection: span}
		if expr.Kind == unstable.KeyValue {
			symbol.Kind = tomlValueKind(expr.Value().Kind)
			symbol.Range = outlineSpan{int(expr.Raw.Offset), int(expr.Raw.Offset + expr.Raw.Length)}
			if section < 0 {
				symbols = append(symbols, symbol)
			} else {
				symbols[section].Children = append(symbols[section].Children, symbol)
				symbols[section].Range.End = symbol.Range.End
			}
			continue
		}
		start := strings.LastIndexByte(source[:span.Start], '\n') + 1
		end := span.End
		for end < len(source) && (source[end] == ' ' || source[end] == '\t' || source[end] == ']') {
			end++
		}
		symbol.Range = outlineSpan{start, end}
		symbol.Kind = 19
		if expr.Kind == unstable.ArrayTable {
			symbol.Kind = 18
		}
		section = len(symbols)
		symbols = append(symbols, symbol)
	}
	// Complete expressions remain navigable when the next expression is unfinished.
	return symbols, ctx.Err()
}

func tomlValueKind(kind unstable.Kind) int {
	switch kind {
	case unstable.Array:
		return 18
	case unstable.InlineTable:
		return 19
	case unstable.Bool:
		return 17
	case unstable.Integer, unstable.Float:
		return 16
	default:
		return 15
	}
}
