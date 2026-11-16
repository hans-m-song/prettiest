package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJSONGenerationIsReproducible(t *testing.T) {
	grammar := "../../grammars/json/grammar.json"
	var outputs [2][]byte
	for i := range outputs {
		path := filepath.Join(t.TempDir(), "tables.go")
		var stdout, stderr bytes.Buffer
		if err := run(context.Background(), []string{"-grammar", grammar, "-out", path, "-package", "jsonlang"}, &stdout, &stderr); err != nil {
			t.Fatal(err)
		}
		var err error
		outputs[i], err = os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(outputs[0], outputs[1]) {
		t.Fatal("identical grammar generated different output")
	}
	checkedIn, err := os.ReadFile("../../internal/languages/json/tables_generated.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(outputs[0], checkedIn) {
		t.Fatal("checked-in JSON tables differ from fresh generation; run go generate ./internal/languages/json")
	}
}

func TestUnsupportedGrammarProducesNoArtifact(t *testing.T) {
	for _, tc := range []struct{ name, grammar, diagnostic string }{
		{"alias", `{"name":"bad","rules":{"document":{"type":"ALIAS"}}}`, `grammar.rules.document.type: unsupported rule form "ALIAS"`},
		{"unused-rule", `{"name":"bad","rules":{"document":{"type":"STRING","value":"a"},"unused":{"type":"ALIAS"}}}`, `grammar.rules.unused.type`},
		{"nested-precedence", `{"name":"bad","rules":{"document":{"type":"TOKEN","content":{"type":"PREC","value":1,"content":{"type":"PREC","value":2,"content":{"type":"STRING","value":"a"}}}}}}`, "nested lexical PREC unsupported"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			grammar, output := filepath.Join(dir, "grammar.json"), filepath.Join(dir, "tables.go")
			if err := os.WriteFile(grammar, []byte(tc.grammar), 0o600); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			err := run(context.Background(), []string{"-grammar", grammar, "-out", output}, &stdout, &stderr)
			if err == nil || !strings.Contains(err.Error(), tc.diagnostic) {
				t.Fatalf("got %v, want diagnostic containing %q", err, tc.diagnostic)
			}
			if _, err := os.Stat(output); !os.IsNotExist(err) {
				t.Fatalf("unsupported grammar produced an artifact or unexpected error: %v", err)
			}
		})
	}
}
