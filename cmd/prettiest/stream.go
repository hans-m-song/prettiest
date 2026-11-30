package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"

	"prettiest/internal/files"
	"prettiest/internal/format/jsonstream"
)

const streamCopyBufferBytes = 32 << 10

func runStreamFormat(ctx context.Context, operands []string, stdin io.Reader, stdout, stderr io.Writer, language, stdinPath string, force bool) int {
	if ctx == nil {
		return fail(stderr, "--stream requires a context")
	}
	if len(operands) > 1 {
		return fail(stderr, "--stream accepts one file or stdin")
	}

	fromStdin := len(operands) == 0
	path := stdinPath
	if !fromStdin {
		path = operands[0]
	}
	label := path
	if label == "" {
		label = "<stdin>"
	}
	excluded := !force && path != "" && files.Excluded(path)
	if language != "" && language != "json" && !excluded {
		return fail(stderr, fmt.Sprintf("--stream supports only JSON, not %q", language))
	}
	name, languageErr := formatLanguage(language, path)
	if languageErr != nil && !excluded {
		return fail(stderr, languageErr)
	}
	if !excluded && name != "json" {
		return fail(stderr, fmt.Sprintf("%q: --stream only supports JSON input", label))
	}

	var source = stdin
	var sourceSnapshot *streamInputFile
	if !fromStdin {
		snapshot, err := openStreamSource(path)
		if err != nil {
			return fail(stderr, err)
		}
		sourceSnapshot = snapshot
		defer func() { _ = snapshot.file.Close() }()
		if snapshot.info.Size() > jsonstream.MaxInputBytes {
			return fail(stderr, fmt.Sprintf("%q: input exceeds %d MiB stream source limit", path, jsonstream.MaxInputBytes>>20))
		}
		source = snapshot.file
	}

	input, err := files.NewScratchFile("prettiest-stream-*")
	if err != nil {
		return fail(stderr, fmt.Sprintf("%q: create private input staging file: %v", label, err))
	}
	defer func() { _ = input.Close() }()
	size, err := spoolStreamInput(ctx, source, input)
	if err != nil {
		return fail(stderr, fmt.Sprintf("%q: spool input: %v", label, err))
	}
	if err := ctx.Err(); err != nil {
		return fail(stderr, err)
	}
	if sourceSnapshot != nil {
		if err := verifyStreamSource(path, sourceSnapshot, size); err != nil {
			return fail(stderr, err)
		}
	}

	if excluded {
		if _, err := fmt.Fprintf(stderr, "skipping excluded input %q\n", path); err != nil {
			return 2
		}
		if err := copyStreamStaged(ctx, stdout, input); err != nil {
			return fail(stderr, err)
		}
		return 0
	}

	output, err := files.NewScratchFile("prettiest-stream-*")
	if err != nil {
		return fail(stderr, fmt.Sprintf("%q: create private output staging file: %v", label, err))
	}
	defer func() { _ = output.Close() }()
	changed, err := jsonstream.Format(ctx, input, size, output)
	if err != nil {
		var syntaxErr *jsonstream.SyntaxError
		if errors.As(err, &syntaxErr) {
			if _, writeErr := fmt.Fprintf(stderr, "%q: JSON syntax error at zero-based byte offset %d: %s\n", label, syntaxErr.Offset, syntaxErr.Message); writeErr != nil {
				return 2
			}
			if copyErr := copyStreamStaged(ctx, stdout, input); copyErr != nil {
				return fail(stderr, copyErr)
			}
			return 2
		}
		if errors.Is(err, jsonstream.ErrUnsupported) {
			return fail(stderr, fmt.Sprintf("%q: unsupported JSON stream input: %v", label, err))
		}
		return fail(stderr, fmt.Sprintf("%q: stream formatting failed: %v", label, err))
	}
	if err := copyStreamStaged(ctx, stdout, output); err != nil {
		return fail(stderr, err)
	}
	if changed {
		return 1
	}
	return 0
}

type streamInputFile struct {
	file *os.File
	info os.FileInfo
}

func openStreamSource(path string) (*streamInputFile, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("%q: inspect input: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%q: stream input must be a regular file", path)
	}

	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("%q: open input: %w", path, err)
	}
	openedInfo, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("%q: inspect opened input: %w", path, err)
	}
	if !openedInfo.Mode().IsRegular() {
		_ = file.Close()
		return nil, fmt.Errorf("%q: stream input must be a regular file", path)
	}
	if !stableStreamMetadata(info, openedInfo) {
		_ = file.Close()
		return nil, fmt.Errorf("%q: input changed while opening", path)
	}
	return &streamInputFile{file: file, info: openedInfo}, nil
}

func verifyStreamSource(path string, source *streamInputFile, size int64) error {
	readInfo, err := source.file.Stat()
	if err != nil {
		return fmt.Errorf("%q: inspect input after spooling: %w", path, err)
	}
	if !stableStreamMetadata(source.info, readInfo) || size != source.info.Size() {
		return fmt.Errorf("%q: input changed while spooling", path)
	}
	pathInfo, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("%q: recheck input path after spooling: %w", path, err)
	}
	if !stableStreamMetadata(readInfo, pathInfo) {
		return fmt.Errorf("%q: input path changed while spooling", path)
	}
	return nil
}

const streamFileModeBits = os.ModePerm | os.ModeSetuid | os.ModeSetgid | os.ModeSticky

func stableStreamMetadata(before, after os.FileInfo) bool {
	sameIdentity := os.SameFile(before, after)
	sameSize := before.Size() == after.Size()
	sameModTime := before.ModTime().Equal(after.ModTime())
	sameMode := before.Mode()&streamFileModeBits == after.Mode()&streamFileModeBits
	return sameIdentity && sameSize && sameModTime && sameMode
}

func spoolStreamInput(ctx context.Context, source io.Reader, destination io.Writer) (int64, error) {
	if source == nil || destination == nil {
		return 0, fmt.Errorf("stream input and staging destination are required")
	}
	type readResult struct {
		data []byte
		err  error
	}
	readCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	ready := make(chan readResult, 1)
	go func() {
		buffer := make([]byte, streamCopyBufferBytes)
		emptyReads := 0
		for {
			if readCtx.Err() != nil {
				return
			}
			count, err := source.Read(buffer)
			if count > 0 {
				emptyReads = 0
			} else if err == nil {
				emptyReads++
				if emptyReads >= 100 {
					err = io.ErrNoProgress
				}
			}
			result := readResult{err: err}
			if count > 0 {
				result.data = append([]byte(nil), buffer[:count]...)
			}
			if len(result.data) > 0 || err != nil {
				select {
				case ready <- result:
				case <-readCtx.Done():
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	var size int64
	for {
		select {
		case <-ctx.Done():
			return size, ctx.Err()
		case result := <-ready:
			if err := ctx.Err(); err != nil {
				return size, err
			}
			if int64(len(result.data)) > int64(jsonstream.MaxInputBytes)-size {
				return size, fmt.Errorf("input exceeds %d MiB stream source limit", jsonstream.MaxInputBytes>>20)
			}
			if len(result.data) > 0 {
				written, err := destination.Write(result.data)
				if err != nil {
					return size, err
				}
				if written != len(result.data) {
					return size, io.ErrShortWrite
				}
				size += int64(len(result.data))
			}
			if result.err != nil {
				if errors.Is(result.err, io.EOF) {
					return size, nil
				}
				return size, result.err
			}
		}
	}
}

type streamContextWriter struct {
	ctx         context.Context
	destination io.Writer
}

func (writer streamContextWriter) Write(data []byte) (int, error) {
	if err := writer.ctx.Err(); err != nil {
		return 0, err
	}
	return writer.destination.Write(data)
}

func copyStreamStaged(ctx context.Context, destination io.Writer, source *os.File) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := source.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("rewind staged stream file: %w", err)
	}
	if err := copyDump(ctx, streamContextWriter{ctx: ctx, destination: destination}, source); err != nil {
		return err
	}
	return ctx.Err()
}
