package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"prettiest/internal/parse"
	"prettiest/internal/syntax"
)

type inspectionDump struct {
	Source            string
	SourceBytesBase64 string
	Root              int
	Nodes             []syntax.Node
	Complete          bool
	Diagnostics       []parse.Diagnostic
}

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
		var dump inspectionDump
		if err := json.Unmarshal(stdout.Bytes(), &dump); err != nil {
			t.Fatalf("invalid JSON dump: %v", err)
		}
		if !dump.Complete || len(dump.Diagnostics) != 0 || dump.Source != source || dump.Root < 0 || dump.Root >= len(dump.Nodes) || dump.Nodes[dump.Root].Type != "document" {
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

func TestInspectMalformedInputEmitsRecoveredTree(t *testing.T) {
	const source = "[1,2\n"
	for _, format := range []string{"text", "json"} {
		t.Run(format, func(t *testing.T) {
			args := []string{"inspect", "--language", "json"}
			if format == "json" {
				args = append(args, "--json")
			}
			var stdout, stderr bytes.Buffer
			code := run(context.Background(), args, strings.NewReader(source), &stdout, &stderr)
			if code != 2 || stdout.Len() == 0 || !strings.Contains(stderr.String(), "missing-syntax") {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
			if format == "text" {
				if !strings.Contains(stdout.String(), `"]" (MISSING) [0:4-0:4] bytes=4:4 ""`) {
					t.Fatalf("missing marker not shown at source boundary: %s", stdout.String())
				}
				return
			}
			var dump inspectionDump
			if err := json.Unmarshal(stdout.Bytes(), &dump); err != nil {
				t.Fatal(err)
			}
			if !dump.Complete || dump.Source != source || len(dump.Diagnostics) != 1 || dump.Root < 0 || dump.Root >= len(dump.Nodes) || !dump.Nodes[dump.Root].HasError {
				t.Fatalf("incomplete recovered dump: %+v", dump)
			}
			diagnostic := dump.Diagnostics[0]
			if diagnostic.Code != "missing-syntax" || diagnostic.StartByte != 4 || diagnostic.EndByte != 4 {
				t.Fatalf("unexpected missing-syntax diagnostic: %+v", diagnostic)
			}
		})
	}
}

func TestInspectInvalidUTF8RetainsExactBytes(t *testing.T) {
	source := []byte("[1,\xff,2]")
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"inspect", "--language", "json", "--json"}, bytes.NewReader(source), &stdout, &stderr)
	if code != 2 || stderr.Len() == 0 {
		t.Fatalf("exit=%d stderr=%q", code, stderr.String())
	}
	var dump inspectionDump
	if err := json.Unmarshal(stdout.Bytes(), &dump); err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(dump.SourceBytesBase64)
	if err != nil || !bytes.Equal(raw, source) || !dump.Complete || len(dump.Diagnostics) == 0 {
		t.Fatalf("byte-preserving dump lost input: bytes=%x err=%v dump=%+v", raw, err, dump)
	}
}

func TestInspectCancellationEmitsNoSuccessfulDump(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var stdout, stderr bytes.Buffer
	code := run(ctx, []string{"inspect", "--language", "json"}, strings.NewReader("[1,2]"), &stdout, &stderr)
	if code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "canceled") {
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
