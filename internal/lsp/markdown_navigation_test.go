package lsp

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestMarkdownBindingsResolveGitHubHeadingFragments(t *testing.T) {
	const source = "# API\r\n" +
		"# API-1\r\n" +
		"## API\r\n" +
		"### API\r\n" +
		"## API\r\n" +
		"# API-1\r\n" +
		"# Hello, World!\r\n" +
		"# 日本語とcafé\r\n" +
		"# こんにちは\r\n" +
		"preface 🚀 [one](#api) [two](#API-1) [three](#api-2) [four](#api-3) [five](#api-4) [literal](#api-1-1)\r\n" +
		"[punctuation](#hello-world) [unicode](#日本語とcafé) [percent](#%E3%81%93%E3%82%93%E3%81%AB%E3%81%A1%E3%81%AF) [angle](<#api>) [inside label #api](#api) [with title](#api \"see #api\")\r\n" +
		"[missing](#not-found) [external](https://example.com/#api) [other](other.md#api)\r\n" +
		"`[inline code](#api)`\r\n" +
		"```markdown\r\n" +
		"[fenced](#api)\r\n" +
		"# API\r\n" +
		"```\r\n" +
		"# [Linked](#api)\r\n" +
		"[linked target](#linked)"

	bindings, err := buildMarkdownBindings(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		link       string
		href       string
		hrefStart  int
		targetLine int
	}{
		{"[one](#api)", "#api", len("[one]("), 0},
		{"[two](#API-1)", "#API-1", len("[two]("), 1},
		{"[three](#api-2)", "#api-2", len("[three]("), 2},
		{"[four](#api-3)", "#api-3", len("[four]("), 3},
		{"[five](#api-4)", "#api-4", len("[five]("), 4},
		{"[literal](#api-1-1)", "#api-1-1", len("[literal]("), 5},
		{"[punctuation](#hello-world)", "#hello-world", len("[punctuation]("), 6},
		{"[unicode](#日本語とcafé)", "#日本語とcafé", len("[unicode]("), 7},
		{"[percent](#%E3%81%93%E3%82%93%E3%81%AB%E3%81%A1%E3%81%AF)", "#%E3%81%93%E3%82%93%E3%81%AB%E3%81%A1%E3%81%AF", len("[percent]("), 8},
		{"[angle](<#api>)", "#api", len("[angle](<"), 0},
		{"[inside label #api](#api)", "#api", len("[inside label #api]("), 0},
		{"[with title](#api \"see #api\")", "#api", len("[with title]("), 0},
		{"[linked target](#linked)", "#linked", len("[linked target]("), 17},
	}
	if len(bindings.entries) != len(want)+10 {
		t.Fatalf("got %d bindings, want %d links plus 10 heading identities: %+v", len(bindings.entries), len(want), bindings.entries)
	}
	for _, check := range want {
		linkStart := strings.Index(source, check.link)
		if linkStart < 0 {
			t.Fatalf("test link %q not found", check.link)
		}
		originStart := linkStart + check.hrefStart
		originEnd := originStart + len(check.href)
		targetLine := markdownSourceLines(source)[check.targetLine]
		wantTarget := outlineSpan{Start: targetLine.start, End: targetLine.contentEnd}
		wantOrigin := outlineSpan{Start: originStart, End: originEnd}
		origin, target, ok := bindings.lookup(wantOrigin.Start)
		if !ok || origin != wantOrigin || target != wantTarget {
			t.Errorf("lookup(%d) = (%+v, %+v, %t), want (%+v, %+v, true)", wantOrigin.Start, origin, target, ok, wantOrigin, wantTarget)
		}
	}
	lines := markdownSourceLines(source)
	for _, lineIndex := range []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 17} {
		declaration := outlineSpan{Start: lines[lineIndex].start, End: lines[lineIndex].contentEnd}
		origin, target, ok := bindings.lookup(declaration.Start)
		if !ok || origin != declaration || target != declaration {
			t.Errorf("heading identity lookup(%d) = (%+v, %+v, %t), want declaration %+v", declaration.Start, origin, target, ok, declaration)
		}
	}
	linkedHeading := outlineSpan{Start: lines[17].start, End: lines[17].contentEnd}
	headingHref := strings.Index(source[linkedHeading.Start:linkedHeading.End], "#api") + linkedHeading.Start
	origin, target, ok := bindings.lookup(headingHref)
	if !ok || origin != linkedHeading || target != linkedHeading {
		t.Errorf("link inside heading resolved as (%+v, %+v, %t), want heading identity %+v", origin, target, ok, linkedHeading)
	}
	refs, err := bindings.references(context.Background(), linkedHeading.Start, false)
	linkStart := strings.Index(source, "[linked target]") + len("[linked target](")
	if err != nil || len(refs) != 1 || refs[0] != (outlineSpan{Start: linkStart, End: linkStart + len("#linked")}) {
		t.Errorf("heading references = %+v, %v; want only the body link", refs, err)
	}
	refs, err = bindings.references(context.Background(), linkedHeading.Start, true)
	if err != nil || len(refs) != 2 || refs[0] != linkedHeading {
		t.Errorf("heading references with declaration = %+v, %v; want declaration and body link", refs, err)
	}
	for _, excluded := range []string{
		"#not-found", "https://example.com/#api", "other.md#api", "[inline code](#api)", "[fenced](#api)",
	} {
		offset := strings.Index(source, excluded)
		if offset >= 0 {
			if _, _, ok := bindings.lookup(offset); ok {
				t.Errorf("lookup(%q) resolved a false or unsupported target", excluded)
			}
		}
	}
}

func TestMarkdownBindingsSortOccurrencesAndHonorCancellation(t *testing.T) {
	const source = "# Target\n[second](#target) [first](#target)\n"
	bindings, err := buildMarkdownBindings(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	if len(bindings.entries) != 3 || bindings.entries[0].originStart >= bindings.entries[1].originStart || bindings.entries[1].originStart >= bindings.entries[2].originStart {
		t.Fatalf("bindings are not in source order: %+v", bindings.entries)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := buildMarkdownBindings(ctx, "# Target\n[x](#target)"); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled buildMarkdownBindings error = %v, want context.Canceled", err)
	}
	if _, err := buildMarkdownBindings(context.Background(), strings.Repeat("x", maxMarkdownNavigationSourceBytes+1)); err == nil {
		t.Error("oversized source built successfully, want source-limit error")
	}
}
