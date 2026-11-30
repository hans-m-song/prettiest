package lint

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func resolveProjectRoot(path string) (string, error) {
	root, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", fmt.Errorf("could not resolve project root: %w", err)
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return "", errors.New("project root must be an existing directory")
	}
	return root, nil
}

func resolveProjectPath(root, path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	if !pathWithin(root, resolved) {
		return "", fmt.Errorf("%q resolves outside the project root", path)
	}
	return resolved, nil
}

// Find the first named regular file in the canonical ancestors, retaining its
// entry path so providers interpret paths relative to the discovery directory.
func findProjectFile(root, start string, names ...string) (string, error) {
	for dir := start; pathWithin(root, dir); dir = filepath.Dir(dir) {
		for _, name := range names {
			path := filepath.Join(dir, name)
			resolved, err := resolveProjectPath(root, path)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return "", err
			}
			info, err := os.Stat(resolved)
			if err != nil {
				return "", err
			}
			if info.Mode().IsRegular() {
				return path, nil
			}
			if !info.IsDir() {
				return "", fmt.Errorf("%q must be a regular file", path)
			}
		}
		if dir == root {
			break
		}
	}
	return "", nil
}

func pathWithin(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	if err != nil || filepath.IsAbs(relative) {
		return false
	}
	return relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}
