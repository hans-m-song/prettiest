package languages

// SupportsBufferMethod lists navigation features that use only the open
// document. Terraform's module- and provider-aware requests have a separate path.
func SupportsBufferMethod(id, method string) bool {
	switch method {
	case "textDocument/definition", "textDocument/references", "textDocument/codeLens":
		switch id {
		case "swift", "toml", "javascript", "javascriptreact", "typescript", "json", "css", "go", "yaml", "ansible", "html", "markdown", "python":
			return true
		}
	case "textDocument/hover":
		switch id {
		case "html", "css", "go", "yaml", "ansible", "python", "toml", "json", "markdown", "javascript", "javascriptreact", "typescript", "swift":
			return true
		}
	case "textDocument/completion":
		switch id {
		case "swift", "html", "css", "json", "python", "go", "yaml", "ansible", "markdown", "javascript", "javascriptreact", "typescript":
			return true
		}
	case "textDocument/semanticTokens/full":
		switch id {
		case "swift", "go", "yaml", "ansible", "css", "json", "html", "toml", "markdown", "python", "javascript", "javascriptreact", "typescript":
			return true
		}
	}
	return false
}
