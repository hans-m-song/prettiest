// Package languages selects languages compiled into the application.
package languages

import (
	"path/filepath"
	"strings"

	jsonlang "prettiest/internal/languages/json"
	"prettiest/internal/table"
)

// ResolveFormatting selects a built-in formatter from an explicit language ID
// or, when no ID is supplied, from the path extension.
func ResolveFormatting(languageID, path string) (string, bool) {
	if languageID != "" {
		switch languageID {
		case "json", "go":
			return languageID, true
		default:
			return "", false
		}
	}

	switch strings.ToLower(filepath.Ext(path)) {
	case ".json":
		return "json", true
	case ".go":
		return "go", true
	default:
		return "", false
	}
}

func Lookup(name string) (*table.Language, bool) {
	if name == "json" {
		return jsonlang.Definition, true
	}
	return nil, false
}
