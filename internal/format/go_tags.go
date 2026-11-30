package format

import (
	"context"
	"fmt"
	"go/ast"
	"go/token"
	"strconv"
	"strings"
)

const (
	maxGoTagRewriteBytes = MaxOutputBytes
	goTagSpaceChunk      = "                                                                "
)

type goTagCandidate struct {
	tag                         *ast.BasicLit
	entryCount                  int
	fieldLine                   int
	tagEndLine                  int
	fieldOffset                 int
	tagEndOffset                int
	hasTrailingComment          bool
	trailingCommentIsSingleLine bool
	commentStartOffset          int
	commentEndOffset            int
}

type goTagColumn struct {
	width int
}

// alignGoStructTags aligns conventional printable-ASCII tags before printing.
// It reports whether any literal changed. Positions are captured before edits.
func alignGoStructTags(ctx context.Context, fset *token.FileSet, source string, structs []*ast.StructType) (bool, error) {
	candidates, err := collectGoTagCandidates(ctx, fset, source, structs)
	if err != nil {
		return false, err
	}

	var rewriteBytes int64
	for _, fields := range candidates {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		err := visitGoTagGroups(ctx, source, fields, func(group []goTagCandidate, align bool) error {
			columns, err := measureGoTagGroup(ctx, group)
			if err != nil {
				return err
			}
			for _, field := range group {
				size, changed, err := goAlignedTagSize(ctx, field.tag.Value, field.entryCount, columns, align)
				if err != nil {
					return err
				}
				if !changed {
					continue
				}
				if size > int64(maxGoTagRewriteBytes)-rewriteBytes {
					return fmt.Errorf("struct-tag rewrite budget exceeds %d MiB", maxGoTagRewriteBytes>>20)
				}
				rewriteBytes += size
			}
			return nil
		})
		if err != nil {
			return false, err
		}
	}
	if rewriteBytes == 0 {
		return false, nil
	}

	for _, fields := range candidates {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		err := visitGoTagGroups(ctx, source, fields, func(group []goTagCandidate, align bool) error {
			columns, err := measureGoTagGroup(ctx, group)
			if err != nil {
				return err
			}
			for _, field := range group {
				aligned, changed, err := buildAlignedGoTag(ctx, field.tag.Value, field.entryCount, columns, align)
				if err != nil {
					return err
				}
				if changed {
					field.tag.Value = aligned
				}
			}
			return nil
		})
		if err != nil {
			return false, err
		}
	}
	return true, nil
}

func collectGoTagCandidates(ctx context.Context, fset *token.FileSet, source string, structs []*ast.StructType) ([][]goTagCandidate, error) {
	sets := make([][]goTagCandidate, len(structs))
	for structIndex, structType := range structs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if structType == nil || structType.Fields == nil {
			continue
		}
		fields := structType.Fields.List
		candidates := make([]goTagCandidate, len(fields))
		for fieldIndex, field := range fields {
			if fieldIndex&255 == 0 {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
			}
			candidate, ok, err := goTagCandidateForField(ctx, fset, source, field)
			if err != nil {
				return nil, err
			}
			if ok {
				candidates[fieldIndex] = candidate
			}
		}
		sets[structIndex] = candidates
	}
	return sets, nil
}

func goTagCandidateForField(ctx context.Context, fset *token.FileSet, source string, field *ast.Field) (goTagCandidate, bool, error) {
	if field == nil || field.Tag == nil || field.Type == nil || len(field.Names) != 1 || field.Tag.Kind != token.STRING {
		return goTagCandidate{}, false, nil
	}

	fieldPosition := fset.PositionFor(field.Pos(), false)
	tagPosition := fset.PositionFor(field.Tag.Pos(), false)
	tagEndPosition := fset.PositionFor(field.Tag.End(), false)
	if fieldPosition.Offset < 0 || tagPosition.Offset < fieldPosition.Offset || tagEndPosition.Offset < tagPosition.Offset || tagEndPosition.Offset > len(source) {
		return goTagCandidate{}, false, nil
	}
	containsCommentOrSlash, err := hasSlash(ctx, source[fieldPosition.Offset:tagPosition.Offset])
	if err != nil {
		return goTagCandidate{}, false, err
	}
	if containsCommentOrSlash {
		return goTagCandidate{}, false, nil
	}
	if ok, err := simpleGoTagFieldType(ctx, fset, field.Type); err != nil || !ok {
		return goTagCandidate{}, false, err
	}

	entryCount, ok, err := goTagEntryCount(ctx, field.Tag.Value)
	if err != nil || !ok {
		return goTagCandidate{}, false, err
	}
	hasTrailingComment, trailingCommentIsSingleLine, commentStart, commentEnd, err := goTagTrailingComment(ctx, fset, source, field, tagEndPosition)
	if err != nil {
		return goTagCandidate{}, false, err
	}
	return goTagCandidate{
		tag:                         field.Tag,
		entryCount:                  entryCount,
		fieldLine:                   fieldPosition.Line,
		tagEndLine:                  tagEndPosition.Line,
		fieldOffset:                 fieldPosition.Offset,
		tagEndOffset:                tagEndPosition.Offset,
		hasTrailingComment:          hasTrailingComment,
		trailingCommentIsSingleLine: trailingCommentIsSingleLine,
		commentStartOffset:          commentStart,
		commentEndOffset:            commentEnd,
	}, true, nil
}

func goTagTrailingComment(ctx context.Context, fset *token.FileSet, source string, field *ast.Field, tagEnd token.Position) (bool, bool, int, int, error) {
	if field.Comment == nil {
		return false, false, 0, 0, nil
	}
	if len(field.Comment.List) != 1 {
		return true, false, 0, 0, nil
	}
	comment := field.Comment.List[0]
	start := fset.PositionFor(comment.Pos(), false)
	if start.Offset < tagEnd.Offset || start.Offset >= len(source) || start.Line != tagEnd.Line {
		return true, false, 0, 0, nil
	}
	endOffset, singleLine, ok, err := goTagCommentSourceEnd(ctx, source, start.Offset)
	if err != nil {
		return true, false, 0, 0, err
	}
	if !ok || endOffset <= start.Offset || endOffset > len(source) {
		return true, false, 0, 0, nil
	}
	return true, singleLine, start.Offset, endOffset, nil
}

func goTagCommentSourceEnd(ctx context.Context, source string, start int) (int, bool, bool, error) {
	if err := ctx.Err(); err != nil {
		return 0, false, false, err
	}
	if start < 0 || start+1 >= len(source) {
		return 0, false, false, nil
	}
	if source[start] == '/' && source[start+1] == '/' {
		for offset := start + 2; offset < len(source); offset++ {
			if offset&4095 == 0 {
				if err := ctx.Err(); err != nil {
					return 0, false, false, err
				}
			}
			if source[offset] == '\n' {
				return offset, true, true, nil
			}
		}
		return len(source), true, true, nil
	}
	if source[start] == '/' && source[start+1] == '*' {
		singleLine := true
		for offset := start + 2; offset+1 < len(source); offset++ {
			if offset&4095 == 0 {
				if err := ctx.Err(); err != nil {
					return 0, false, false, err
				}
			}
			if source[offset] == '\n' {
				singleLine = false
			}
			if source[offset] == '*' && source[offset+1] == '/' {
				return offset + 2, singleLine, true, nil
			}
		}
	}
	return 0, false, false, nil
}

func simpleGoTagFieldType(ctx context.Context, fset *token.FileSet, fieldType ast.Expr) (bool, error) {
	simple := true
	var walkErr error
	ast.Inspect(fieldType, func(node ast.Node) bool {
		if node == nil || walkErr != nil || !simple {
			return false
		}
		if err := ctx.Err(); err != nil {
			walkErr = err
			return false
		}
		if selector, ok := node.(*ast.SelectorExpr); ok {
			selectorEndLine := fset.PositionFor(selector.X.End(), false).Line
			selectedNameLine := fset.PositionFor(selector.Sel.Pos(), false).Line
			if selectedNameLine > selectorEndLine {
				simple = false
				return false
			}
		}
		if literal, ok := node.(*ast.BasicLit); ok {
			singleLine, err := singleLineGoTagTypeLiteral(ctx, literal.Value)
			if err != nil {
				walkErr = err
				return false
			}
			if !singleLine {
				simple = false
				return false
			}
		}
		switch node.(type) {
		case *ast.Ident,
			*ast.SelectorExpr,
			*ast.StarExpr,
			*ast.ArrayType,
			*ast.MapType,
			*ast.ChanType,
			*ast.IndexExpr,
			*ast.ParenExpr,
			*ast.BasicLit,
			*ast.UnaryExpr:
			return true
		default:
			simple = false
			return false
		}
	})
	return simple, walkErr
}

func singleLineGoTagTypeLiteral(ctx context.Context, value string) (bool, error) {
	for index := 0; index < len(value); index++ {
		if index&4095 == 0 {
			if err := ctx.Err(); err != nil {
				return false, err
			}
		}
		if value[index] == '\n' || value[index] == '\r' {
			return false, nil
		}
	}
	return true, nil
}

func hasSlash(ctx context.Context, value string) (bool, error) {
	for index := 0; index < len(value); index++ {
		if index&4095 == 0 {
			if err := ctx.Err(); err != nil {
				return false, err
			}
		}
		if value[index] == '/' {
			return true, nil
		}
	}
	return false, nil
}

func goTagEntryCount(ctx context.Context, literal string) (int, bool, error) {
	if err := ctx.Err(); err != nil {
		return 0, false, err
	}
	entryCount := 0
	valid, err := walkGoTagEntries(ctx, literal, true, func(_, _ string, _ int) error {
		entryCount++
		return nil
	})
	if err != nil {
		return 0, false, err
	}
	if !valid {
		return 0, false, nil
	}
	return entryCount, true, nil
}

func walkGoTagEntries(ctx context.Context, literal string, validateValues bool, visit func(key, quotedValue string, gap int) error) (bool, error) {
	if len(literal) < 3 || literal[0] != '`' || literal[len(literal)-1] != '`' {
		return false, nil
	}
	for index := 1; index < len(literal)-1; index++ {
		if index&4095 == 0 {
			if err := ctx.Err(); err != nil {
				return false, err
			}
		}
		if literal[index] < 0x20 || literal[index] > 0x7e {
			return false, nil
		}
	}

	body := literal[1 : len(literal)-1]
	index := 0
	for index < len(body) && body[index] == ' ' {
		if index&4095 == 0 {
			if err := ctx.Err(); err != nil {
				return false, err
			}
		}
		index++
	}
	if index == len(body) {
		return false, nil
	}
	for index < len(body) {
		if index&4095 == 0 {
			if err := ctx.Err(); err != nil {
				return false, err
			}
		}
		keyStart := index
		for index < len(body) && isGoTagKeyChar(body[index]) {
			index++
		}
		if index == keyStart {
			return false, nil
		}
		key := body[keyStart:index]
		if index >= len(body) || body[index] != ':' {
			return false, nil
		}
		index++
		if index >= len(body) || body[index] != '"' {
			return false, nil
		}
		valueStart := index
		index++
		closed := false
		for index < len(body) {
			if index&4095 == 0 {
				if err := ctx.Err(); err != nil {
					return false, err
				}
			}
			switch body[index] {
			case '\\':
				index++
				if index >= len(body) {
					return false, nil
				}
				index++
			case '"':
				index++
				closed = true
			default:
				index++
			}
			if closed {
				break
			}
		}
		if !closed {
			return false, nil
		}
		quotedValue := body[valueStart:index]
		if validateValues {
			if err := ctx.Err(); err != nil {
				return false, err
			}
			if _, err := strconv.Unquote(quotedValue); err != nil {
				return false, nil
			}
			if err := ctx.Err(); err != nil {
				return false, err
			}
		}

		gap := 0
		if index < len(body) && body[index] == ' ' {
			for index < len(body) && body[index] == ' ' {
				gap++
				index++
			}
		}
		if err := visit(key, quotedValue, gap); err != nil {
			return false, err
		}
	}
	return index > 0, nil
}

func isGoTagKeyChar(character byte) bool {
	return character >= 0x21 && character <= 0x7e && character != ':' && character != '"'
}

func visitGoTagGroups(ctx context.Context, source string, fields []goTagCandidate, visit func([]goTagCandidate, bool) error) error {
	for start := 0; start < len(fields); {
		if err := ctx.Err(); err != nil {
			return err
		}
		if fields[start].tag == nil {
			start++
			continue
		}

		end := start + 1
		for end < len(fields) {
			if err := ctx.Err(); err != nil {
				return err
			}
			previous, current := fields[end-1], fields[end]
			if current.tag == nil {
				break
			}
			adjacent, err := adjacentGoTagFields(ctx, source, previous, current)
			if err != nil {
				return err
			}
			if !adjacent {
				break
			}
			end++
		}
		if err := visit(fields[start:end], end-start > 1); err != nil {
			return err
		}
		start = end
	}
	return nil
}

func adjacentGoTagFields(ctx context.Context, source string, previous, current goTagCandidate) (bool, error) {
	lineGap := current.fieldLine - previous.tagEndLine
	if lineGap < 0 || lineGap > 1 || previous.tagEndOffset > current.fieldOffset {
		return false, nil
	}
	if previous.hasTrailingComment {
		if !previous.trailingCommentIsSingleLine || previous.commentStartOffset < previous.tagEndOffset || previous.commentEndOffset > current.fieldOffset {
			return false, nil
		}
		beforeComment, err := goTagGapIsWhitespace(ctx, source, previous.tagEndOffset, previous.commentStartOffset, true)
		if err != nil || !beforeComment {
			return false, err
		}
		afterComment, err := goTagGapIsWhitespace(ctx, source, previous.commentEndOffset, current.fieldOffset, true)
		if err != nil || !afterComment {
			return false, err
		}
		return true, nil
	}
	return goTagGapIsWhitespace(ctx, source, previous.tagEndOffset, current.fieldOffset, true)
}

func goTagGapIsWhitespace(ctx context.Context, source string, start, end int, allowSemicolon bool) (bool, error) {
	if start < 0 || end < start || end > len(source) {
		return false, nil
	}
	semicolon := false
	for offset := start; offset < end; offset++ {
		if offset&4095 == 0 {
			if err := ctx.Err(); err != nil {
				return false, err
			}
		}
		switch source[offset] {
		case ' ', '\t', '\r', '\n':
		case ';':
			if !allowSemicolon || semicolon {
				return false, nil
			}
			semicolon = true
		default:
			return false, nil
		}
	}
	return true, nil
}

func measureGoTagGroup(ctx context.Context, group []goTagCandidate) ([]goTagColumn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	entryCount := 0
	for _, field := range group {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if field.entryCount > entryCount {
			entryCount = field.entryCount
		}
	}
	columns := make([]goTagColumn, entryCount)
	for _, field := range group {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		entryIndex := 0
		valid, err := walkGoTagEntries(ctx, field.tag.Value, false, func(key, value string, _ int) error {
			if entryIndex >= len(columns) {
				return fmt.Errorf("entry count changed during Go struct-tag alignment")
			}
			column := &columns[entryIndex]
			width := len(key) + 1 + len(value)
			if width > column.width {
				column.width = width
			}
			entryIndex++
			return nil
		})
		if err != nil {
			return nil, err
		}
		if !valid || entryIndex != field.entryCount {
			return nil, fmt.Errorf("raw Go struct tag changed during alignment")
		}
	}
	return columns, nil
}

func goAlignedTagSize(ctx context.Context, literal string, entryCount int, columns []goTagColumn, align bool) (int64, bool, error) {
	size := int64(2)
	entryIndex := 0
	// Rebuilding omits separator spaces before the first entry, not spaces
	// inside its quoted value. Whitespace-only tags remain ineligible.
	changed := len(literal) > 2 && literal[1] == ' '
	valid, err := walkGoTagEntries(ctx, literal, false, func(key, value string, gap int) error {
		if entryIndex >= len(columns) {
			return fmt.Errorf("entry count changed during Go struct-tag alignment")
		}
		entryWidth := len(key) + 1 + len(value)
		size += int64(entryWidth)
		if entryIndex < entryCount-1 && align {
			expectedGap := 1 + columns[entryIndex].width - entryWidth
			if expectedGap < 1 {
				return fmt.Errorf("invalid Go struct-tag alignment width")
			}
			if gap != expectedGap {
				changed = true
			}
			size += int64(expectedGap)
		} else if entryIndex < entryCount-1 {
			size += int64(gap)
		} else if gap > 0 {
			changed = true
		}
		entryIndex++
		return nil
	})
	if err != nil {
		return 0, false, err
	}
	if !valid || entryIndex != entryCount {
		return 0, false, fmt.Errorf("raw Go struct tag changed during alignment")
	}
	return size, changed, nil
}

func buildAlignedGoTag(ctx context.Context, literal string, entryCount int, columns []goTagColumn, align bool) (string, bool, error) {
	size, changed, err := goAlignedTagSize(ctx, literal, entryCount, columns, align)
	if err != nil || !changed {
		return "", changed, err
	}
	if size > int64(maxGoTagRewriteBytes) {
		return "", false, fmt.Errorf("rewritten Go struct-tag data exceeds %d MiB", maxGoTagRewriteBytes>>20)
	}
	if err := ctx.Err(); err != nil {
		return "", false, err
	}

	var aligned strings.Builder
	aligned.Grow(int(size))
	aligned.WriteByte('`')
	entryIndex := 0
	valid, err := walkGoTagEntries(ctx, literal, false, func(key, value string, gap int) error {
		if err := writeGoTagText(ctx, &aligned, key); err != nil {
			return err
		}
		aligned.WriteByte(':')
		if err := writeGoTagText(ctx, &aligned, value); err != nil {
			return err
		}
		if entryIndex < entryCount-1 {
			if align {
				gap = 1 + columns[entryIndex].width - (len(key) + 1 + len(value))
				if gap < 1 {
					return fmt.Errorf("invalid Go struct-tag alignment width")
				}
			}
			if err := writeGoTagSpaces(ctx, &aligned, gap); err != nil {
				return err
			}
		}
		entryIndex++
		return nil
	})
	if err != nil {
		return "", false, err
	}
	if !valid || entryIndex != entryCount {
		return "", false, fmt.Errorf("raw Go struct tag changed during rewrite")
	}
	aligned.WriteByte('`')
	if int64(aligned.Len()) != size {
		return "", false, fmt.Errorf("aligned Go struct-tag size changed during rewrite")
	}
	return aligned.String(), true, nil
}

func writeGoTagText(ctx context.Context, builder *strings.Builder, value string) error {
	for offset := 0; offset < len(value); {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := min(offset+4096, len(value))
		builder.WriteString(value[offset:end])
		offset = end
	}
	return nil
}

func writeGoTagSpaces(ctx context.Context, builder *strings.Builder, count int) error {
	for count > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		chunkLength := min(count, len(goTagSpaceChunk))
		builder.WriteString(goTagSpaceChunk[:chunkLength])
		count -= chunkLength
	}
	return nil
}
