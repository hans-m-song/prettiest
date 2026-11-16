package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"prettiest/internal/syntax"
)

func TestInspectJSONFromStdinAndFile(t *testing.T) {
	const source = "{\"a\":1,\"a\":null}\n"
	path := filepath.Join(t.TempDir(), "input.json")
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"inspect", "--language", "json", "--json"}, {"inspect", "--json", path}} {
		var stdout, stderr bytes.Buffer
		if code := run(context.Background(), args, strings.NewReader(source), &stdout, &stderr); code != 0 || stderr.Len() != 0 {
			t.Fatalf("inspect %v: exit %d, stderr %q", args, code, stderr.String())
		}
		var dump struct {
			Source string
			Root   int
			Nodes  []syntax.Node
		}
		if err := json.Unmarshal(stdout.Bytes(), &dump); err != nil {
			t.Fatalf("invalid JSON dump: %v", err)
		}
		if dump.Source != source || dump.Root < 0 || dump.Root >= len(dump.Nodes) || dump.Nodes[dump.Root].Type != "document" {
			t.Fatal("dump lost source or root")
		}
		pairs := 0
		for _, n := range dump.Nodes {
			if n.Type == "pair" {
				pairs++
			}
		}
		if pairs != 2 {
			t.Fatalf("got %d pairs, want both duplicate members", pairs)
		}
	}
}

func TestInspectMalformedInputEmitsNoDump(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"inspect", "--language", "json"}, strings.NewReader("[1 2]"), &stdout, &stderr)
	if code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "recovery not implemented in B01") {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestInspectTextShowsFields(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"inspect", "--language", "json"}, strings.NewReader(`{"a":1,"a":null}`), &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("exit=%d stderr=%q", code, stderr.String())
	}
	for _, label := range []string{"document", "key: string", "value: number", "value: null"} {
		if !strings.Contains(stdout.String(), label) {
			t.Fatalf("text dump lacks %q: %s", label, stdout.String())
		}
	}
}
