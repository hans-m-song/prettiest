package files

import (
	"fmt"
	"os"
)

// NewScratchFile creates private staging storage on the supported POSIX
// targets. Remove its directory entry before writing any content so even
// process exit during a write leaves no named copy of the staged input.
func NewScratchFile(pattern string) (*os.File, error) {
	file, err := os.CreateTemp("", pattern)
	if err != nil {
		return nil, err
	}
	if err := os.Remove(file.Name()); err != nil {
		_ = file.Close()
		_ = os.Remove(file.Name())
		return nil, fmt.Errorf("unlink scratch file: %w", err)
	}
	return file, nil
}
