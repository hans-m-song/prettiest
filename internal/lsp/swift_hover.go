package lsp

import (
	"strings"

	"github.com/odvcencio/gotreesitter/grammars/swift"
)

// Show the source declaration and its adjacent Swift documentation comments.
func (r *navigationWork) swiftHover(b *documentBindings) (any, error) {
	origin, target, ok := b.lookup(r.offset)
	if !ok {
		return nil, nil
	}
	src := r.snapshot.Text()
	g := swift.Language()
	tree, err := documentSyntaxTree(r.ctx, src, g)
	if err != nil {
		return nil, err
	}
	defer tree.Release()
	n := tree.RootNode().NamedDescendantForByteRange(uint32(target.Start), uint32(target.End))
	if n == nil {
		return nil, nil
	}
	value := src[target.Start:target.End]
	for depth := 0; depth < 5 && n != nil; depth++ {
		switch n.Type(g) {
		case "simple_identifier", "type_identifier", "pattern":
			n = n.Parent()
			continue
		case "function_declaration", "class_declaration", "protocol_declaration", "typealias_declaration", "property_declaration", "parameter", "type_parameter":
			end := n.EndByte()
			if body := n.ChildByFieldName("body", g); body != nil {
				end = body.StartByte()
			}
			value = boundedHoverPreview(strings.TrimSpace(src[n.StartByte():end]))
			if n.Type(g) != "parameter" && n.Type(g) != "type_parameter" {
				start := int(n.StartByte())
				line := strings.LastIndexByte(src[:start], '\n') + 1
				if strings.TrimSpace(src[line:start]) == "" {
					var lines []string
					size := 0
					for line > 0 && size < 4096 {
						previous := strings.LastIndexByte(src[:line-1], '\n') + 1
						comment := strings.TrimSpace(src[previous : line-1])
						if !strings.HasPrefix(comment, "///") {
							break
						}
						text := strings.TrimSpace(comment[3:])
						lines = append(lines, boundedHoverPreview(text))
						size += len(text) + 1
						line = previous
					}
					for i, j := 0, len(lines)-1; i < j; i, j = i+1, j-1 {
						lines[i], lines[j] = lines[j], lines[i]
					}
					if len(lines) > 0 {
						value += "\n\n" + boundedHoverPreview(strings.Join(lines, "\n"))
					}
				}
			}
		}
		break
	}
	where, err := bufferNavigationRange(r.ctx, r.snapshot, origin)
	if err != nil {
		return nil, err
	}
	return map[string]any{"range": where, "contents": completionMarkup{Kind: "plaintext", Value: value}}, r.ctx.Err()
}
