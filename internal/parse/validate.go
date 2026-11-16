package parse

import (
	"context"
	"fmt"
	"unicode/utf8"

	"prettiest/internal/table"
)

const (
	maxTableStates   = 4096
	maxTableSymbols  = 4096
	maxTableLexState = 4096
	maxTableEntries  = 1_000_000
)

func validateLanguage(ctx context.Context, language *table.Language) error {
	if language == nil {
		return &OperationalError{Message: "parse requires a language table"}
	}
	if language.Version != table.FormatVersion && language.Version != table.AliasFormatVersion {
		return &OperationalError{Message: fmt.Sprintf("unsupported language table version %d", language.Version)}
	}
	if language.Name == "" {
		return &OperationalError{Message: "language table has no name"}
	}
	if len(language.Symbols) == 0 || len(language.Symbols) > maxTableSymbols {
		return &OperationalError{Message: "language table has an invalid symbol count"}
	}
	if len(language.States) == 0 || len(language.States) > maxTableStates {
		return &OperationalError{Message: "language table has an invalid parser state count"}
	}
	if len(language.Lexer) == 0 || len(language.Lexer) > maxTableLexState {
		return &OperationalError{Message: "language table has an invalid lexer state count"}
	}
	if language.Start <= 0 || language.Start >= len(language.Symbols) || language.Symbols[language.Start].Terminal {
		return &OperationalError{Message: "language table start symbol is out of range or terminal"}
	}
	if !language.Symbols[0].Terminal {
		return &OperationalError{Message: "language table symbol 0 must be the EOF terminal"}
	}
	if len(language.Productions) > maxTableEntries {
		return &OperationalError{Message: "language table has too many productions"}
	}

	entries := 0
	work := 0
	check := func() error {
		work++
		if work%128 == 0 {
			return cancellation(ctx)
		}
		return nil
	}
	addEntries := func(count int) error {
		if count < 0 || count > maxTableEntries || entries > maxTableEntries-count {
			return &OperationalError{Message: "language table exceeds the runtime entry limit"}
		}
		entries += count
		return nil
	}

	hasAliases := false
	for productionIndex, production := range language.Productions {
		if err := check(); err != nil {
			return err
		}
		if production.Head <= 0 || production.Head >= len(language.Symbols) || language.Symbols[production.Head].Terminal {
			return &OperationalError{Message: fmt.Sprintf("production %d has an invalid nonterminal head", productionIndex)}
		}
		if len(production.Fields) != 0 && len(production.Fields) != len(production.Body) {
			return &OperationalError{Message: fmt.Sprintf("production %d fields are not aligned with its body", productionIndex)}
		}
		if len(production.Aliases) != 0 {
			if language.Version != table.AliasFormatVersion {
				return &OperationalError{Message: fmt.Sprintf("production %d aliases require language table version %d", productionIndex, table.AliasFormatVersion)}
			}
			if len(production.Aliases) != len(production.Body) {
				return &OperationalError{Message: fmt.Sprintf("production %d aliases are not aligned with its body", productionIndex)}
			}
			if err := addEntries(len(production.Aliases)); err != nil {
				return err
			}
			for _, alias := range production.Aliases {
				if err := check(); err != nil {
					return err
				}
				if !utf8.ValidString(alias.Name) || alias.Name == "" && alias.Named {
					return &OperationalError{Message: fmt.Sprintf("production %d has invalid alias metadata", productionIndex)}
				}
				hasAliases = hasAliases || alias.Name != ""
			}
		}
		if err := addEntries(len(production.Body)); err != nil {
			return err
		}
		if err := addEntries(len(production.Fields)); err != nil {
			return err
		}
		for _, symbol := range production.Body {
			if err := check(); err != nil {
				return err
			}
			if symbol < 0 || symbol >= len(language.Symbols) {
				return &OperationalError{Message: fmt.Sprintf("production %d references an invalid symbol", productionIndex)}
			}
		}
	}
	if language.Version == table.AliasFormatVersion && !hasAliases {
		return &OperationalError{Message: "language table version 3 requires production aliases"}
	}

	for stateIndex, state := range language.States {
		if err := check(); err != nil {
			return err
		}
		if err := addEntries(len(state.Actions)); err != nil {
			return err
		}
		if err := addEntries(len(state.Gotos)); err != nil {
			return err
		}
		seenActions := make(map[int]bool, len(state.Actions))
		for _, action := range state.Actions {
			if err := check(); err != nil {
				return err
			}
			if action.Symbol < 0 || action.Symbol >= len(language.Symbols) {
				return &OperationalError{Message: fmt.Sprintf("state %d action has an invalid symbol", stateIndex)}
			}
			if !language.Symbols[action.Symbol].Terminal {
				return &OperationalError{Message: fmt.Sprintf("state %d action refers to a nonterminal symbol", stateIndex)}
			}
			if seenActions[action.Symbol] {
				return &OperationalError{Message: fmt.Sprintf("state %d has multiple actions for symbol %d", stateIndex, action.Symbol)}
			}
			seenActions[action.Symbol] = true
			switch action.Kind {
			case table.Shift:
				if action.Symbol == 0 || action.Value < 0 || action.Value >= len(language.States) {
					return &OperationalError{Message: fmt.Sprintf("state %d has an invalid shift action", stateIndex)}
				}
			case table.Reduce:
				if action.Value < 0 || action.Value >= len(language.Productions) {
					return &OperationalError{Message: fmt.Sprintf("state %d has an invalid reduce action", stateIndex)}
				}
			case table.Accept:
				if action.Symbol != 0 {
					return &OperationalError{Message: fmt.Sprintf("state %d accepts a non-EOF symbol", stateIndex)}
				}
			default:
				return &OperationalError{Message: fmt.Sprintf("state %d has an unsupported action kind %q", stateIndex, action.Kind)}
			}
		}
		seenGotos := make(map[int]bool, len(state.Gotos))
		for _, gotoEntry := range state.Gotos {
			if err := check(); err != nil {
				return err
			}
			if gotoEntry.Symbol <= 0 || gotoEntry.Symbol >= len(language.Symbols) || language.Symbols[gotoEntry.Symbol].Terminal || gotoEntry.State < 0 || gotoEntry.State >= len(language.States) {
				return &OperationalError{Message: fmt.Sprintf("state %d has an invalid goto entry", stateIndex)}
			}
			if seenGotos[gotoEntry.Symbol] {
				return &OperationalError{Message: fmt.Sprintf("state %d has multiple gotos for symbol %d", stateIndex, gotoEntry.Symbol)}
			}
			seenGotos[gotoEntry.Symbol] = true
		}
	}

	for stateIndex, state := range language.Lexer {
		if err := check(); err != nil {
			return err
		}
		if err := addEntries(len(state.Accept)); err != nil {
			return err
		}
		if err := addEntries(len(state.Transitions)); err != nil {
			return err
		}
		if err := addEntries(len(state.Live)); err != nil {
			return err
		}
		for _, accept := range state.Accept {
			if err := check(); err != nil {
				return err
			}
			if accept.Symbol <= 0 || accept.Symbol >= len(language.Symbols) || !language.Symbols[accept.Symbol].Terminal {
				return &OperationalError{Message: fmt.Sprintf("lexer state %d accepts an invalid symbol", stateIndex)}
			}
		}
		seenLive := make(map[int]bool, len(state.Live))
		for _, symbol := range state.Live {
			if err := check(); err != nil {
				return err
			}
			if symbol <= 0 || symbol >= len(language.Symbols) || !language.Symbols[symbol].Terminal {
				return &OperationalError{Message: fmt.Sprintf("lexer state %d has an invalid reachable symbol", stateIndex)}
			}
			if seenLive[symbol] {
				return &OperationalError{Message: fmt.Sprintf("lexer state %d repeats reachable symbol %d", stateIndex, symbol)}
			}
			seenLive[symbol] = true
		}
		for _, accept := range state.Accept {
			if !seenLive[accept.Symbol] {
				return &OperationalError{Message: fmt.Sprintf("lexer state %d omits an accepted symbol from reachable metadata", stateIndex)}
			}
		}
		previousHigh := rune(-1)
		for _, transition := range state.Transitions {
			if err := check(); err != nil {
				return err
			}
			if transition.Lo < 0 || transition.Hi > utf8.MaxRune || transition.Lo > transition.Hi || transition.State < 0 || transition.State >= len(language.Lexer) || transition.Lo <= previousHigh {
				return &OperationalError{Message: fmt.Sprintf("lexer state %d has invalid or overlapping transitions", stateIndex)}
			}
			previousHigh = transition.Hi
		}
	}
	if len(language.Lexer[0].Accept) > 0 {
		return &OperationalError{Message: "lexer table contains an empty token"}
	}

	seenExtras := make(map[int]bool, len(language.Extras))
	if err := addEntries(len(language.Extras)); err != nil {
		return err
	}
	for _, symbol := range language.Extras {
		if err := check(); err != nil {
			return err
		}
		if symbol <= 0 || symbol >= len(language.Symbols) || !language.Symbols[symbol].Terminal {
			return &OperationalError{Message: "language table has an invalid extra symbol"}
		}
		if seenExtras[symbol] {
			return &OperationalError{Message: fmt.Sprintf("language table repeats extra symbol %d", symbol)}
		}
		seenExtras[symbol] = true
	}
	if err := addEntries(len(language.RecoveryTokens)); err != nil {
		return err
	}
	seenRecovery := make(map[int]bool, len(language.RecoveryTokens))
	for _, symbol := range language.RecoveryTokens {
		if err := check(); err != nil {
			return err
		}
		if symbol < 0 || symbol >= len(language.Symbols) || !language.Symbols[symbol].Terminal {
			return &OperationalError{Message: "language table has an invalid recovery token"}
		}
		if seenRecovery[symbol] {
			return &OperationalError{Message: fmt.Sprintf("language table repeats recovery token %d", symbol)}
		}
		seenRecovery[symbol] = true
	}
	return cancellation(ctx)
}
