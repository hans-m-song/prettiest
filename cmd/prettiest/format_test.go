package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFormatStdinUsesVirtualFilepathWithoutReadingIt(t *testing.T) {
	virtualPath := filepath.Join(t.TempDir(), "virtual.json")
	input := []byte(`{"from":"stdin"}`)

	code, stdout, stderr := formatTestRun([]string{"format", "--stdin-filepath", virtualPath}, input)
	if code != 1 || !bytes.Equal(stdout, []byte("{ \"from\": \"stdin\" }\n")) || len(stderr) != 0 {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if _, err := os.Stat(virtualPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("virtual input path was created or became readable: err=%v", err)
	}

	const excludedPath = "node_modules/virtual.json"
	code, stdout, stderr = formatTestRun([]string{"format", "--stdin-filepath", excludedPath}, input)
	if code != 0 || !bytes.Equal(stdout, input) {
		t.Fatalf("excluded stdin: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if bytes.Contains(stderr, []byte("needs formatting")) {
		t.Fatalf("excluded stdin was checked as a file: stderr=%q", stderr)
	}
}

func TestFormatFileToStdoutLeavesFileUnchanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "input.json")
	input := []byte(`{"a":1}`)
	formatTestWriteFile(t, path, input, 0o640)

	code, stdout, stderr := formatTestRun([]string{"format", path}, nil)
	if code != 1 || !bytes.Equal(stdout, []byte("{ \"a\": 1 }\n")) || len(stderr) != 0 {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if got := formatTestReadFile(t, path); !bytes.Equal(got, input) {
		t.Fatalf("stdout formatting changed file bytes: got %q, want %q", got, input)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o640 {
		t.Fatalf("stdout formatting changed file mode: got %#o, want %#o", got, 0o640)
	}
}

func TestFormatWriteRoundTripPreservesMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "input.json")
	input := []byte(`{"a":1}`)
	formatTestWriteFile(t, path, input, 0o640)

	code, stdout, stderr := formatTestRun([]string{"format", path}, nil)
	if code != 1 || !bytes.Equal(stdout, []byte("{ \"a\": 1 }\n")) || len(stderr) != 0 {
		t.Fatalf("initial report-only format: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if got := formatTestReadFile(t, path); !bytes.Equal(got, input) {
		t.Fatalf("report-only format changed file bytes: got %q, want %q", got, input)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o640 {
		t.Fatalf("report-only format changed file mode: got %#o, want %#o", got, 0o640)
	}

	code, stdout, stderr = formatTestRun([]string{"format", "--write", path}, nil)
	if code != 0 || len(stdout) != 0 || !bytes.Contains(stderr, []byte("formatted")) {
		t.Fatalf("write: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	const want = "{ \"a\": 1 }\n"
	if got := formatTestReadFile(t, path); string(got) != want {
		t.Fatalf("written bytes=%q, want %q", got, want)
	}
	info, err = os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o640 {
		t.Fatalf("written mode=%#o, want %#o", got, 0o640)
	}

	code, stdout, stderr = formatTestRun([]string{"format", path}, nil)
	if code != 0 || !bytes.Equal(stdout, []byte(want)) || len(stderr) != 0 {
		t.Fatalf("report-only format after write: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestMalformedFormatPreservesOutputAndWriteDoesNotChangeFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "malformed.json")
	input := []byte(`{"a":1`)
	formatTestWriteFile(t, path, input, 0o640)

	code, stdout, stderr := formatTestRun([]string{"format", path}, nil)
	if code != 2 || !bytes.Equal(stdout, input) || !bytes.Contains(stderr, []byte("missing-syntax")) {
		t.Fatalf("stdout formatting malformed input: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	code, stdout, stderr = formatTestRun([]string{"format", "--write", path}, nil)
	if code != 2 || len(stdout) != 0 || !bytes.Contains(stderr, []byte("missing-syntax")) {
		t.Fatalf("write malformed input: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if got := formatTestReadFile(t, path); !bytes.Equal(got, input) {
		t.Fatalf("malformed file changed: got %q, want %q", got, input)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o640 {
		t.Fatalf("malformed file mode=%#o, want %#o", got, 0o640)
	}
}

func TestFormatBatchContinuesAndReturnsHighestStatus(t *testing.T) {
	directory := t.TempDir()
	malformedPath := filepath.Join(directory, "a-malformed.json")
	needsFormatPath := filepath.Join(directory, "b-needs-formatting.json")
	malformed := []byte(`{"a":1`)
	needsFormat := []byte(`{"b":2}`)
	formatTestWriteFile(t, malformedPath, malformed, 0o600)
	formatTestWriteFile(t, needsFormatPath, needsFormat, 0o600)

	code, stdout, stderr := formatTestRun([]string{"format", malformedPath, needsFormatPath}, nil)
	if code != 2 || len(stdout) != 0 || !bytes.Contains(stderr, []byte(malformedPath)) || !bytes.Contains(stderr, []byte("missing-syntax")) || !bytes.Contains(stderr, []byte(needsFormatPath)) || !bytes.Contains(stderr, []byte("needs formatting")) {
		t.Fatalf("report-only batch: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if got := formatTestReadFile(t, malformedPath); !bytes.Equal(got, malformed) {
		t.Fatalf("report-only batch changed malformed file: got %q, want %q", got, malformed)
	}
	if got := formatTestReadFile(t, needsFormatPath); !bytes.Equal(got, needsFormat) {
		t.Fatalf("report-only batch changed unformatted file: got %q, want %q", got, needsFormat)
	}

	code, stdout, stderr = formatTestRun([]string{"format", "--write", malformedPath, needsFormatPath}, nil)
	if code != 2 || len(stdout) != 0 || !bytes.Contains(stderr, []byte("missing-syntax")) || !bytes.Contains(stderr, []byte("formatted")) {
		t.Fatalf("batch write: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if got := formatTestReadFile(t, malformedPath); !bytes.Equal(got, malformed) {
		t.Fatalf("batch write changed malformed file: got %q, want %q", got, malformed)
	}
	if got, want := string(formatTestReadFile(t, needsFormatPath)), "{ \"b\": 2 }\n"; got != want {
		t.Fatalf("valid batch member bytes=%q, want %q", got, want)
	}
}

func TestFormatBuiltInExclusionsCanBeForced(t *testing.T) {
	for _, directory := range []string{".git", "node_modules"} {
		t.Run(directory, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), directory, "excluded.json")
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			formatTestWriteFile(t, path, []byte(`{"a":1}`), 0o600)

			code, stdout, stderr := formatTestRun([]string{"format", path}, nil)
			if code != 0 || !bytes.Equal(stdout, []byte(`{"a":1}`)) {
				t.Fatalf("excluded stdout: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
			code, stdout, stderr = formatTestRun([]string{"format", "--write", path}, nil)
			if code != 0 || len(stdout) != 0 {
				t.Fatalf("excluded write: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
			if got := formatTestReadFile(t, path); string(got) != `{"a":1}` {
				t.Fatalf("excluded file changed: %q", got)
			}

			code, stdout, stderr = formatTestRun([]string{"format", "--write", "--force", path}, nil)
			if code != 0 || len(stdout) != 0 {
				t.Fatalf("forced write: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
			if got, want := string(formatTestReadFile(t, path)), "{ \"a\": 1 }\n"; got != want {
				t.Fatalf("forced file bytes=%q, want %q", got, want)
			}
		})
	}
}

func TestFormatReportOnlyBatchesJSONAndGoWithoutWriting(t *testing.T) {
	for _, test := range []struct {
		name string
		args func(directory, jsonPath, goPath string) []string
	}{
		{
			name: "directory",
			args: func(directory, _, _ string) []string { return []string{"format", directory} },
		},
		{
			name: "multiple files",
			args: func(_, jsonPath, goPath string) []string { return []string{"format", jsonPath, goPath} },
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			directory := t.TempDir()
			jsonPath := filepath.Join(directory, "input.json")
			goPath := filepath.Join(directory, "input.go")
			jsonSource := []byte(`{"json":1}`)
			goSource := []byte("package example\nfunc Value()int{return 1}\n")
			formatTestWriteFile(t, jsonPath, jsonSource, 0o640)
			formatTestWriteFile(t, goPath, goSource, 0o600)

			code, stdout, stderr := formatTestRun(test.args(directory, jsonPath, goPath), nil)
			if code != 1 || len(stdout) != 0 {
				t.Fatalf("exit=%d stdout=%q stderr=%q, want status 1 and empty stdout", code, stdout, stderr)
			}
			for _, path := range []string{jsonPath, goPath} {
				wantReport := []byte(fmt.Sprintf("%q needs formatting\n", path))
				if !bytes.Contains(stderr, wantReport) {
					t.Errorf("stderr=%q, want report %q", stderr, wantReport)
				}
			}
			if got := formatTestReadFile(t, jsonPath); !bytes.Equal(got, jsonSource) {
				t.Errorf("JSON source changed: got %q, want %q", got, jsonSource)
			}
			if got := formatTestReadFile(t, goPath); !bytes.Equal(got, goSource) {
				t.Errorf("Go source changed: got %q, want %q", got, goSource)
			}
		})
	}
}

func TestFormatRelativePathsInsideNodeModulesHonorForce(t *testing.T) {
	workingDirectory := filepath.Join(t.TempDir(), "node_modules", "project")
	if err := os.MkdirAll(workingDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(workingDirectory, "relative.json")
	input := []byte(`{"a":1}`)
	formatTestWriteFile(t, path, input, 0o600)
	// This test changes process CWD, so it must not run in parallel.
	t.Chdir(workingDirectory)

	for _, operand := range []string{"relative.json", "."} {
		code, stdout, stderr := formatTestRun([]string{"format", "--write", operand}, nil)
		if code != 0 || len(stdout) != 0 {
			t.Fatalf("excluded relative operand %q: exit=%d stdout=%q stderr=%q", operand, code, stdout, stderr)
		}
		if got := formatTestReadFile(t, path); !bytes.Equal(got, input) {
			t.Fatalf("excluded operand %q changed file: got %q, want %q", operand, got, input)
		}
	}

	code, stdout, stderr := formatTestRun([]string{"format", "--write", "--force", "."}, nil)
	if code != 0 || len(stdout) != 0 {
		t.Fatalf("forced relative directory: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if got, want := string(formatTestReadFile(t, path)), "{ \"a\": 1 }\n"; got != want {
		t.Fatalf("forced relative file bytes=%q, want %q", got, want)
	}
}

func TestFormatWriteRefusesUnchangedSymlink(t *testing.T) {
	directory := t.TempDir()
	target := filepath.Join(directory, "target.json")
	link := filepath.Join(directory, "link.json")
	input := []byte("{\"a\": 1}\n")
	formatTestWriteFile(t, target, input, 0o600)
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := formatTestRun([]string{"format", "--write", link}, nil)
	if code != 2 || len(stdout) != 0 || !bytes.Contains(stderr, []byte("symbolic link")) {
		t.Fatalf("symlink write: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if got := formatTestReadFile(t, target); !bytes.Equal(got, input) {
		t.Fatalf("symlink target changed: got %q, want %q", got, input)
	}
	info, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("write replaced the symlink")
	}
}

func TestFormatUnsupportedAndUsageErrorsReturnTwo(t *testing.T) {
	unsupportedPath := filepath.Join(t.TempDir(), "input.txt")
	formatTestWriteFile(t, unsupportedPath, []byte("not JSON"), 0o600)
	for _, test := range []struct {
		name string
		args []string
		want string
	}{
		{name: "unknown command", args: []string{"unknown"}, want: "unknown command"},
		{name: "unsupported language", args: []string{"format", "--language", "unsupported"}, want: "unsupported formatting language"},
		{name: "unsupported extension", args: []string{"format", unsupportedPath}, want: "unsupported input"},
		{name: "write without operands", args: []string{"format", "--write"}, want: "requires file or directory operands"},
		{name: "removed check command", args: []string{"check"}, want: "unknown command"},
		{name: "removed check flag", args: []string{"format", "--check"}, want: "flag provided but not defined"},
	} {
		t.Run(test.name, func(t *testing.T) {
			code, stdout, stderr := formatTestRun(test.args, nil)
			if code != 2 || len(stdout) != 0 || !bytes.Contains(stderr, []byte(test.want)) {
				t.Fatalf("exit=%d stdout=%q stderr=%q, want diagnostic %q", code, stdout, stderr, test.want)
			}
		})
	}
}

type formatTestErrorWriter struct{}

func (formatTestErrorWriter) Write([]byte) (int, error) { return 0, errors.New("output failed") }

func TestFormatOutputWriterFailuresReturnTwo(t *testing.T) {
	t.Run("stdout", func(t *testing.T) {
		var stderr bytes.Buffer
		code := run(context.Background(), []string{"format", "--language", "json"}, bytes.NewReader([]byte(`{"a":1}`)), formatTestErrorWriter{}, &stderr)
		if code != 2 || !strings.Contains(stderr.String(), "output failed") {
			t.Fatalf("exit=%d stderr=%q", code, stderr.String())
		}
	})

	t.Run("stderr", func(t *testing.T) {
		directory := t.TempDir()
		path := filepath.Join(directory, "input.json")
		formatTestWriteFile(t, path, []byte(`{"a":1}`), 0o600)
		var stdout bytes.Buffer
		code := run(context.Background(), []string{"format", directory}, bytes.NewReader(nil), &stdout, formatTestErrorWriter{})
		if code != 2 || stdout.Len() != 0 {
			t.Fatalf("exit=%d stdout=%q", code, stdout.String())
		}
	})
}

func TestFormatCancellationEmitsNoResult(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var stdout, stderr bytes.Buffer

	code := run(ctx, []string{"format", "--language", "json"}, bytes.NewReader([]byte(`{"a":1}`)), &stdout, &stderr)
	if code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "context canceled") {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func formatTestRun(args []string, input []byte) (int, []byte, []byte) {
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), args, bytes.NewReader(input), &stdout, &stderr)
	return code, stdout.Bytes(), stderr.Bytes()
}

func formatTestWriteFile(t *testing.T, path string, contents []byte, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, contents, mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func formatTestReadFile(t *testing.T, path string) []byte {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return contents
}

func TestMalformedLanguageWritesPreserveOriginalBytes(t *testing.T) {
	for _, tt := range []struct{ path, source string }{
		{"main.ts", "const n: number = ;\n"},
		{"main.toml", "port = 1\nport = 2\n"},
		{"main.py", "def broken():\n"},
		{"main.swift", "let x: = 1\n"},
	} {
		t.Run(tt.path, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tt.path)
			source := []byte(tt.source)
			formatTestWriteFile(t, path, source, 0o640)
			code, stdout, stderr := formatTestRun([]string{"format", "--write", path}, nil)
			if code != 2 || len(stdout) != 0 || len(stderr) == 0 {
				t.Fatalf("format --write exit=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
			if got := formatTestReadFile(t, path); !bytes.Equal(got, source) {
				t.Fatalf("got %q, want original %q", got, source)
			}
		})
	}
}
