package files

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestExcludedUsesLexicalPathSegments(t *testing.T) {
	root := t.TempDir()

	tests := []struct {
		path string
		want bool
	}{
		{path: filepath.Join(root, ".git", "config"), want: true},
		{path: filepath.Join(root, "node_modules", "pkg", "index.js"), want: true},
		{path: filepath.Join(root, "my-node_modules", "index.js"), want: false},
		{path: filepath.Join(root, "project.git", "config"), want: false},
	}

	for _, test := range tests {
		if got := Excluded(test.path); got != test.want {
			t.Errorf("Excluded(%q) = %t, want %t", test.path, got, test.want)
		}
	}
}

func TestExpandDirectorySelectionIsSortedAndSkipsBuiltInExclusions(t *testing.T) {
	root := t.TempDir()
	files := []string{
		filepath.Join(root, "z.json"),
		filepath.Join(root, "a.json"),
		filepath.Join(root, "sub", "b.json"),
		filepath.Join(root, "sub", "notes.txt"),
		filepath.Join(root, ".git", "config.json"),
		filepath.Join(root, "node_modules", "pkg", "package.json"),
	}
	for _, path := range files {
		writeTestFile(t, path, "{}", 0o600)
	}

	entries, err := Expand(context.Background(), []string{root}, false)
	if err != nil {
		t.Fatalf("Expand() error = %v", err)
	}

	got := entryPaths(entries)
	want := []string{
		filepath.Join(root, "a.json"),
		filepath.Join(root, "sub", "b.json"),
		filepath.Join(root, "z.json"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Expand() paths = %#v, want %#v", got, want)
	}
	for _, entry := range entries {
		if entry.Err != nil || entry.Excluded {
			t.Errorf("Expand() entry = %+v, want selected file without error", entry)
		}
	}
}

func TestExpandExplicitFilesAndForceOverride(t *testing.T) {
	root := t.TempDir()
	note := filepath.Join(root, "notes.txt")
	excluded := filepath.Join(root, ".git", "config.json")
	writeTestFile(t, note, "text", 0o600)
	writeTestFile(t, excluded, "{}", 0o600)

	t.Run("explicit file retains its extension override", func(t *testing.T) {
		entries, err := Expand(context.Background(), []string{note}, false)
		if err != nil {
			t.Fatalf("Expand() error = %v", err)
		}
		if got, want := entryPaths(entries), []string{note}; !reflect.DeepEqual(got, want) {
			t.Fatalf("Expand() paths = %#v, want %#v", got, want)
		}
	})

	t.Run("explicit excluded file is skipped unless force is set", func(t *testing.T) {
		entries, err := Expand(context.Background(), []string{excluded}, false)
		if err != nil {
			t.Fatalf("Expand() error = %v", err)
		}
		if len(entries) != 1 || entries[0].Path != excluded || !entries[0].Excluded || entries[0].Err != nil {
			t.Fatalf("Expand() entries = %+v, want one excluded entry for %q", entries, excluded)
		}

		entries, err = Expand(context.Background(), []string{excluded}, true)
		if err != nil {
			t.Fatalf("Expand(force) error = %v", err)
		}
		if len(entries) != 1 || entries[0].Path != excluded || entries[0].Excluded || entries[0].Err != nil {
			t.Fatalf("Expand(force) entries = %+v, want one selected entry for %q", entries, excluded)
		}
	})
}

func TestExpandDoesNotFollowSymlinkDirectories(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "inputs")
	target := filepath.Join(parent, "target")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	targetFile := filepath.Join(target, "inside.json")
	writeTestFile(t, targetFile, "{}", 0o600)
	link := filepath.Join(root, "directory.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("create symlink directory: %v", err)
	}

	entries, err := Expand(context.Background(), []string{root}, false)
	if err != nil {
		t.Fatalf("Expand() error = %v", err)
	}
	if len(entries) != 1 || entries[0].Path != link || entries[0].Err == nil {
		t.Fatalf("Expand() entries = %+v, want one error for JSON-named symlink directory", entries)
	}
	if !strings.Contains(entries[0].Err.Error(), "refusing to traverse symbolic-link directory") {
		t.Errorf("symlink directory error = %v, want refusal to traverse", entries[0].Err)
	}
	if strings.Contains(strings.Join(entryPaths(entries), "\n"), targetFile) {
		t.Fatalf("Expand() followed symlink directory and selected %q", targetFile)
	}
}

func TestReadEnforcesByteLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "input.json")
	writeTestFile(t, path, "12345", 0o600)

	snapshot, err := Read(context.Background(), path, 5)
	if err != nil {
		t.Fatalf("Read() at exact limit error = %v", err)
	}
	if got, want := snapshot.Source(), "12345"; got != want {
		t.Fatalf("Read().Source() = %q, want %q", got, want)
	}

	if _, err := Read(context.Background(), path, 4); err == nil {
		t.Fatal("Read() above limit succeeded, want an error")
	}
}

func TestReadRejectsCanceledContext(t *testing.T) {
	path := filepath.Join(t.TempDir(), "input.json")
	writeTestFile(t, path, "{}", 0o600)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Read(ctx, path, 10); !errors.Is(err, context.Canceled) {
		t.Fatalf("Read() error = %v, want context.Canceled", err)
	}
}

func TestReadRejectsNonRegularFile(t *testing.T) {
	directory := t.TempDir()
	if _, err := Read(context.Background(), directory, 10); err == nil {
		t.Fatal("Read() directory succeeded, want a non-regular-file error")
	}
}

func TestWritePreservesModeAndAtomicallyReplacesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "input.json")
	writeTestFile(t, path, "original", 0o640)
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := Read(context.Background(), path, 100)
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}

	if err := Write(context.Background(), snapshot, "formatted"); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(contents), "formatted"; got != want {
		t.Fatalf("file contents = %q, want %q", got, want)
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := after.Mode().Perm(), os.FileMode(0o640); got != want {
		t.Errorf("file mode = %#o, want %#o", got, want)
	}
	if os.SameFile(before, after) {
		t.Error("Write() retained the original file identity, want atomic replacement")
	}
	assertNoWriteTemporaries(t, filepath.Dir(path))
}

func TestWriteRefusesSymlinkForChangedAndUnchangedContent(t *testing.T) {
	for _, formatted := range []string{"formatted", "original"} {
		t.Run(map[bool]string{true: "changed", false: "unchanged"}[formatted != "original"], func(t *testing.T) {
			directory := t.TempDir()
			target := filepath.Join(directory, "target.json")
			link := filepath.Join(directory, "link.json")
			writeTestFile(t, target, "original", 0o600)
			if err := os.Symlink(target, link); err != nil {
				t.Fatalf("create symlink: %v", err)
			}
			snapshot, err := Read(context.Background(), link, 100)
			if err != nil {
				t.Fatalf("Read() symlink error = %v", err)
			}

			err = Write(context.Background(), snapshot, formatted)
			if err == nil || !strings.Contains(err.Error(), "symbolic link") {
				t.Fatalf("Write() error = %v, want symbolic-link refusal", err)
			}
			if contents := readTestFile(t, target); contents != "original" {
				t.Errorf("symlink target contents = %q, want original contents", contents)
			}
			if linkTarget, err := os.Readlink(link); err != nil || linkTarget != target {
				t.Errorf("symlink target = %q, error = %v; want %q", linkTarget, err, target)
			}
			assertNoWriteTemporaries(t, directory)
		})
	}
}

func TestWriteRejectsChangedSnapshotAndCleansTemporaryFile(t *testing.T) {
	tests := []struct {
		name       string
		change     func(t *testing.T, path string)
		wantSource string
		wantMode   os.FileMode
	}{
		{
			name: "identity",
			change: func(t *testing.T, path string) {
				replacement := path + ".replacement"
				writeTestFile(t, replacement, "retained", 0o600)
				if err := os.Rename(replacement, path); err != nil {
					t.Fatalf("replace source identity: %v", err)
				}
			},
			wantSource: "retained",
			wantMode:   0o600,
		},
		{
			name: "content",
			change: func(t *testing.T, path string) {
				writeTestFile(t, path, "changed!", 0o600)
			},
			wantSource: "changed!",
			wantMode:   0o600,
		},
		{
			name: "mode",
			change: func(t *testing.T, path string) {
				if err := os.Chmod(path, 0o644); err != nil {
					t.Fatalf("change source mode: %v", err)
				}
			},
			wantSource: "original",
			wantMode:   0o644,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			directory := t.TempDir()
			path := filepath.Join(directory, "input.json")
			writeTestFile(t, path, "original", 0o600)
			snapshot, err := Read(context.Background(), path, 100)
			if err != nil {
				t.Fatalf("Read() error = %v", err)
			}
			test.change(t, path)

			if err := Write(context.Background(), snapshot, "formatted"); err == nil {
				t.Fatal("Write() succeeded after the snapshotted file changed")
			}
			if got := readTestFile(t, path); got != test.wantSource {
				t.Errorf("file contents = %q, want retained contents %q", got, test.wantSource)
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if got := info.Mode().Perm(); got != test.wantMode {
				t.Errorf("file mode = %#o, want retained mode %#o", got, test.wantMode)
			}
			assertNoWriteTemporaries(t, directory)
		})
	}
}

func TestWriteRejectsCanceledContextWithoutChangingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "input.json")
	writeTestFile(t, path, "original", 0o600)
	snapshot, err := Read(context.Background(), path, 100)
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Write(ctx, snapshot, "formatted"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Write() error = %v, want context.Canceled", err)
	}
	if got := readTestFile(t, path); got != "original" {
		t.Errorf("file contents = %q, want original contents", got)
	}
	assertNoWriteTemporaries(t, filepath.Dir(path))
}

func writeTestFile(t *testing.T, path, contents string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(contents)
}

func entryPaths(entries []Entry) []string {
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		paths = append(paths, entry.Path)
	}
	return paths
}

func assertNoWriteTemporaries(t *testing.T, directory string) {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".prettiest-") {
			t.Errorf("temporary write file %q remains after operation", entry.Name())
		}
	}
}
