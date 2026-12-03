package lsp

// Color the identity token of parsed anchors, local IDs, custom properties and
// schema pointers. Source order is guaranteed by the immutable binding index.
func (r *navigationWork) bindingTokens(b *documentBindings) (any, error) {
	kind := 10 // label
	switch r.snapshot.LanguageID() {
	case "yaml", "ansible":
		kind = 8 // variable
	case "toml":
		kind = 1 // table namespace
	case "css":
		kind = 9 // property
	case "json":
		kind = 2 // type
	}
	data := make([]int, 0, min(len(b.entries), 4096)*5)
	mapping := outlineMapping{ctx: r.ctx, snapshot: r.snapshot, label: "semantic tokens"}
	source := r.snapshot.Text()
	lastLine, lastChar := 0, 0
	for i, row := range b.entries {
		if i%256 == 0 {
			if err := r.ctx.Err(); err != nil {
				return nil, err
			}
		}
		if r.snapshot.LanguageID() == "markdown" && row.targetStart == row.originStart {
			continue
		} // Preserve heading styling.
		start, end := int(row.originStart), int(row.originEnd)
		switch r.snapshot.LanguageID() {
		case "swift", "python", "javascript", "javascriptreact", "typescript":
			kind = b.tokenClassAt(row.targetStart)
		}
		if r.snapshot.LanguageID() == "json" {
			// Object punctuation marking an array-item schema is not a name.
			if end-start <= 2 || source[start] != '"' || source[end-1] != '"' {
				continue
			}
			start++
			end--
		}
		where, err := mapping.convertRange(outlineSpan{start, end})
		if err != nil {
			return nil, err
		}
		if where.Start.Line != where.End.Line {
			continue
		}
		line, char := where.Start.Line-lastLine, where.Start.Character
		if line == 0 {
			char -= lastChar
		}
		mod := 0
		if row.originStart == row.targetStart && row.originEnd == row.targetEnd {
			mod = 1
		}
		data = append(data, line, char, where.End.Character-where.Start.Character, kind, mod)
		lastLine, lastChar = where.Start.Line, where.Start.Character
	}
	return map[string]any{"data": data}, r.ctx.Err()
}
