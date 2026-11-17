package generate_test

import (
	"context"
	"os"
	"reflect"
	"strings"
	"testing"

	"prettiest/internal/generate"
	jsonlang "prettiest/internal/languages/json"
	"prettiest/internal/parse"
	"prettiest/internal/syntax"
	"prettiest/internal/table"
)

func TestCompileExtendedPrecedenceAffectsParsedTree(t *testing.T) {
	for _, fixture := range []struct {
		name   string
		path   string
		fields bool
	}{
		{name: "integer precedence", path: "../../docs/milestones/03-typescript/examples/static-expression.json", fields: true},
		{name: "ordered named precedence", path: "../../docs/milestones/03-typescript/examples/named-expression.json"},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			language := compileExtendedFixture(t, fixture.path)
			const source = "1+2+3*4^5^6"
			tree, err := parse.Parse(context.Background(), language, source)
			if err != nil {
				t.Fatal(err)
			}
			root := unwrapExpression(t, tree, tree.Root())
			assertBinary(t, tree, root, "+")
			rootNode := mustNode(t, tree, root)
			rootLeft, rootRight := binaryOperands(t, tree, rootNode, fixture.fields)
			left := unwrapExpression(t, tree, rootLeft)
			right := unwrapExpression(t, tree, rootRight)
			assertBinary(t, tree, left, "+")
			leftNode := mustNode(t, tree, left)
			leftLeft, leftRight := binaryOperands(t, tree, leftNode, fixture.fields)
			assertNumber(t, tree, leftLeft, "1")
			assertNumber(t, tree, leftRight, "2")
			assertBinary(t, tree, right, "*")
			rightNode := mustNode(t, tree, right)
			rightLeft, rightRight := binaryOperands(t, tree, rightNode, fixture.fields)
			assertNumber(t, tree, rightLeft, "3")
			power := unwrapExpression(t, tree, rightRight)
			assertBinary(t, tree, power, "^")
			powerNode := mustNode(t, tree, power)
			powerLeft, powerRight := binaryOperands(t, tree, powerNode, fixture.fields)
			assertNumber(t, tree, powerLeft, "4")
			rightPower := unwrapExpression(t, tree, powerRight)
			assertBinary(t, tree, rightPower, "^")
			rightPowerNode := mustNode(t, tree, rightPower)
			lastLeft, lastRight := binaryOperands(t, tree, rightPowerNode, fixture.fields)
			assertNumber(t, tree, lastLeft, "5")
			assertNumber(t, tree, lastRight, "6")
		})
	}
}

func TestCompileExtendedPublishesHiddenAndVisibleAliasViews(t *testing.T) {
	language := compileExtendedFixture(t, "../../docs/milestones/03-typescript/examples/production-edges.json")
	const source = "a=b;!"
	tree, err := parse.Parse(context.Background(), language, source)
	if err != nil {
		t.Fatal(err)
	}
	root := mustNode(t, tree, tree.Root())
	if root.Type != "source_file" {
		t.Fatalf("root type = %q, want source_file", root.Type)
	}
	var foundEntry bool
	for _, child := range root.Children {
		childNode := mustNode(t, tree, child.Node)
		if child.Field == "entry" && childNode.Type == "pair" && childNode.Named && tree.Source()[childNode.StartByte:childNode.EndByte] == "a=b" {
			foundEntry = true
		}
	}
	if !foundEntry {
		t.Fatal("hidden _pair was not materialized as the named pair alias with its entry field")
	}
	assertAliasNode(t, tree, "renamed", true, "a")
	assertAliasNode(t, tree, "punctuation", false, ";")
	assertAliasNode(t, tree, "bang", true, "!")
}

func TestCompileExtendedUsesAcceptAgainstNegativeSelfReduction(t *testing.T) {
	language := compileExtendedFixture(t, "../../docs/milestones/03-typescript/examples/self-start.json")
	tree, err := parse.Parse(context.Background(), language, "x")
	if err != nil {
		t.Fatal(err)
	}
	root := mustNode(t, tree, tree.Root())
	if root.Type != "source_file" || root.StartByte != 0 || root.EndByte != 1 || len(root.Children) != 1 {
		t.Fatalf("negative self reduction displaced EOF Accept: %+v", root)
	}
	assertText(t, tree, root.Children[0].Node, "x")
}

func TestCompileExtendedRejectsContradictionsAndIndirectCycles(t *testing.T) {
	t.Run("contradictory ordered precedence", func(t *testing.T) {
		const source = `{"name":"contradictory","rules":{"source_file":{"type":"STRING","value":"x"}},"precedences":[[{"type":"STRING","value":"a"},{"type":"STRING","value":"b"}],[{"type":"STRING","value":"b"},{"type":"STRING","value":"a"}]]}`
		_, err := generate.CompileExtended(context.Background(), []byte(source))
		if err == nil || !strings.Contains(err.Error(), "conflicting orderings") {
			t.Fatalf("got error %v; want contradictory ordering rejection", err)
		}
	})
	t.Run("indirect single-symbol cycle", func(t *testing.T) {
		_, err := generate.CompileExtended(context.Background(), readGrammarFixture(t, "../../docs/milestones/03-typescript/examples/indirect-cycle.json"))
		if err == nil || !strings.Contains(err.Error(), "a -> b -> a") {
			t.Fatalf("got error %v; want the concrete a -> b -> a cycle", err)
		}
	})
}

func TestCompileExtendedCountedRegexAndStrictMode(t *testing.T) {
	strictJSON, err := generate.Compile(context.Background(), readGrammarFixture(t, "../../grammars/json/grammar.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(strictJSON, jsonlang.Definition) {
		t.Fatal("strict JSON compilation changed the checked-in version 2 language table")
	}

	counted := readGrammarFixture(t, "../../docs/milestones/03-typescript/examples/counted-tokens.json")
	language, err := generate.CompileExtended(context.Background(), counted)
	if err != nil {
		t.Fatal(err)
	}
	const source = "xx123zz"
	tree, err := parse.Parse(context.Background(), language, source)
	if err != nil {
		t.Fatal(err)
	}
	if tree.Source() != source {
		t.Fatalf("parsed source = %q, want %q", tree.Source(), source)
	}
	if _, err := generate.Compile(context.Background(), counted); err == nil {
		t.Fatal("strict compiler accepted counted regex syntax reserved for CompileExtended")
	}

	t.Run("nullable counted token", func(t *testing.T) {
		const grammar = `{"name":"nullable","rules":{"source_file":{"type":"SYMBOL","name":"token"},"token":{"type":"PATTERN","value":"(?:x?){2}"}}}`
		_, err := generate.CompileExtended(context.Background(), []byte(grammar))
		if err == nil || !strings.Contains(err.Error(), "lexical token matches the empty string") {
			t.Fatalf("got error %v; want empty-token rejection", err)
		}
	})
	t.Run("expansion budget", func(t *testing.T) {
		pattern := strings.Repeat("x{999}", 1003)
		grammar := `{"name":"oversized","rules":{"source_file":{"type":"SYMBOL","name":"token"},"token":{"type":"PATTERN","value":"` + pattern + `"}}}`
		_, err := generate.CompileExtended(context.Background(), []byte(grammar))
		if err == nil || !strings.Contains(err.Error(), "lexical NFA state limit exceeded") {
			t.Fatalf("got error %v; want bounded NFA expansion rejection", err)
		}
	})
}

func compileExtendedFixture(t *testing.T, path string) *table.Language {
	t.Helper()
	language, err := generate.CompileExtended(context.Background(), readGrammarFixture(t, path))
	if err != nil {
		t.Fatal(err)
	}
	return language
}

func readGrammarFixture(t *testing.T, path string) []byte {
	t.Helper()
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return source
}

func mustNode(t *testing.T, tree *syntax.Tree, id int) syntax.Node {
	t.Helper()
	node, ok := tree.Node(id)
	if !ok {
		t.Fatalf("missing node %d", id)
	}
	return node
}

func unwrapExpression(t *testing.T, tree *syntax.Tree, id int) int {
	t.Helper()
	for {
		node := mustNode(t, tree, id)
		if node.Type != "source_file" && node.Type != "expression" {
			return id
		}
		if len(node.Children) != 1 {
			t.Fatalf("%s has %d children, want one expression", node.Type, len(node.Children))
		}
		id = node.Children[0].Node
	}
}

func fieldNode(t *testing.T, tree *syntax.Tree, node syntax.Node, field string) int {
	t.Helper()
	for _, child := range node.Children {
		if child.Field == field {
			return child.Node
		}
	}
	t.Fatalf("%s has no %q field: %+v", node.Type, field, node)
	return -1
}

func binaryOperands(t *testing.T, tree *syntax.Tree, node syntax.Node, fields bool) (int, int) {
	t.Helper()
	if fields {
		return fieldNode(t, tree, node, "left"), fieldNode(t, tree, node, "right")
	}
	if len(node.Children) != 3 {
		t.Fatalf("unfielded binary expression has %d children, want left/operator/right: %+v", len(node.Children), node)
	}
	return node.Children[0].Node, node.Children[2].Node
}

func assertBinary(t *testing.T, tree *syntax.Tree, id int, operator string) {
	t.Helper()
	node := mustNode(t, tree, id)
	if node.Type != "binary_expression" {
		t.Fatalf("node type = %q, want binary_expression", node.Type)
	}
	for _, child := range node.Children {
		token := mustNode(t, tree, child.Node)
		if tree.Source()[token.StartByte:token.EndByte] == operator && !token.Named {
			return
		}
	}
	t.Fatalf("%s node contains no %q operator: %+v", node.Type, operator, node)
}

func assertNumber(t *testing.T, tree *syntax.Tree, id int, text string) {
	t.Helper()
	id = unwrapExpression(t, tree, id)
	node := mustNode(t, tree, id)
	if node.Type != "number" || tree.Source()[node.StartByte:node.EndByte] != text {
		t.Fatalf("got %s %q; want number %q", node.Type, tree.Source()[node.StartByte:node.EndByte], text)
	}
}

func assertAliasNode(t *testing.T, tree *syntax.Tree, name string, named bool, text string) {
	t.Helper()
	for index := 0; index < tree.Len(); index++ {
		node := mustNode(t, tree, index)
		if node.Type == name && node.Named == named && tree.Source()[node.StartByte:node.EndByte] == text {
			return
		}
	}
	t.Fatalf("missing alias node %q named=%t over %q", name, named, text)
}

func assertText(t *testing.T, tree *syntax.Tree, id int, text string) {
	t.Helper()
	node := mustNode(t, tree, id)
	if tree.Source()[node.StartByte:node.EndByte] != text {
		t.Fatalf("node text = %q, want %q", tree.Source()[node.StartByte:node.EndByte], text)
	}
}
