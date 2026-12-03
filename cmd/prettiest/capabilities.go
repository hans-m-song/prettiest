package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"

	"prettiest/internal/languages"
	"prettiest/internal/lint"
)

type cliCapability struct {
	LSPDefinition      bool     `json:"lspDefinition"`
	LSPReferences      bool     `json:"lspReferences"`
	LSPCodeLens        bool     `json:"lspCodeLens"`
	LSPHover           bool     `json:"lspHover"`
	LSPSemanticTokens  bool     `json:"lspSemanticTokens"`
	LSPDocumentSymbols bool     `json:"lspDocumentSymbols"`
	LSPRangeFormat     bool     `json:"lspRangeFormat"`
	LSPCompletion      bool     `json:"lspCompletion"`
	Language           string   `json:"language"`
	Format             bool     `json:"format"`
	FormatScope        string   `json:"formatScope,omitempty"`
	LSPFormat          bool     `json:"lspFormat"`
	Inspect            bool     `json:"inspect"`
	Providers          []string `json:"lintProviders"`
}

func runCapabilities(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("capabilities", flag.ContinueOnError)
	flags.SetOutput(stderr)
	language := flags.String("language", "", "limit the listing to one language ID")
	asJSON := flags.Bool("json", false, "write the supported CLI operations as JSON")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		return fail(stderr, "capabilities takes no file operands")
	}
	ids := []string{"ansible", "css", "go", "gotemplate", "html", "javascript", "javascriptreact", "json", "markdown", "python", "swift", "terraform", "toml", "typescript", "yaml"}
	if *language != "" {
		ids = []string{*language}
	}
	var capabilities []cliCapability
	for _, id := range ids {
		formatterID, format := languages.ResolveCLIFormatting(id, "")
		inspect := languages.SupportsInspection(id)
		providers := lint.Providers(lint.Language(id))
		completion := languages.SupportsCompletion(id, "") || languages.SupportsBufferMethod(id, "textDocument/completion")
		if !format && !inspect && !completion && len(providers) == 0 {
			return fail(stderr, fmt.Sprintf("unknown language %q", id))
		}
		if providers == nil {
			providers = []string{}
		}
		_, editorFormat := languages.ResolveFormatting(id, "")
		capabilities = append(capabilities, cliCapability{
			LSPDefinition:      id == "terraform" || languages.SupportsBufferMethod(id, "textDocument/definition"),
			LSPReferences:      id == "terraform" || languages.SupportsBufferMethod(id, "textDocument/references"),
			LSPCodeLens:        id == "terraform" || languages.SupportsBufferMethod(id, "textDocument/codeLens"),
			LSPHover:           id == "terraform" || languages.SupportsBufferMethod(id, "textDocument/hover"),
			LSPSemanticTokens:  id == "terraform" || languages.SupportsBufferMethod(id, "textDocument/semanticTokens/full"),
			LSPDocumentSymbols: languages.SupportsDocumentSymbols(id),
			Language:           id, Format: format, FormatScope: formatterScopes[formatterID], LSPFormat: editorFormat,
			LSPRangeFormat: languages.SupportsRangeFormatting(formatterID), LSPCompletion: completion,
			Inspect: inspect, Providers: providers,
		})
	}
	if *asJSON {
		if err := json.NewEncoder(stdout).Encode(capabilities); err != nil {
			return fail(stderr, err)
		}
		return 0
	}
	for _, c := range capabilities {
		var ops []string
		if c.Format {
			op := "format"
			if c.FormatScope != "" {
				op += " (" + c.FormatScope + ")"
			}
			ops = append(ops, op)
		}
		if c.LSPCompletion {
			ops = append(ops, "LSP completion")
		}
		if c.Inspect {
			ops = append(ops, "inspect")
		}
		if len(c.Providers) > 0 {
			ops = append(ops, "lint ("+strings.Join(c.Providers, ", ")+")")
		}
		if _, err := fmt.Fprintf(stdout, "%s: %s\n", c.Language, strings.Join(ops, ", ")); err != nil {
			return fail(stderr, err)
		}
	}
	return 0
}

// Scope notes identify partial printers in capability discovery.
var formatterScopes = map[string]string{
	"ansible":         "single YAML document with quoted substitutions",
	"css":             "flat rulesets with scalar declarations",
	"html":            "document element opening-tag spacing",
	"javascriptreact": "JSX opening-tag spacing",
	"markdown":        "top-level ATX headings and closed JSON fences",
	"python":          "horizontal spacing in supported expressions and containers",
	"swift":           "single typed literal property",
	"toml":            "assignment spacing",
	"typescript":      "scalar declarations with optional type annotations",
}
