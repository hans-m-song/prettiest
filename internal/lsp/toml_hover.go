package lsp

import (
	"github.com/pelletier/go-toml/v2/unstable"
	"strings"
)

// Preserve quoted key components when showing a qualified TOML path, so
// a literal key containing a dot remains distinguishable from a dotted key.
func (r *navigationWork) tomlHover() (any, error) {
	src := r.snapshot.Text()
	var parser unstable.Parser
	parser.Reset([]byte(src))
	section := ""
	for parser.NextExpression() {
		if err := r.ctx.Err(); err != nil {
			return nil, err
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
		if span.Start > r.offset {
			break
		}
		path := src[span.Start:span.End]
		kind := expr.Kind
		if kind == unstable.KeyValue {
			kind = expr.Value().Kind
			if section != "" {
				path = section + "." + path
			}
		} else {
			section = path
		}
		if r.offset < span.End {
			where, err := bufferNavigationRange(r.ctx, r.snapshot, span)
			if err != nil {
				return nil, err
			}
			label := strings.ToLower(kind.String())
			switch kind {
			case unstable.InlineTable:
				label = "inline table"
			case unstable.ArrayTable:
				label = "array of tables"
			case unstable.LocalDate:
				label = "local date"
			case unstable.LocalTime:
				label = "local time"
			case unstable.LocalDateTime:
				label = "local date-time"
			case unstable.DateTime:
				label = "offset date-time"
			}
			return map[string]any{"range": where, "contents": completionMarkup{Kind: "plaintext", Value: path + " (" + label + ")"}}, nil
		}
	}
	return nil, r.ctx.Err()
}
