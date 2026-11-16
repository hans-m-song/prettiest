package textdoc

import (
	"fmt"
	"net/url"
	"path"
	"strings"
	"unicode/utf8"
)

const maxURIBytes = 8 << 10

// Path returns the lexical path context represented by a document URI. It does
// not consult the working directory or filesystem and never resolves symlinks.
func Path(uri string) (string, error) {
	if uri == "" {
		return "", fmt.Errorf("document URI must not be empty")
	}
	if len(uri) > maxURIBytes {
		return "", fmt.Errorf("document URI exceeds %d-byte limit", maxURIBytes)
	}
	if !utf8.ValidString(uri) {
		return "", fmt.Errorf("document URI must be valid UTF-8")
	}
	parsed, err := url.Parse(uri)
	if err != nil {
		return "", fmt.Errorf("parse document URI: %w", err)
	}
	if parsed.Scheme == "" || !parsed.IsAbs() {
		return "", fmt.Errorf("document URI must be absolute")
	}

	if strings.EqualFold(parsed.Scheme, "file") {
		if parsed.Opaque != "" || parsed.User != nil {
			return "", fmt.Errorf("file document URI must have an absolute path and no user information")
		}
		if parsed.Host != "" && !strings.EqualFold(parsed.Host, "localhost") {
			return "", fmt.Errorf("file document URI must not name a remote host")
		}
		if !path.IsAbs(parsed.Path) {
			return "", fmt.Errorf("file document URI must contain an absolute path")
		}
		if strings.IndexByte(parsed.Path, 0) >= 0 {
			return "", fmt.Errorf("file document URI path must not contain NUL")
		}
		return path.Clean(parsed.Path), nil
	}

	contextPath := parsed.Path
	if parsed.Opaque != "" {
		contextPath, err = url.PathUnescape(parsed.Opaque)
		if err != nil {
			return "", fmt.Errorf("decode document URI context: %w", err)
		}
	}
	if !utf8.ValidString(contextPath) {
		return "", fmt.Errorf("document URI context must be valid UTF-8")
	}
	if strings.IndexByte(contextPath, 0) >= 0 {
		return "", fmt.Errorf("document URI context must not contain NUL")
	}
	if contextPath == "" {
		return "/", nil
	}

	return path.Clean("/" + strings.TrimLeft(contextPath, "/")), nil
}
