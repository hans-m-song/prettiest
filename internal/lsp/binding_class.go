package lsp

import (
	"sort"
	"strings"
)

type bindingClass struct {
	start int32
	kind  uint8
}

const (
	tokenFunction  = 6
	tokenMethod    = 7
	tokenVariable  = 8
	tokenClass     = 11
	tokenParameter = 12
)

// The sorted table holds only declarations with a non-default classification.
func (b *documentBindings) tokenClassAt(target int32) int {
	i := sort.Search(len(b.classes), func(i int) bool { return b.classes[i].start >= target })
	if i < len(b.classes) && b.classes[i].start == target {
		return int(b.classes[i].kind)
	}
	return tokenVariable
}

func (b *pythonBindingBuilder) tokenClass(span outlineSpan) int {
	site := b.roles[span]
	if site == nil {
		return tokenVariable
	}
	switch site.kind {
	case pythonBindingParameter:
		return tokenParameter
	case pythonBindingDefinition:
		before := strings.TrimRight(b.source[:span.Start], " \t")
		if strings.HasSuffix(before, "class") {
			return tokenClass
		}
		if strings.HasSuffix(before, "def") {
			if site.member {
				return tokenMethod
			}
			return tokenFunction
		}
	}
	return tokenVariable
}
