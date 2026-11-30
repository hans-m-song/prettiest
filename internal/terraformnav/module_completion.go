package terraformnav

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/hashicorp/hcl/v2/hclsyntax"
)

func moduleInputHover(name string, variable definition) string {
	var markdown strings.Builder
	markdown.WriteString("**Module input:** ")
	markdown.WriteString(markdownCodeSpan("var." + name))
	markdown.WriteString("\n\n**Type**\n\n")
	if variable.typeName == "" {
		markdown.WriteString(markdownCodeSpan("any"))
		markdown.WriteString(" (Terraform default)")
	} else {
		markdown.WriteString(markdownCodeBlock(variable.displayType()))
	}

	markdown.WriteString("\n\n- **Required:** ")
	if variable.required {
		markdown.WriteString("yes")
	} else {
		markdown.WriteString("no")
	}
	markdown.WriteString("\n- **Default:** ")
	if variable.required {
		markdown.WriteString("not declared")
	} else {
		markdown.WriteString("declared (value omitted)")
	}
	markdown.WriteString("\n- **Nullable:** ")
	markdown.WriteString(variableFlagMarkdown(variable.nullable))
	if variable.sensitive.Declared {
		markdown.WriteString("\n- **Sensitive:** ")
		markdown.WriteString(variableFlagMarkdown(variable.sensitive))
	}
	if variable.ephemeral.Declared {
		markdown.WriteString("\n- **Ephemeral:** ")
		markdown.WriteString(variableFlagMarkdown(variable.ephemeral))
	}
	if variable.constant.Declared {
		markdown.WriteString("\n- **Const:** ")
		markdown.WriteString(variableFlagMarkdown(variable.constant))
	}
	if variable.validationCount != 0 {
		markdown.WriteString("\n- **Validation blocks:** ")
		markdown.WriteString(strconv.Itoa(variable.validationCount))
	}
	if variable.hasDeprecated {
		markdown.WriteString("\n\n**Deprecation message**\n\n")
		if variable.deprecatedKnown {
			markdown.WriteString(markdownCodeBlock(variable.deprecated))
		} else {
			markdown.WriteString("Configured (message not statically available).")
		}
	}

	if variable.description != "" {
		markdown.WriteString("\n\n**Description**\n\n")
		markdown.WriteString(markdownCodeBlock(variable.description))
	}
	return markdown.String()
}

func variableFlagMarkdown(flag VariableFlag) string {
	if !flag.Known {
		return markdownCodeSpan("configured; value not statically known")
	}
	value := strconv.FormatBool(flag.Value)
	result := markdownCodeSpan(value)
	if !flag.Declared {
		result += " (default)"
	}
	return result
}

func markdownCodeBlock(content string) string {
	// Project text stays literal so embedded Markdown, HTML and links cannot
	// change what the editor renders or activates.
	backticks := longestRepeatedRun(content, '`') + 1
	tildes := longestRepeatedRun(content, '~') + 1
	delimiter := "`"
	if tildes < backticks {
		delimiter = "~"
		backticks = tildes
	}
	if backticks < 3 {
		backticks = 3
	}
	fence := strings.Repeat(delimiter, backticks)
	return fence + "\n" + content + "\n" + fence
}

func markdownCodeSpan(content string) string {
	delimiter := strings.Repeat("`", longestRepeatedRun(content, '`')+1)
	padding := ""
	if strings.HasPrefix(content, " ") || strings.HasSuffix(content, " ") || strings.HasPrefix(content, "`") || strings.HasSuffix(content, "`") {
		padding = " "
	}
	return delimiter + padding + content + padding + delimiter
}

func longestRepeatedRun(value string, target byte) int {
	longest, current := 0, 0
	for i := 0; i < len(value); i++ {
		if value[i] == target {
			current++
			if current > longest {
				longest = current
			}
		} else {
			current = 0
		}
	}
	return longest
}

func (variable definition) displayType() string {
	if variable.typeHover != "" {
		return variable.typeHover
	}
	return variable.typeName
}

func (index *Index) moduleCandidates(file string, block *hclsyntax.Block) []Candidate {
	if index == nil || block == nil || block.Type != "module" || len(block.Labels) != 1 {
		return nil
	}

	call, ok := index.unique(symbol{filepath.Dir(file), Module, block.Labels[0]})
	if !ok || call.child == "" {
		return nil
	}

	var candidates []Candidate
	for key, declaration := range index.definitions {
		if key.directory != call.child || key.kind != Variable || declaration.duplicate || moduleMetaArgument(key.name) {
			continue
		}
		status := "optional"
		if declaration.required {
			status = "required"
		}
		detail := status
		if declaration.typeName != "" {
			detail += " · " + declaration.displayType()
		}
		candidates = append(candidates, Candidate{
			Name:        key.name,
			Detail:      detail,
			Description: declaration.description,
			Required:    declaration.required,
		})
	}
	return candidates
}
