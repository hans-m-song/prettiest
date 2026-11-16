package main

import (
	"fmt"
	"strings"

	"prettiest/internal/table"
)

// Keep the v2 field order and Go literal spelling stable when optional table
// metadata is added. In particular, nil aliases must not alter existing output.
func languageLiteral(language *table.Language) string {
	var out strings.Builder
	fmt.Fprintf(&out, "&table.Language{Version:%#v, Name:%#v, GrammarSHA256:%#v, Start:%#v, Symbols:%#v, Productions:",
		language.Version, language.Name, language.GrammarSHA256, language.Start, language.Symbols)
	if language.Productions == nil {
		out.WriteString("[]table.Production(nil)")
	} else {
		out.WriteString("[]table.Production{")
		for i, production := range language.Productions {
			if i != 0 {
				out.WriteByte(',')
			}
			fmt.Fprintf(&out, "table.Production{Head:%#v, Body:%#v, Fields:%#v, Precedence:%#v",
				production.Head, production.Body, production.Fields, production.Precedence)
			if len(production.Aliases) != 0 {
				fmt.Fprintf(&out, ", Aliases:%#v", production.Aliases)
			}
			out.WriteByte('}')
		}
		out.WriteByte('}')
	}
	fmt.Fprintf(&out, ", States:%#v, Lexer:%#v, Extras:%#v, RecoveryTokens:%#v}",
		language.States, language.Lexer, language.Extras, language.RecoveryTokens)
	return out.String()
}
