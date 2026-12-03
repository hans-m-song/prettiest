package lsp

import "strings"

// Follow the same heading resolution as F12. Keep the preview on the target
// heading, including Setext headings whose underline is on a separate line.
func (r *navigationWork) markdownHeadingHover(b *documentBindings) (any, error) {
	origin, target, ok := b.lookup(r.offset)
	if !ok || origin == target {
		return nil, nil
	}
	title := strings.TrimSpace(r.snapshot.Text()[target.Start:target.End])
	where, err := bufferNavigationRange(r.ctx, r.snapshot, origin)
	if err != nil {
		return nil, err
	}
	return map[string]any{"range": where, "contents": completionMarkup{Kind: "plaintext", Value: boundedHoverPreview(title)}}, nil
}
