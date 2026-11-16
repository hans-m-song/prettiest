package parse_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	jsonlang "prettiest/internal/languages/json"
	"prettiest/internal/parse"
	"prettiest/internal/syntax"
)

func node(t *testing.T, tree *syntax.Tree, id int) syntax.Node {
	t.Helper()
	n, ok := tree.Node(id)
	if !ok {
		t.Fatalf("missing node %d", id)
	}
	return n
}

func TestJSONTreeRetainsMembersFieldsAndSpans(t *testing.T) {
	const source = "{\"a\":[1e+2,{\"b\":true}],\"a\":null}\n"
	tree, err := parse.Parse(context.Background(), jsonlang.Definition, source)
	if err != nil {
		t.Fatal(err)
	}
	if tree.Source() != source {
		t.Fatal("original source changed")
	}
	root := node(t, tree, tree.Root())
	if root.Type != "document" || root.StartByte != 0 || root.EndByte != 33 || root.EndPoint != (syntax.Point{Row: 1, Column: 0}) || len(root.Children) != 1 {
		t.Fatalf("unexpected document: %+v", root)
	}
	object := node(t, tree, root.Children[0].Node)
	if object.Type != "object" || len(object.Children) != 5 {
		t.Fatalf("unexpected object: %+v", object)
	}
	for i, want := range []string{"{", "pair", ",", "pair", "}"} {
		if got := node(t, tree, object.Children[i].Node).Type; got != want {
			t.Fatalf("object child %d: got %q, want %q", i, got, want)
		}
	}
	for i, childIndex := range []int{1, 3} {
		pair := node(t, tree, object.Children[childIndex].Node)
		if len(pair.Children) != 3 || pair.Children[0].Field != "key" || pair.Children[2].Field != "value" {
			t.Fatalf("missing pair fields: %+v", pair)
		}
		key := node(t, tree, pair.Children[0].Node)
		value := node(t, tree, pair.Children[2].Node)
		if key.Type != "string" || source[key.StartByte:key.EndByte] != `"a"` || value.Type != []string{"array", "null"}[i] {
			t.Fatalf("duplicate member %d lost or changed", i)
		}
		if i == 0 {
			if len(value.Children) != 5 {
				t.Fatalf("array lost punctuation or values: %+v", value)
			}
			nestedObject := node(t, tree, value.Children[3].Node)
			if nestedObject.Type != "object" || len(nestedObject.Children) != 3 {
				t.Fatalf("nested object changed: %+v", nestedObject)
			}
			nestedPair := node(t, tree, nestedObject.Children[1].Node)
			if nestedPair.Type != "pair" || len(nestedPair.Children) != 3 {
				t.Fatalf("nested pair changed: %+v", nestedPair)
			}
			b := node(t, tree, nestedPair.Children[0].Node)
			boolean := node(t, tree, nestedPair.Children[2].Node)
			if source[b.StartByte:b.EndByte] != `"b"` || boolean.Type != "true" || nestedPair.Children[0].Field != "key" || nestedPair.Children[2].Field != "value" {
				t.Fatal("nested b/true fields changed")
			}
		}
	}
	var numbers, trueValues int
	for i := 0; i < tree.Len(); i++ {
		n := node(t, tree, i)
		if n.StartByte < 0 || n.StartByte > n.EndByte || n.EndByte > len(source) {
			t.Fatalf("invalid range: %+v", n)
		}
		for _, endpoint := range []struct {
			offset int
			point  syntax.Point
		}{{n.StartByte, n.StartPoint}, {n.EndByte, n.EndPoint}} {
			prefix := source[:endpoint.offset]
			want := syntax.Point{Row: strings.Count(prefix, "\n"), Column: len(prefix) - strings.LastIndex(prefix, "\n") - 1}
			if endpoint.point != want {
				t.Fatalf("node %s at byte %d: point %+v, want %+v", n.Type, endpoint.offset, endpoint.point, want)
			}
		}
		if n.Type == "number" {
			numbers++
			if !n.Named || n.StartByte != 6 || n.EndByte != 10 || source[n.StartByte:n.EndByte] != "1e+2" {
				t.Fatalf("number changed: %+v", n)
			}
		}
		if n.Type == "true" {
			trueValues++
			if !n.Named || source[n.StartByte:n.EndByte] != "true" {
				t.Fatalf("boolean changed: %+v", n)
			}
		}
	}
	if numbers != 1 || trueValues != 1 {
		t.Fatalf("missing nested values: numbers=%d true=%d", numbers, trueValues)
	}
	root.Children[0].Node = -1
	root.Type = "changed"
	fresh := node(t, tree, tree.Root())
	if fresh.Type != "document" || fresh.Children[0].Node < 0 {
		t.Fatal("reader mutated published snapshot")
	}
}

func TestUnicodeAndExtrasRetainSource(t *testing.T) {
	for _, source := range []string{`"é🙂"`, "/* before */ 42 // after\n"} {
		t.Run(source, func(t *testing.T) {
			tree, err := parse.Parse(context.Background(), jsonlang.Definition, source)
			if err != nil {
				t.Fatal(err)
			}
			if tree.Source() != source {
				t.Fatal("source changed")
			}
			var content string
			var comments []string
			for i := 0; i < tree.Len(); i++ {
				n := node(t, tree, i)
				if n.Type == "string_content" {
					content = source[n.StartByte:n.EndByte]
					if n.StartByte != 1 || n.EndByte != 7 || n.EndPoint != (syntax.Point{Column: 7}) {
						t.Fatalf("incorrect Unicode byte span: %+v", n)
					}
				}
				if n.Extra {
					if !n.Named || n.Type != "comment" {
						t.Fatalf("unexpected extra: %+v", n)
					}
					comments = append(comments, source[n.StartByte:n.EndByte])
				}
			}
			if strings.HasPrefix(source, `"`) && content != "é🙂" {
				t.Fatalf("Unicode content changed: %q", content)
			}
			if strings.HasPrefix(source, "/*") && strings.Join(comments, "|") != "/* before */|// after" {
				t.Fatalf("comments changed: %q", comments)
			}
		})
	}
}

func TestMalformedInputReturnsExplicitIncompleteResult(t *testing.T) {
	tree, err := parse.Parse(context.Background(), jsonlang.Definition, "[1 2]")
	var incomplete *parse.IncompleteError
	if tree != nil || !errors.As(err, &incomplete) || incomplete.Byte != 3 || !strings.Contains(err.Error(), "recovery not implemented in B01") {
		t.Fatalf("got tree=%v, err=%v; want B01 syntax failure at byte 3", tree, err)
	}
}
