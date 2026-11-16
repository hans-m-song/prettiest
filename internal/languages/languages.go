// Package languages selects languages compiled into the application.
package languages

import (
	jsonlang "prettiest/internal/languages/json"
	"prettiest/internal/table"
)

func Lookup(name string) (*table.Language, bool) {
	if name == "json" {
		return jsonlang.Definition, true
	}
	return nil, false
}
