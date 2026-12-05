// Scratch runner for the pinned HashiCorp HCL v2.25.0 comment probe.
package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/hashicorp/hcl/v2/hclwrite"
)

func main() {
	base := "docs/research/evidence/terraform-comment-probe"
	for _, name := range []string{"input.tf", "standalone.tf"} {
		source, err := os.ReadFile(filepath.Join(base, name))
		if err != nil {
			fail(err)
		}

		tokens, lexDiags := hclsyntax.LexConfig(source, name, hcl.InitialPos)
		if lexDiags.HasErrors() {
			fail(fmt.Errorf("%s lexing produced diagnostics: %s", name, lexDiags.Error()))
		}

		file, parseDiags := hclwrite.ParseConfig(source, name, hcl.InitialPos)
		if parseDiags.HasErrors() {
			fail(fmt.Errorf("%s parsing produced diagnostics: %s", name, parseDiags.Error()))
		}
		var formatted bytes.Buffer
		if _, err := file.WriteTo(&formatted); err != nil {
			fail(err)
		}
		outputName := "output.tf"
		if name == "standalone.tf" {
			outputName = "standalone-output.tf"
		}
		if err := os.WriteFile(filepath.Join(base, outputName), formatted.Bytes(), 0o644); err != nil {
			fail(err)
		}

		fmt.Printf("fixture %s\n", name)
		for _, token := range tokens {
			if token.Type == hclsyntax.TokenEOF || token.Type == hclsyntax.TokenNewline {
				continue
			}
			fmt.Printf("%-18s %d:%d-%d:%d %q\n",
				fmt.Sprintf("%#v", token.Type),
				token.Range.Start.Line, token.Range.Start.Column,
				token.Range.End.Line, token.Range.End.Column,
				string(token.Bytes),
			)
		}
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
