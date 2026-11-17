package format

import (
	"context"
	"errors"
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

var errGoDuplicateTagKey = errors.New("duplicate Go struct-tag key")

type goTagCandidate struct {
	tag                         *ast.BasicLit
	keySignature                string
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
	keyLength      int
	maxValueLength int
}

// alignGoStructTags aligns conventional printable-ASCII tags before printing.
// Candidate positions are cached before any BasicLit.Value is changed.
func alignGoStructTags(ctx context.Context, fset *token.FileSet, source string, structs []*ast.StructType) error {
	candidates, err := collectGoTagCandidates(ctx, fset, source, structs)
	if err != nil {
		return err
	}

	var rewriteBytes int64
	for _, fields := range candidates {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := visitGoTagGroups(ctx, source, fields, func(group []goTagCandidate) error {
			columns, err := measureGoTagGroup(ctx, group)
			if err != nil {
				return err
			}
			for _, field := range group {
				size, changed, err := goAlignedTagSize(ctx, field.tag.Value, columns)
				if err != nil {
					return err
				}
				if !changed {
					continue
				}
				if size > int64(maxGoTagRewriteBytes)-rewriteBytes {
					return fmt.Errorf("Go struct-tag rewrites exceed %d MiB byte limit", maxGoTagRewriteBytes>>20)
				}
				rewriteBytes += size
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	if rewriteBytes == 0 {
		return nil
	}

	for _, fields := range candidates {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := visitGoTagGroups(ctx, source, fields, func(group []goTagCandidate) error {
			columns, err := measureGoTagGroup(ctx, group)
			if err != nil {
				return err
			}
			for _, field := range group {
				aligned, changed, err := buildAlignedGoTag(ctx, field.tag.Value, columns)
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
			return err
		}
	}
	return nil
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

	signature, entryCount, ok, err := goTagSignature(ctx, field.Tag.Value)
	if err != nil || !ok {
		return goTagCandidate{}, false, err
	}
	hasTrailingComment, trailingCommentIsSingleLine, commentStart, commentEnd, err := goTagTrailingComment(ctx, fset, source, field, tagEndPosition)
	if err != nil {
		return goTagCandidate{}, false, err
	}
	return goTagCandidate{
		tag:                         field.Tag,
		keySignature:                signature,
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

func goTagSignature(ctx context.Context, literal string) (string, int, bool, error) {
	if err := ctx.Err(); err != nil {
		return "", 0, false, err
	}
	var signature strings.Builder
	signature.Grow(len(literal))
	seen := make(map[string]struct{})
	entryCount := 0
	valid, err := walkGoTagEntries(ctx, literal, true, func(key, _ string, _ int) error {
		if _, exists := seen[key]; exists {
			return errGoDuplicateTagKey
		}
		seen[key] = struct{}{}
		if err := writeGoTagText(ctx, &signature, key); err != nil {
			return err
		}
		signature.WriteByte('\x00')
		entryCount++
		return nil
	})
	if errors.Is(err, errGoDuplicateTagKey) {
		return "", 0, false, nil
	}
	if err != nil {
		return "", 0, false, err
	}
	if !valid {
		return "", 0, false, nil
	}
	return signature.String(), entryCount, true, nil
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
			if index == len(body) {
				return false, nil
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

func visitGoTagGroups(ctx context.Context, source string, fields []goTagCandidate, visit func([]goTagCandidate) error) error {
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
			if current.tag == nil || previous.keySignature != current.keySignature {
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
		if end-start >= 2 {
			if err := visit(fields[start:end]); err != nil {
				return err
			}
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
	entryCount := group[0].entryCount
	columns := make([]goTagColumn, entryCount)
	for rowIndex, field := range group {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		entryIndex := 0
		valid, err := walkGoTagEntries(ctx, field.tag.Value, false, func(key, value string, _ int) error {
			if entryIndex >= len(columns) {
				return fmt.Errorf("Go struct-tag entry count changed during alignment")
			}
			column := &columns[entryIndex]
			if rowIndex == 0 {
				column.keyLength = len(key)
			} else if len(key) != column.keyLength {
				return fmt.Errorf("Go struct-tag key signature changed during alignment")
			}
			if len(value) > column.maxValueLength {
				column.maxValueLength = len(value)
			}
			entryIndex++
			return nil
		})
		if err != nil {
			return nil, err
		}
		if !valid || entryIndex != len(columns) {
			return nil, fmt.Errorf("Go struct tag changed during alignment")
		}
	}
	return columns, nil
}

func goAlignedTagSize(ctx context.Context, literal string, columns []goTagColumn) (int64, bool, error) {
	size := int64(2)
	entryIndex := 0
	changed := false
	valid, err := walkGoTagEntries(ctx, literal, false, func(key, value string, gap int) error {
		if entryIndex >= len(columns) || len(key) != columns[entryIndex].keyLength {
			return fmt.Errorf("Go struct-tag key signature changed during alignment")
		}
		size += int64(len(key) + 1 + len(value))
		if entryIndex < len(columns)-1 {
			expectedGap := 1 + columns[entryIndex].maxValueLength - len(value)
			if expectedGap < 1 {
				return fmt.Errorf("invalid Go struct-tag alignment width")
			}
			if gap != expectedGap {
				changed = true
			}
			size += int64(expectedGap)
		} else if gap != 0 {
			return fmt.Errorf("unexpected trailing Go struct-tag whitespace")
		}
		entryIndex++
		return nil
	})
	if err != nil {
		return 0, false, err
	}
	if !valid || entryIndex != len(columns) {
		return 0, false, fmt.Errorf("Go struct tag changed during alignment")
	}
	return size, changed, nil
}

func buildAlignedGoTag(ctx context.Context, literal string, columns []goTagColumn) (string, bool, error) {
	size, changed, err := goAlignedTagSize(ctx, literal, columns)
	if err != nil || !changed {
		return "", changed, err
	}
	if size > int64(maxGoTagRewriteBytes) {
		return "", false, fmt.Errorf("Go struct-tag rewrite exceeds %d MiB byte limit", maxGoTagRewriteBytes>>20)
	}
	if err := ctx.Err(); err != nil {
		return "", false, err
	}

	var aligned strings.Builder
	aligned.Grow(int(size))
	aligned.WriteByte('`')
	entryIndex := 0
	previousValueLength := 0
	valid, err := walkGoTagEntries(ctx, literal, false, func(key, value string, _ int) error {
		if entryIndex > 0 {
			gap := 1 + columns[entryIndex-1].maxValueLength - previousValueLength
			if err := writeGoTagSpaces(ctx, &aligned, gap); err != nil {
				return err
			}
		}
		if err := writeGoTagText(ctx, &aligned, key); err != nil {
			return err
		}
		aligned.WriteByte(':')
		if err := writeGoTagText(ctx, &aligned, value); err != nil {
			return err
		}
		previousValueLength = len(value)
		entryIndex++
		return nil
	})
	if err != nil {
		return "", false, err
	}
	if !valid || entryIndex != len(columns) {
		return "", false, fmt.Errorf("Go struct tag changed during rewrite")
	}
	aligned.WriteByte('`')
	if int64(aligned.Len()) != size {
		return "", false, fmt.Errorf("Go struct-tag alignment size changed during rewrite")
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
