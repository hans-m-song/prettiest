// Package files selects formatter inputs and provides guarded file snapshots.
package files

import (
	"context"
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
		if segment == ".git" || segment == "node_modules" {
			return true
		}
	}
	return false
}

// Expand resolves file and directory operands. Explicit files are retained
// regardless of extension; directory traversal selects built-in formatter inputs and
// follows filepath.WalkDir's lexical order. Errors for one operand or path are
// returned on its Entry so independent inputs can continue.
func Expand(ctx context.Context, operands []string, force bool) ([]Entry, error) {
	if ctx == nil {
		return nil, fmt.Errorf("expand inputs: nil context")
	}

	entries := make([]Entry, 0, len(operands))
	seen := make(map[string]struct{})
	add := func(entry Entry) {
		key, err := cleanAbs(entry.Path)
		if err != nil {
			if entry.Err == nil {
				entry.Err = fmt.Errorf("resolve path %q: %w", entry.Path, err)
			}
		} else {
			if _, ok := seen[key]; ok {
				return
			}
			seen[key] = struct{}{}
		}
		entries = append(entries, entry)
	}

	for _, operand := range operands {
		if err := ctx.Err(); err != nil {
			return entries, err
		}
		if !force && Excluded(operand) {
			add(Entry{Path: operand, Excluded: true})
			continue
		}

		info, err := os.Lstat(operand)
		if canceled := ctx.Err(); canceled != nil {
			return entries, canceled
		}
		if err != nil {
			add(Entry{Path: operand, Err: pathError(operand, "inspect input", err)})
			continue
		}

		if info.Mode()&os.ModeSymlink != 0 {
			target, statErr := os.Stat(operand)
			if canceled := ctx.Err(); canceled != nil {
				return entries, canceled
			}
			if statErr == nil && target.IsDir() {
				add(Entry{Path: operand, Err: fmt.Errorf("%q: refusing to traverse symbolic-link directory", operand)})
				continue
			}
			add(Entry{Path: operand})
			continue
		}

		if !info.IsDir() {
			add(Entry{Path: operand})
			continue
		}

		if err := expandDirectory(ctx, operand, force, add); err != nil {
			return entries, err
		}
	}

	if err := ctx.Err(); err != nil {
		return entries, err
	}
	return entries, nil
}

func expandDirectory(ctx context.Context, root string, force bool, add func(Entry)) error {
	err := filepath.WalkDir(filepath.Clean(root), func(path string, item fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !force && Excluded(path) {
			if item != nil && item.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if walkErr != nil {
			add(Entry{Path: path, Err: pathError(path, "scan input", walkErr)})
			return nil
		}
		if item == nil || item.IsDir() {
			return nil
		}
		if _, supported := languages.ResolveFormatting("", path); !supported {
			return nil
		}

		// WalkDir does not follow links. A source-named link to a directory is
		// not a file input, so keep it out of the selected file list.
		if item.Type()&os.ModeSymlink != 0 {
			target, err := os.Stat(path)
			if err == nil && target.IsDir() {
				add(Entry{Path: path, Err: fmt.Errorf("%q: refusing to traverse symbolic-link directory", path)})
				return nil
			}
		}
		add(Entry{Path: path})
		return nil
	})
	if err := ctx.Err(); err != nil {
		return err
	}
	if err != nil {
		add(Entry{Path: root, Err: pathError(root, "scan input", err)})
	}
	return nil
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
