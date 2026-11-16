// Package doc implements the JSON subset of Prettier's document algebra.
// See third_party/width/README.md for source pins and translation details.
package doc

type kind uint8

const (
	textKind kind = iota + 1
	concatKind
	groupKind
	indentKind
	fillKind
	lineKind
	softLineKind
	hardLineKind
)

// Doc is immutable. Constructors retain strings and copy child slices; rendering
// stores measurements, group decisions and fill cursors outside the document.
type Doc struct {
	kind        kind
	text        string
	parts       []*Doc
	contents    *Doc
	shouldBreak bool
}

func Text(text string) *Doc     { return &Doc{kind: textKind, text: text} }
func Concat(parts ...*Doc) *Doc { return &Doc{kind: concatKind, parts: append([]*Doc(nil), parts...)} }
func Group(contents *Doc, shouldBreak bool) *Doc {
	return &Doc{kind: groupKind, contents: contents, shouldBreak: shouldBreak}
}
func Indent(contents *Doc) *Doc { return &Doc{kind: indentKind, contents: contents} }

// Fill takes alternating content and whitespace documents, as in upstream fill.
func Fill(parts ...*Doc) *Doc { return &Doc{kind: fillKind, parts: append([]*Doc(nil), parts...)} }
func Line() *Doc              { return &Doc{kind: lineKind} }
func SoftLine() *Doc          { return &Doc{kind: softLineKind} }

// HardLine includes upstream hardline's breakParent effect on ancestor groups.
func HardLine() *Doc { return &Doc{kind: hardLineKind} }
