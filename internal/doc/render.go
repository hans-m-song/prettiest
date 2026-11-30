package doc

import (
	"context"
	"fmt"
	"unicode/utf8"

	"prettiest/internal/width"
	"prettiest/internal/work"
)

const MaximumBytes = 128 << 20

type Options struct {
	Width, Indent, MaxBytes      int
	InitialColumn, InitialIndent int
}

type mode uint8

const (
	breakMode mode = iota
	flatMode
)

type command struct {
	doc    *Doc
	mode   mode
	indent int
	offset int
}

type renderer struct {
	ctx     context.Context
	budget  *work.Budget
	options Options
	breaks  map[*Doc]bool
	widths  map[*Doc]int
	output  []byte
}

// Render buffers the complete result. An error returns no partial output.
// Algorithms: Prettier src/document/printer/printer.js (fits, group, fill,
// line) and src/document/utilities/index.js (propagateBreaks), at
// deda65fd47c285b974e2a4397f26a33cfc1746b8. Unsupported algebra is not exposed.
func Render(ctx context.Context, root *Doc, options Options, budget *work.Budget) (string, error) {
	if ctx == nil {
		return "", fmt.Errorf("render requires a context")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if options.Width <= 0 || options.Indent < 0 || options.MaxBytes <= 0 || options.MaxBytes > MaximumBytes || options.Indent > options.MaxBytes {
		return "", fmt.Errorf("invalid render options: positive width, nonnegative indent and output limit in 1..%d required", MaximumBytes)
	}
	if options.InitialIndent < 0 || options.InitialIndent > options.MaxBytes || options.InitialColumn < options.InitialIndent || options.InitialColumn > MaximumBytes {
		return "", fmt.Errorf("invalid initial render column or indentation")
	}
	if budget == nil {
		budget = work.New(ctx)
	}
	r := renderer{ctx: ctx, budget: budget, options: options, breaks: make(map[*Doc]bool), widths: make(map[*Doc]int)}
	if err := r.prepare(root); err != nil {
		return "", err
	}
	if err := r.print(root); err != nil {
		return "", err
	}
	result := string(r.output)
	if err := r.use(0); err != nil {
		return "", err
	}
	return result, nil
}

func (r *renderer) use(count int) error {
	if err := r.ctx.Err(); err != nil {
		return err
	}
	return r.budget.Use(count)
}

// A postorder pass replaces upstream's mutable break propagation. A break in a
// nested group propagates through every ordinary ancestor group. There are no
// conditional groups in this subset to stop that propagation.
func (r *renderer) prepare(root *Doc) error {
	type frame struct {
		doc  *Doc
		exit bool
	}
	stack := []frame{{doc: root}}
	state := make(map[*Doc]uint8)
	totalText := 0
	for len(stack) > 0 {
		if err := r.use(1); err != nil {
			return err
		}
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		d := f.doc
		if d == nil {
			return fmt.Errorf("invalid nil layout document")
		}
		if f.exit {
			broken := d.shouldBreak || d.kind == hardLineKind
			if d.contents != nil {
				broken = broken || r.breaks[d.contents]
			}
			for _, p := range d.parts {
				if err := r.use(1); err != nil {
					return err
				}
				broken = broken || r.breaks[p]
			}
			r.breaks[d] = broken
			state[d] = 2
			continue
		}
		if state[d] == 2 {
			continue
		}
		if state[d] == 1 {
			return fmt.Errorf("cyclic layout document")
		}
		state[d] = 1
		stack = append(stack, frame{doc: d, exit: true})
		switch d.kind {
		case textKind:
			if len(d.text) > r.options.MaxBytes-totalText {
				return fmt.Errorf("layout text budget exceeded: limit is %d bytes", r.options.MaxBytes)
			}
			totalText += len(d.text)
			// Source-backed JSON text contains neither physical line breaks nor
			// invalid UTF-8. Those require other upstream document primitives.
			for offset := 0; offset < len(d.text); {
				character, size := utf8.DecodeRuneInString(d.text[offset:])
				if err := r.use(size); err != nil {
					return err
				}
				if character == '\r' || character == '\n' || character == utf8.RuneError && size == 1 {
					return fmt.Errorf("layout text must be valid UTF-8 without physical line breaks")
				}
				offset += size
			}
			w, err := width.Measure(r.ctx, d.text, r.budget)
			if err != nil {
				return err
			}
			r.widths[d] = w
		case concatKind, fillKind:
			if err := r.use(len(d.parts)); err != nil {
				return err
			}
			for i := len(d.parts) - 1; i >= 0; i-- {
				stack = append(stack, frame{doc: d.parts[i]})
			}
		case groupKind, indentKind:
			stack = append(stack, frame{doc: d.contents})
		case lineKind, softLineKind, hardLineKind:
		default:
			return fmt.Errorf("unsupported layout document kind %d", d.kind)
		}
	}
	return nil
}

func (r *renderer) write(text string) error {
	if len(text) > r.options.MaxBytes-len(r.output) {
		return fmt.Errorf("rendered output budget exceeded: limit is %d bytes", r.options.MaxBytes)
	}
	for len(text) > 0 {
		size := min(len(text), 4096)
		if err := r.use(size); err != nil {
			return err
		}
		r.output = append(r.output, text[:size]...)
		text = text[size:]
	}
	return nil
}

func (r *renderer) newline(indent int) error {
	for len(r.output) > 0 {
		last := r.output[len(r.output)-1]
		if last != ' ' && last != '\t' {
			break
		}
		if err := r.use(1); err != nil {
			return err
		}
		r.output = r.output[:len(r.output)-1]
	}
	if indent >= r.options.MaxBytes-len(r.output) {
		return fmt.Errorf("rendered output budget exceeded: limit is %d bytes", r.options.MaxBytes)
	}
	if err := r.write("\n"); err != nil {
		return err
	}
	// Chunking avoids allocating a separate indent-sized string and polls context.
	const spaces = "                                                                "
	for indent > 0 {
		n := min(indent, len(spaces))
		if err := r.write(spaces[:n]); err != nil {
			return err
		}
		indent -= n
	}
	return nil
}

func (r *renderer) fits(next command, rest []command, remaining int, mustBeFlat bool) (bool, error) {
	stack := []command{next}
	restIndex := len(rest)
	pendingSpace := false
	for remaining >= 0 {
		if err := r.use(1); err != nil {
			return false, err
		}
		if len(stack) == 0 {
			if restIndex == 0 {
				return true, nil
			}
			restIndex--
			stack = append(stack, rest[restIndex])
			continue
		}
		c := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		d := c.doc
		switch d.kind {
		case textKind:
			if d.text != "" {
				if pendingSpace {
					remaining--
					pendingSpace = false
				}
				remaining -= r.widths[d]
			}
		case concatKind, fillKind:
			if err := r.use(len(d.parts) - c.offset); err != nil {
				return false, err
			}
			for i := len(d.parts) - 1; i >= c.offset; i-- {
				stack = append(stack, command{doc: d.parts[i], mode: c.mode})
			}
		case indentKind:
			stack = append(stack, command{doc: d.contents, mode: c.mode})
		case groupKind:
			if mustBeFlat && r.breaks[d] {
				return false, nil
			}
			m := c.mode
			if r.breaks[d] {
				m = breakMode
			}
			stack = append(stack, command{doc: d.contents, mode: m})
		case lineKind, softLineKind, hardLineKind:
			if c.mode == breakMode || d.kind == hardLineKind {
				return true, nil
			}
			if d.kind != softLineKind {
				pendingSpace = true
			}
		default:
			return false, fmt.Errorf("unsupported layout document kind %d", d.kind)
		}
	}
	return false, nil
}

func (r *renderer) print(root *Doc) error {
	stack := []command{{doc: root, mode: breakMode, indent: r.options.InitialIndent}}
	position := r.options.InitialColumn
	shouldRemeasure := false
	for len(stack) > 0 {
		if err := r.use(1); err != nil {
			return err
		}
		c := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		d := c.doc
		switch d.kind {
		case textKind:
			if err := r.write(d.text); err != nil {
				return err
			}
			position += r.widths[d]
		case concatKind:
			if err := r.use(len(d.parts)); err != nil {
				return err
			}
			for i := len(d.parts) - 1; i >= 0; i-- {
				stack = append(stack, command{doc: d.parts[i], mode: c.mode, indent: c.indent})
			}
		case indentKind:
			if c.indent > r.options.MaxBytes-r.options.Indent {
				return fmt.Errorf("layout indentation exceeds output limit")
			}
			stack = append(stack, command{doc: d.contents, mode: c.mode, indent: c.indent + r.options.Indent})
		case groupKind:
			m := flatMode
			if r.breaks[d] {
				m = breakMode
			} else if c.mode != flatMode || shouldRemeasure {
				ok, err := r.fits(command{doc: d.contents, mode: flatMode}, stack, r.options.Width-position, false)
				if err != nil {
					return err
				}
				if !ok {
					m = breakMode
				}
			}
			if c.mode != flatMode || shouldRemeasure {
				shouldRemeasure = false
			}
			stack = append(stack, command{doc: d.contents, mode: m, indent: c.indent})
		case fillKind:
			remaining := len(d.parts) - c.offset
			if remaining == 0 {
				continue
			}
			content := command{doc: d.parts[c.offset], mode: flatMode, indent: c.indent}
			contentFits, err := r.fits(content, nil, r.options.Width-position, true)
			if err != nil {
				return err
			}
			if !contentFits {
				content.mode = breakMode
			}
			if remaining == 1 {
				stack = append(stack, content)
				continue
			}
			whitespace := command{doc: d.parts[c.offset+1], mode: content.mode, indent: c.indent}
			if remaining == 2 {
				stack = append(stack, whitespace, content)
				continue
			}
			// The temporary concat is not published or revalidated; every child
			// was measured by prepare. The fill cursor stays on the command.
			pair := &Doc{kind: concatKind, parts: d.parts[c.offset : c.offset+3]}
			bothFit, err := r.fits(command{doc: pair, mode: flatMode}, nil, r.options.Width-position, true)
			if err != nil {
				return err
			}
			if bothFit {
				content.mode = flatMode
				whitespace.mode = flatMode
			} else {
				whitespace.mode = breakMode
			}
			stack = append(stack, command{doc: d, mode: c.mode, indent: c.indent, offset: c.offset + 2}, whitespace, content)
		case lineKind, softLineKind, hardLineKind:
			if c.mode == flatMode && d.kind != hardLineKind {
				if d.kind == lineKind {
					if err := r.write(" "); err != nil {
						return err
					}
					position++
				}
				continue
			}
			if c.mode == flatMode {
				shouldRemeasure = true
			}
			if err := r.newline(c.indent); err != nil {
				return err
			}
			position = c.indent
		default:
			return fmt.Errorf("unsupported layout document kind %d", d.kind)
		}
	}
	return nil
}
