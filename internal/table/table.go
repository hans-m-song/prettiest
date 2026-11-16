// Package table defines the generated, built-in language representation.
// It is an internal Go format, not Tree-sitter's generated C ABI.
package table

const FormatVersion = 2

// AliasFormatVersion adds production-edge aliases without changing v2 tables.
const AliasFormatVersion = 3

type Language struct {
	Version        int
	Name           string
	GrammarSHA256  string
	Start          int // Start symbol; the initial parser state is always zero.
	Symbols        []Symbol
	Productions    []Production
	States         []State
	Lexer          []DFAState
	Extras         []int
	RecoveryTokens []int // Error-mode lexical eligibility; separate from state zero.
}

type Symbol struct {
	Name      string
	Terminal  bool
	Named     bool
	Hidden    bool
	Supertype bool
	Immediate bool
}

// A field belongs to a production edge, not the reusable child node.
type Production struct {
	Head       int
	Body       []int
	Fields     []string
	Precedence int
	Aliases    []Alias // Optional, aligned with Body; the zero value means no alias.
}

type Alias struct {
	Name  string
	Named bool
}

type ActionKind string

const (
	Shift  ActionKind = "shift"
	Reduce ActionKind = "reduce"
	Accept ActionKind = "accept"
)

type Action struct {
	Symbol int
	Kind   ActionKind
	Value  int // Target state for shift; production index for reduce.
}

type Goto struct {
	Symbol int
	State  int
}

type State struct {
	Actions []Action
	Gotos   []Goto
}

type DFAState struct {
	Accept      []LexAccept
	Transitions []Transition
	Live        []int // Tokens reachable from this state, for contextual pruning.
}

type LexAccept struct {
	Symbol     int
	Precedence int
	Literal    bool
	Order      int
}

type Transition struct {
	Lo    rune
	Hi    rune
	State int
}
