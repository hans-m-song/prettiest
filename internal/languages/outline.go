package languages

// SupportsDocumentSymbols drives both server routing and packaged editor registration.
func SupportsDocumentSymbols(id string) bool {
	switch id {
	case "terraform", "go", "json", "javascript", "javascriptreact", "typescript", "markdown", "python", "html", "swift", "css", "yaml", "ansible", "toml":
		return true
	default:
		return false
	}
}
