// Package files selects formatter inputs and provides guarded file snapshots.
package files

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"prettiest/internal/languages"
)

// Entry is one selected input or one input-selection result. Excluded entries
// identify explicit operands skipped by the built-in exclusions; Err records
// an error that did not prevent other operands from being selected.
type Entry struct {
	Path     string
	Excluded bool
	Err      error
}

// Excluded checks lexical path segments relative to the working directory.
// Virtual stdin paths use the same context, without resolving symbolic links.
func Excluded(path string) bool {
	clean := filepath.Clean(filepath.FromSlash(path))
	if absolute, err := filepath.Abs(clean); err == nil {
		clean = absolute
	}
	for _, segment := range strings.Split(filepath.ToSlash(clean), "/") {
		if excludedName(segment) {
			return true
		}
	}
	return false
}

func excludedName(name string) bool {
	return name == ".git" || name == "node_modules"
}

// Expand resolves inputs into a slice, preserving operand order and lexical
// directory order. Explicit files are retained regardless of extension.
func Expand(ctx context.Context, operands []string, force bool) ([]Entry, error) {
	entries := make([]Entry, 0, len(operands))
	err := Walk(ctx, operands, force, "", func(entry Entry) bool {
		entries = append(entries, entry)
		return true
	})
	return entries, err
}

// Walk streams selected inputs in operand order and lexical directory order.
// language filters files discovered under directories; explicit files remain
// selected regardless of extension. Returning false stops without an error.
func Walk(ctx context.Context, operands []string, force bool, language string, visit func(Entry) bool) error {
	if ctx == nil {
		return fmt.Errorf("expand inputs: nil context")
	}
	if visit == nil {
		return fmt.Errorf("expand inputs: missing input visitor")
	}
	if language != "" {
		if _, ok := languages.ResolveDiscoveredFormatting(language, ""); !ok {
			return fmt.Errorf("unsupported input language %q", language)
		}
	}

	// WalkDir visits every lexical path once. A single operand needs no
	// path history, including when a JSON workspace contains many files.
	var seen map[string]struct{}
	if len(operands) > 1 {
		seen = make(map[string]struct{})
	}
	add := func(entry Entry) error {
		key, err := cleanAbs(entry.Path)
		if err != nil && entry.Err == nil {
			entry.Err = fmt.Errorf("resolve path %q: %w", entry.Path, err)
		}
		if err == nil && seen != nil {
			if _, duplicate := seen[key]; duplicate {
				return nil
			}
			seen[key] = struct{}{}
		}
		if !visit(entry) {
			return errStopWalk
		}
		return nil
	}

	for _, operand := range operands {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := walkOperand(ctx, operand, force, language, add)
		if errors.Is(err, errStopWalk) {
			return ctx.Err()
		}
		if err != nil {
			return err
		}
	}
	return ctx.Err()
}

var errStopWalk = errors.New("stop walking selected inputs")

func walkOperand(ctx context.Context, path string, force bool, language string, add func(Entry) error) error {
	if !force && Excluded(path) {
		return add(Entry{Path: path, Excluded: true})
	}
	info, err := os.Lstat(path)
	if canceled := ctx.Err(); canceled != nil {
		return canceled
	}
	if err != nil {
		return add(Entry{Path: path, Err: pathError(path, "inspect input", err)})
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Stat(path)
		if canceled := ctx.Err(); canceled != nil {
			return canceled
		}
		if err == nil && target.IsDir() {
			return add(Entry{Path: path, Err: fmt.Errorf("%q: refusing to traverse symbolic-link directory", path)})
		}
	}
	if !info.IsDir() {
		return add(Entry{Path: path})
	}
	root := filepath.Clean(path)
	return filepath.WalkDir(root, func(path string, item fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !force && path != root && excludedName(filepath.Base(path)) {
			if item != nil && item.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if walkErr != nil {
			return add(Entry{Path: path, Err: pathError(path, "scan input", walkErr)})
		}
		if item.IsDir() {
			if !force && (language == "" || language == "python") && pythonEnvironmentDir(path, item.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		selected, supported := languages.ResolveDiscoveredFormatting("", path)
		if !supported || (language != "" && selected != language) {
			return nil
		}
		// WalkDir does not descend through links, even with a source suffix.
		if item.Type()&os.ModeSymlink != 0 {
			target, err := os.Stat(path)
			if err == nil && target.IsDir() {
				return add(Entry{Path: path, Err: fmt.Errorf("%q: refusing to traverse symbolic-link directory", path)})
			}
		}
		return add(Entry{Path: path})
	})
}

// Directory discovery skips interpreter installations unless forced.
func pythonEnvironmentDir(path, name string) bool {
	if name == ".venv" || name == "__pycache__" {
		return true
	}
	marker, err := os.Lstat(filepath.Join(path, "pyvenv.cfg"))
	return err == nil && marker.Mode().IsRegular()
}

func cleanAbs(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}

func pathError(path, action string, err error) error {
	return fmt.Errorf("%q: %s: %w", path, action, err)
}
