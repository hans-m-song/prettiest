package languages

// SupportsBufferMethod lists navigation features that use only the open
// document. Terraform's module- and provider-aware requests have a separate path.
func SupportsBufferMethod(id, method string) bool {
	switch method {
	case "textDocument/definition", "textDocument/references", "textDocument/codeLens":
		switch id {
		case "toml", "javascript", "javascriptreact", "typescript", "json", "css", "go", "yaml", "ansible", "html", "markdown", "python":
			return true
		}
	case "textDocument/hover":
		switch id {
		case "go", "yaml", "ansible", "python", "toml", "json", "markdown", "javascript", "javascriptreact", "typescript":
			return true
		}
	case "textDocument/completion":
		return id == "json" || id == "python" || id == "go" || id == "yaml" || id == "ansible" || id == "markdown"
	case "textDocument/semanticTokens/full":
		switch id {
		case "go", "yaml", "ansible", "css", "json", "html", "toml", "markdown", "python", "javascript", "javascriptreact", "typescript":
			return true
		}
	}
	return false
}
