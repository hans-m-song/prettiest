package main

import (
	"fmt"
	"time"

	"github.com/odvcencio/gotreesitter/grammars/swift"
)

func main() {
	started := time.Now()
	language := swift.Language()
	first := time.Since(started)
	started = time.Now()
	again := swift.Language()
	second := time.Since(started)
	if language != again {
		panic("Language cache returned a different pointer")
	}
	fmt.Printf("first_ms=%.3f repeat_ms=%.3f states=%d symbols=%d fields=%d lex_states=%d",
		float64(first.Microseconds())/1000,
		float64(second.Microseconds())/1000,
		language.StateCount,
		language.SymbolCount,
		language.FieldCount,
		len(language.LexStates))
}
