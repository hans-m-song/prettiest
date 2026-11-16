package files

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

const maximumSourceBytes = 64 << 20
const fileReadChunkBytes = 32 << 10
const preservedModeBits = os.ModePerm | os.ModeSetuid | os.ModeSetgid | os.ModeSticky

// Snapshot records the bytes and filesystem identity observed by Read.
type Snapshot struct {
	path        string
	displayPath string
	source      string
	linkInfo    os.FileInfo
	fileInfo    os.FileInfo
	symlink     bool
}

// Source returns the exact input bytes as a string, including invalid UTF-8.
func (snapshot *Snapshot) Source() string {
	if snapshot == nil {
		return ""
	}
	return snapshot.source
}

// Read captures a bounded regular file. A symlink to a regular file may be
// read for stdout or check operations; the snapshot remembers that it was a
// link so Write can refuse to replace it.
func Read(ctx context.Context, path string, maxBytes int) (*Snapshot, error) {
	if ctx == nil {
		return nil, fmt.Errorf("read input: nil context")
	}
	if maxBytes < 0 {
		return nil, fmt.Errorf("read %q: maximum source size must not be negative", path)
	}
	if maxBytes > maximumSourceBytes {
		maxBytes = maximumSourceBytes
	}
	if err := ctx.Err(); err != nil {
		return nil, pathError(path, "read input", err)
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, pathError(path, "resolve input", err)
	}
	linkInfo, targetInfo, symlink, err := inspectRegularPath(absPath, path)
	if err != nil {
		return nil, err
	}
	if targetInfo.Size() > int64(maxBytes) {
		return nil, sourceTooLarge(path, maxBytes)
	}

	file, err := openForRead(absPath)
	if err != nil {
		return nil, pathError(path, "open input", err)
	}
	defer file.Close()

	openedInfo, err := file.Stat()
	if err != nil {
		return nil, pathError(path, "inspect opened input", err)
	}
	if !openedInfo.Mode().IsRegular() {
		return nil, notRegularFile(path, openedInfo.Mode())
	}
	if !os.SameFile(targetInfo, openedInfo) {
		return nil, fileChanged(path, "identity changed while opening")
	}
	if !stableMetadata(targetInfo, openedInfo) {
		return nil, fileChanged(path, "metadata changed while opening")
	}
	if openedInfo.Size() > int64(maxBytes) {
		return nil, sourceTooLarge(path, maxBytes)
	}

	contents, err := readContents(ctx, file, maxBytes, path)
	if err != nil {
		return nil, err
	}
	readInfo, err := file.Stat()
	if err != nil {
		return nil, pathError(path, "inspect input after reading", err)
	}
	if !stableMetadata(openedInfo, readInfo) {
		return nil, fileChanged(path, "metadata changed while reading")
	}

	currentLink, currentTarget, currentSymlink, err := inspectRegularPath(absPath, path)
	if err != nil {
		return nil, err
	}
	if currentSymlink != symlink || !os.SameFile(linkInfo, currentLink) || !stableMetadata(readInfo, currentTarget) {
		return nil, fileChanged(path, "path changed while reading")
	}
	if err := ctx.Err(); err != nil {
		return nil, pathError(path, "read input", err)
	}

	return &Snapshot{
		path:        absPath,
		displayPath: path,
		source:      string(contents),
		linkInfo:    currentLink,
		fileInfo:    readInfo,
		symlink:     symlink,
	}, nil
}

// Write atomically replaces the snapshotted regular file when formatted bytes
// differ. It checks identity, content, regular-file status, and mode just
// before rename. An uncooperative writer can still change the path in the
// small check-to-rename window; this is not a compare-and-swap operation.
func Write(ctx context.Context, snapshot *Snapshot, formatted string) error {
	if ctx == nil {
		return fmt.Errorf("write formatted file: nil context")
	}
	if snapshot == nil {
		return fmt.Errorf("write formatted file: missing source snapshot")
	}
	if err := ctx.Err(); err != nil {
		return pathError(snapshot.displayPath, "write formatted file", err)
	}
	if snapshot.symlink {
		return fmt.Errorf("%q: refusing to write through a symbolic link", snapshot.displayPath)
	}
	if snapshot.path == "" || snapshot.fileInfo == nil {
		return fmt.Errorf("%q: invalid source snapshot", snapshot.displayPath)
	}
	if err := rejectSymlinkTarget(snapshot); err != nil {
		return err
	}
	if formatted == snapshot.source {
		return nil
	}

	directory := filepath.Dir(snapshot.path)
	temporary, err := os.CreateTemp(directory, ".prettiest-*")
	if err != nil {
		return pathError(snapshot.displayPath, "create sibling temporary file", err)
	}
	temporaryPath := temporary.Name()
	closed := false
	renamed := false
	defer func() {
		if !closed {
			_ = temporary.Close()
		}
		if !renamed {
			_ = os.Remove(temporaryPath)
		}
	}()

	if err := writeAll(ctx, temporary, []byte(formatted), snapshot.displayPath); err != nil {
		return err
	}
	if err := temporary.Chmod(chmodMode(snapshot.fileInfo.Mode())); err != nil {
		return pathError(snapshot.displayPath, "preserve file mode on temporary file", err)
	}
	if err := temporary.Sync(); err != nil {
		return pathError(snapshot.displayPath, "sync temporary file", err)
	}
	if err := temporary.Close(); err != nil {
		closed = true
		return pathError(snapshot.displayPath, "close temporary file", err)
	}
	closed = true

	if err := ctx.Err(); err != nil {
		return pathError(snapshot.displayPath, "write formatted file", err)
	}
	if err := verifyUnchanged(ctx, snapshot); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return pathError(snapshot.displayPath, "write formatted file", err)
	}
	if err := os.Rename(temporaryPath, snapshot.path); err != nil {
		return pathError(snapshot.displayPath, "atomically replace file", err)
	}
	renamed = true
	return nil
}

func inspectRegularPath(path, displayPath string) (os.FileInfo, os.FileInfo, bool, error) {
	linkInfo, err := os.Lstat(path)
	if err != nil {
		return nil, nil, false, pathError(displayPath, "inspect input", err)
	}
	symlink := linkInfo.Mode()&os.ModeSymlink != 0
	targetInfo := linkInfo
	if symlink {
		targetInfo, err = os.Stat(path)
		if err != nil {
			return nil, nil, true, pathError(displayPath, "inspect symbolic-link target", err)
		}
	}
	if !targetInfo.Mode().IsRegular() {
		return nil, nil, symlink, notRegularFile(displayPath, targetInfo.Mode())
	}
	return linkInfo, targetInfo, symlink, nil
}

func openForRead(path string) (*os.File, error) {
	// The nonblocking flag also avoids hanging if the path is swapped for a
	// FIFO between the metadata check and open. The file type is rechecked
	// after opening, before any content read.
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}

func readContents(ctx context.Context, file *os.File, maxBytes int, path string) ([]byte, error) {
	contents := make([]byte, 0)
	buffer := make([]byte, fileReadChunkBytes)
	for {
		if err := ctx.Err(); err != nil {
			return nil, pathError(path, "read input", err)
		}
		remaining := maxBytes - len(contents)
		readSize := len(buffer)
		if remaining < readSize {
			readSize = remaining + 1
		}
		if readSize < 1 {
			readSize = 1
		}
		n, err := file.Read(buffer[:readSize])
		if n > remaining {
			return nil, sourceTooLarge(path, maxBytes)
		}
		if n > 0 {
			contents = append(contents, buffer[:n]...)
		}
		if err == io.EOF {
			return contents, nil
		}
		if err != nil {
			return nil, pathError(path, "read input", err)
		}
		if n == 0 {
			return nil, pathError(path, "read input", io.ErrNoProgress)
		}
	}
}

func verifyUnchanged(ctx context.Context, snapshot *Snapshot) error {
	targetInfo, err := os.Lstat(snapshot.path)
	if err != nil {
		return pathError(snapshot.displayPath, "inspect target before replacement", err)
	}
	if targetInfo.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%q: refusing to replace a symbolic link", snapshot.displayPath)
	}
	if !targetInfo.Mode().IsRegular() {
		return replacementChanged(snapshot.displayPath, "target is no longer a regular file")
	}
	if !os.SameFile(snapshot.fileInfo, targetInfo) {
		return replacementChanged(snapshot.displayPath, "file identity changed since it was read")
	}
	if chmodMode(targetInfo.Mode()) != chmodMode(snapshot.fileInfo.Mode()) {
		return replacementChanged(snapshot.displayPath, "file mode changed since it was read")
	}
	if targetInfo.Size() != int64(len(snapshot.source)) {
		return replacementChanged(snapshot.displayPath, "file content changed since it was read")
	}

	file, err := openForRead(snapshot.path)
	if err != nil {
		return pathError(snapshot.displayPath, "reopen input for change check", err)
	}
	defer file.Close()
	openedInfo, err := file.Stat()
	if err != nil {
		return pathError(snapshot.displayPath, "inspect input for change check", err)
	}
	if !openedInfo.Mode().IsRegular() || !os.SameFile(targetInfo, openedInfo) {
		return replacementChanged(snapshot.displayPath, "file identity changed during the change check")
	}
	if !stableMetadata(targetInfo, openedInfo) {
		return replacementChanged(snapshot.displayPath, "file metadata changed during the change check")
	}
	contents, err := readContents(ctx, file, len(snapshot.source), snapshot.displayPath)
	if err != nil {
		return err
	}
	if string(contents) != snapshot.source {
		return replacementChanged(snapshot.displayPath, "file content changed since it was read")
	}
	readInfo, err := file.Stat()
	if err != nil {
		return pathError(snapshot.displayPath, "inspect input after change check", err)
	}
	if !stableMetadata(openedInfo, readInfo) {
		return replacementChanged(snapshot.displayPath, "file changed during the change check")
	}
	currentInfo, err := os.Lstat(snapshot.path)
	if err != nil {
		return pathError(snapshot.displayPath, "recheck target before replacement", err)
	}
	if currentInfo.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%q: refusing to replace a symbolic link", snapshot.displayPath)
	}
	if !currentInfo.Mode().IsRegular() {
		return replacementChanged(snapshot.displayPath, "target is no longer a regular file")
	}
	if !os.SameFile(targetInfo, currentInfo) || !stableMetadata(readInfo, currentInfo) {
		return replacementChanged(snapshot.displayPath, "file changed during the change check")
	}
	return ctx.Err()
}

func rejectSymlinkTarget(snapshot *Snapshot) error {
	info, err := os.Lstat(snapshot.path)
	if err != nil {
		return pathError(snapshot.displayPath, "inspect target before write", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%q: refusing to write through a symbolic link", snapshot.displayPath)
	}
	if !info.Mode().IsRegular() {
		return notRegularFile(snapshot.displayPath, info.Mode())
	}
	return nil
}

func writeAll(ctx context.Context, file *os.File, contents []byte, path string) error {
	for len(contents) > 0 {
		if err := ctx.Err(); err != nil {
			return pathError(path, "write temporary file", err)
		}
		n, err := file.Write(contents)
		if n > 0 {
			contents = contents[n:]
		}
		if err != nil {
			return pathError(path, "write temporary file", err)
		}
		if n == 0 {
			return pathError(path, "write temporary file", io.ErrShortWrite)
		}
	}
	return nil
}

func stableMetadata(before, after os.FileInfo) bool {
	return os.SameFile(before, after) && before.Size() == after.Size() && before.ModTime().Equal(after.ModTime()) && chmodMode(before.Mode()) == chmodMode(after.Mode())
}

func chmodMode(mode os.FileMode) os.FileMode {
	return mode & preservedModeBits
}

func sourceTooLarge(path string, maxBytes int) error {
	limit := fmt.Sprintf("%d-byte source limit", maxBytes)
	if maxBytes == maximumSourceBytes {
		limit = "64 MiB source limit"
	}
	return fmt.Errorf("%q: input exceeds %s", path, limit)
}

func notRegularFile(path string, mode os.FileMode) error {
	return fmt.Errorf("%q: expected a regular file, found %s", path, mode.Type())
}

func fileChanged(path, reason string) error {
	return fmt.Errorf("%q: %s", path, reason)
}

func replacementChanged(path, reason string) error {
	return fmt.Errorf("%q: %s; refusing to replace it", path, reason)
}
