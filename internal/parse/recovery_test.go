package parse_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	jsonlang "prettiest/internal/languages/json"
	"prettiest/internal/parse"
	"prettiest/internal/syntax"
)

func TestRecoverInsertsMissingBracketBeforeNewline(t *testing.T) {
	const source = "[1,2\n"
	result, err := parse.Recover(context.Background(), jsonlang.Definition, source)
	if err != nil {
		t.Fatal(err)
	}
	if result == nil || !result.Complete || result.Tree == nil {
		t.Fatalf("incomplete recovery result: %+v", result)
	}
	if result.Tree.Source() != source {
		t.Fatal("recovery changed the source")
	}
	if result.Statistics.ErrorCost != 610 {
		t.Fatalf("error cost = %d, want 610", result.Statistics.ErrorCost)
	}
	root := node(t, result.Tree, result.Tree.Root())
	if root.Type != "document" || root.StartByte != 0 || root.EndByte != len(source) || root.EndPoint != (syntax.Point{Row: 1, Column: 0}) {
		t.Fatalf("document does not retain the full source extent: %+v", root)
	}

	var missing *syntax.Node
	for index := 0; index < result.Tree.Len(); index++ {
		current := node(t, result.Tree, index)
		if current.Missing && current.Type == "]" {
			copy := current
			missing = &copy
		}
	}
	if missing == nil || missing.StartByte != 4 || missing.EndByte != 4 || missing.StartPoint != (syntax.Point{Column: 4}) || missing.EndPoint != missing.StartPoint {
		t.Fatalf("missing bracket is not zero-width before LF at byte 4: %+v", missing)
	}
	if !hasDiagnostic(result.Diagnostics, "missing-syntax", 4, 4) {
		t.Fatalf("missing bracket diagnostic absent: %+v", result.Diagnostics)
	}
	assertPublishedTree(t, result.Tree)
}

func TestRecoverKeepsValuesAfterMissingCommaAndNestedExtraToken(t *testing.T) {
	tests := []struct {
		name       string
		source     string
		errorText  string
		wantValues []string
	}{
		{name: "missing comma", source: "[1 2,3]", errorText: "2", wantValues: []string{"1", "3"}},
		{name: "nested extra comma", source: `{"a":[1,,2],"b":3}`, errorText: ",", wantValues: []string{"1", "2", "3"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := parse.Recover(context.Background(), jsonlang.Definition, test.source)
			if err != nil {
				t.Fatal(err)
			}
			if result == nil || !result.Complete || result.Tree == nil || result.Tree.Source() != test.source {
				t.Fatalf("recovery did not publish the unchanged source: %+v", result)
			}
			if !hasErrorText(result.Tree, test.source, test.errorText) {
				t.Fatalf("no ERROR node retained %q", test.errorText)
			}
			for _, value := range test.wantValues {
				if !hasNodeText(result.Tree, test.source, "number", value) {
					t.Errorf("later number %q is not inspectable", value)
				}
			}
			if test.name == "nested extra comma" && !hasObjectMemberValue(result.Tree, test.source, `"b"`, "3") {
				t.Fatal("later object member b lost its key/value field association")
			}
		})
	}
}

func TestRecoverRetainsUnfinishedStringAndCommentExtents(t *testing.T) {
	const unfinishedString = `{"a":"unfinished`
	const unfinishedComment = `/* [1,2`
	tests := []struct {
		name          string
		source        string
		start         int
		wantContained string
		stringContent string
		noArray       bool
	}{
		{name: "string", source: unfinishedString, start: -1, wantContained: `"unfinished`, stringContent: "unfinished"},
		{name: "comment", source: unfinishedComment, start: 0, wantContained: unfinishedComment, noArray: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := parse.Recover(context.Background(), jsonlang.Definition, test.source)
			if err != nil {
				t.Fatal(err)
			}
			if result == nil || !result.Complete || result.Tree == nil || result.Tree.Source() != test.source {
				t.Fatalf("recovery did not publish the unchanged source: %+v", result)
			}
			found := false
			for index := 0; index < result.Tree.Len(); index++ {
				current := node(t, result.Tree, index)
				if current.Type == "ERROR" && current.EndByte == len(test.source) && strings.Contains(test.source[current.StartByte:current.EndByte], test.wantContained) {
					found = test.start < 0 || current.StartByte == test.start
				}
				if test.noArray && current.Type == "array" {
					t.Fatal("unfinished comment exposed its contents as a valid array")
				}
			}
			if !found {
				t.Fatalf("no ERROR extent ending at EOF contains %q", test.wantContained)
			}
			if test.stringContent != "" && !hasNodeText(result.Tree, test.source, "string_content", test.stringContent) {
				t.Fatalf("unfinished string content %q is not inspectable", test.stringContent)
			}
		})
	}
}

func TestRecoverPreservesInvalidUTF8SourceBytes(t *testing.T) {
	sourceBytes := []byte{'[', '1', ',', 0xff, ',', '2', ']'}
	source := string(sourceBytes)
	result, err := parse.Recover(context.Background(), jsonlang.Definition, source)
	if err != nil {
		t.Fatal(err)
	}
	if result == nil || !result.Complete || result.Tree == nil || !bytes.Equal([]byte(result.Tree.Source()), sourceBytes) {
		t.Fatalf("recovery changed invalid UTF-8 source bytes: %+v", result)
	}
	if !hasNodeText(result.Tree, source, "number", "2") {
		t.Fatal("valid value after invalid UTF-8 is not inspectable")
	}
}

func TestRecoverPublishesOnlyReachableNodesWithConsistentFlagsAndSpans(t *testing.T) {
	const source = `{"a":[1,,2],"b":3}`
	result, err := parse.Recover(context.Background(), jsonlang.Definition, source)
	if err != nil {
		t.Fatal(err)
	}
	if result == nil || result.Tree == nil {
		t.Fatalf("recovery returned no tree: %+v", result)
	}
	assertPublishedTree(t, result.Tree)
}

func TestRecoverCancellationAndVisibleDepthLimitReturnNoPartialResult(t *testing.T) {
	t.Run("cancelled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		result, err := parse.Recover(ctx, jsonlang.Definition, "[1]")
		var cancelled *parse.CancelledError
		if result != nil || !errors.As(err, &cancelled) || !errors.Is(err, context.Canceled) {
			t.Fatalf("got result=%v err=%v; want cancellation and no partial result", result, err)
		}
	})

	t.Run("visible tree depth", func(t *testing.T) {
		source := strings.Repeat("[", 1100) + "0" + strings.Repeat("]", 1100)
		result, err := parse.Recover(context.Background(), jsonlang.Definition, source)
		var budget *parse.BudgetExceededError
		if result != nil || !errors.As(err, &budget) || budget.Limit != "visible tree depth" || budget.Maximum != 1024 {
			t.Fatalf("got result=%v err=%v; want visible tree depth budget and no partial result", result, err)
		}
	})
}

func assertPublishedTree(t *testing.T, tree *syntax.Tree) {
	t.Helper()
	if tree.Len() == 0 || tree.Root() < 0 || tree.Root() >= tree.Len() {
		t.Fatalf("invalid published root %d with %d nodes", tree.Root(), tree.Len())
	}
	seen := make(map[int]bool, tree.Len())
	stack := []int{tree.Root()}
	for len(stack) > 0 {
		id := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[id] {
			continue
		}
		seen[id] = true
		current := node(t, tree, id)
		if current.StartByte < 0 || current.StartByte > current.EndByte || current.EndByte > len(tree.Source()) {
			t.Fatalf("node %d has invalid byte range: %+v", id, current)
		}
		if current.StartPoint != sourcePoint(tree.Source(), current.StartByte) || current.EndPoint != sourcePoint(tree.Source(), current.EndByte) {
			t.Fatalf("node %d has points inconsistent with its byte span: %+v", id, current)
		}
		if current.Type == "ERROR" && !current.Error {
			t.Fatalf("ERROR node lacks Error flag: %+v", current)
		}
		if current.Missing && (current.StartByte != current.EndByte || !current.HasError) {
			t.Fatalf("missing node has a range or flags inconsistent with insertion: %+v", current)
		}
		wantHasError := current.Error || current.Missing
		for _, child := range current.Children {
			if child.Node < 0 || child.Node >= tree.Len() {
				t.Fatalf("node %d has invalid child reference %+v", id, child)
			}
			childNode := node(t, tree, child.Node)
			if childNode.StartByte < current.StartByte || childNode.EndByte > current.EndByte {
				t.Fatalf("child span escapes parent: parent=%+v child=%+v", current, childNode)
			}
			wantHasError = wantHasError || childNode.HasError
			stack = append(stack, child.Node)
		}
		if current.HasError != wantHasError {
			t.Fatalf("node %d HasError=%t, want %t from its subtree", id, current.HasError, wantHasError)
		}
	}
	if len(seen) != tree.Len() {
		t.Fatalf("published tree has %d unreachable nodes out of %d", tree.Len()-len(seen), tree.Len())
	}
}

func sourcePoint(source string, offset int) syntax.Point {
	prefix := source[:offset]
	row := strings.Count(prefix, "\n")
	return syntax.Point{Row: row, Column: len(prefix) - strings.LastIndex(prefix, "\n") - 1}
}

func hasDiagnostic(diagnostics []parse.Diagnostic, code string, start, end int) bool {
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == code && diagnostic.StartByte == start && diagnostic.EndByte == end {
			return true
		}
	}
	return false
}

func hasErrorText(tree *syntax.Tree, source, text string) bool {
	for index := 0; index < tree.Len(); index++ {
		current, ok := tree.Node(index)
		if ok && current.Type == "ERROR" && source[current.StartByte:current.EndByte] == text {
			return true
		}
	}
	return false
}

func hasNodeText(tree *syntax.Tree, source, nodeType, text string) bool {
	for index := 0; index < tree.Len(); index++ {
		current, ok := tree.Node(index)
		if ok && current.Type == nodeType && source[current.StartByte:current.EndByte] == text {
			return true
		}
	}
	return false
}

func hasObjectMemberValue(tree *syntax.Tree, source, keyText, valueText string) bool {
	for index := 0; index < tree.Len(); index++ {
		current, ok := tree.Node(index)
		if !ok || current.Type != "pair" {
			continue
		}
		var key, value *syntax.Node
		for _, child := range current.Children {
			childNode, exists := tree.Node(child.Node)
			if !exists {
				continue
			}
			copy := childNode
			switch child.Field {
			case "key":
				key = &copy
			case "value":
				value = &copy
			}
		}
		if key != nil && value != nil && key.Type == "string" && value.Type == "number" &&
			source[key.StartByte:key.EndByte] == keyText && source[value.StartByte:value.EndByte] == valueText {
			return true
		}
	}
	return false
}
