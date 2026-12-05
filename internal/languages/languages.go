// Package languages selects languages compiled into the application.
package languages

import (
	"path/filepath"
	"strings"

	jsonlang "prettiest/internal/languages/json"
	"prettiest/internal/table"
)

// ResolveFormatting selects a formatter from an explicit editor language ID or
// from a file path when no language ID is available.
func ResolveFormatting(languageID, path string) (string, bool) {
	if languageID != "" {
		switch strings.ToLower(languageID) {
		case "swift", "ansible", "html", "javascriptreact", "css", "json", "go", "markdown", "python", "typescript", "yaml", "toml":
			return strings.ToLower(languageID), true
		case "jsx":
			return "javascriptreact", true
		case "terraform", "terraform-vars":
			return "terraform", true
		default:
			return "", false
		}
	}

	switch strings.ToLower(filepath.Ext(path)) {
	case ".json":
		return "json", true
	case ".go":
		return "go", true
	case ".py", ".pyi":
		return "python", true
	case ".tf", ".tfvars":
		return "terraform", true
	case ".yaml", ".yml":
		return "yaml", true
	case ".ts":
		return "typescript", true
	case ".toml":
		return "toml", true
	case ".htm", ".html":
		return "html", true
	case ".swift":
		return "swift", true
	case ".jsx":
		return "javascriptreact", true
	case ".css":
		return "css", true
	case ".md":
		return "markdown", true
	default:
		return "", false
	}
}

// ResolveDiscoveredFormatting selects formats supported by CLI directory traversal.
func ResolveDiscoveredFormatting(languageID, path string) (string, bool) {
	if strings.EqualFold(languageID, "python") || (languageID == "" && (strings.EqualFold(filepath.Ext(path), ".py") || strings.EqualFold(filepath.Ext(path), ".pyi"))) {
		return "python", true
	}
	if languageID != "" {
		switch strings.ToLower(languageID) {
		case "json", "go":
			return strings.ToLower(languageID), true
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

// ResolveCLIFormatting also accepts languages in the explicit-file CLI batch.
func ResolveCLIFormatting(languageID, path string) (string, bool) {
	return ResolveFormatting(languageID, path)
}

func Lookup(name string) (*table.Language, bool) {
	if name == "json" {
		return jsonlang.Definition, true
	}
	return nil, false
}

func InspectionLanguage(path string) string {
	if strings.EqualFold(filepath.Ext(path), ".gotmpl") {
		return "gotemplate"
	}
	if strings.EqualFold(filepath.Ext(path), ".swift") {
		return "swift"
	}
	if strings.EqualFold(filepath.Ext(path), ".ts") {
		return "typescript"
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".css":
		return "css"
	case ".json":
		return "json"
	case ".go":
		return "go"
	default:
		return ""
	}
}

func SupportsInspection(name string) bool {
	_, ok := Lookup(name)
	return ok || name == "css" || name == "go" || name == "gotemplate" || name == "swift" || name == "typescript"
}

// SupportsRangeFormatting reports which editor modes implement selection edits.
func SupportsRangeFormatting(name string) bool { return name == "json" || name == "typescript" }

// SupportsCompletion reports whether an editor language has a completion provider.
func SupportsCompletion(languageID, path string) bool {
	if languageID == "" {
		ext := strings.ToLower(filepath.Ext(path))
		return ext == ".tf" || ext == ".tfvars"
	}
	return strings.EqualFold(languageID, "terraform") || strings.EqualFold(languageID, "terraform-vars")
}
