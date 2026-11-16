// Package wire implements bounded LSP stdio message framing.
package wire

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"strconv"
	"strings"
)

const (
	// MaxBodyBytes bounds the body allocated for one inbound or outbound message.
	MaxBodyBytes = 128 << 20
	// MaxHeaderBytes bounds the complete header section, including its terminator.
	MaxHeaderBytes = 8 << 10
)

var (
	errHeaderTooLarge       = errors.New("lsp wire: header exceeds size limit")
	errInvalidHeader        = errors.New("lsp wire: malformed header")
	errNonASCIIHeader       = errors.New("lsp wire: header is not ASCII")
	errMissingContentLength = errors.New("lsp wire: missing Content-Length")
	errDuplicateLength      = errors.New("lsp wire: duplicate Content-Length")
	errInvalidLength        = errors.New("lsp wire: invalid Content-Length")
	errBodyTooLarge         = errors.New("lsp wire: body exceeds size limit")
	errDuplicateContentType = errors.New("lsp wire: duplicate Content-Type")
	errUnsupportedCharset   = errors.New("lsp wire: unsupported Content-Type charset")
	errNilReader            = errors.New("lsp wire: nil reader")
	errNilWriter            = errors.New("lsp wire: nil writer")
)

// Reader reads complete LSP messages from a byte stream.
type Reader struct {
	input *bufio.Reader
}

// NewReader creates a reader for LSP stdio messages.
func NewReader(input io.Reader) *Reader {
	if input == nil {
		return &Reader{}
	}
	return &Reader{input: bufio.NewReader(input)}
}

// Read returns the exact body of the next message. It returns io.EOF only when
// the stream ends before any byte of a new header is read.
func (r *Reader) Read() ([]byte, error) {
	if r == nil || r.input == nil {
		return nil, errNilReader
	}
	header, err := r.readHeader()
	if err != nil {
		return nil, err
	}

	length, err := parseHeader(header)
	if err != nil {
		return nil, err
	}

	body := make([]byte, length)
	if _, err := io.ReadFull(r.input, body); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, fmt.Errorf("lsp wire: truncated body: %w", io.ErrUnexpectedEOF)
		}
		return nil, err
	}

	return body, nil
}

func (r *Reader) readHeader() ([]byte, error) {
	var header [MaxHeaderBytes]byte
	length := 0
	for {
		if length == len(header) {
			return nil, errHeaderTooLarge
		}

		b, err := r.input.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) {
				if length == 0 {
					return nil, io.EOF
				}
				return nil, fmt.Errorf("lsp wire: unterminated header: %w", io.ErrUnexpectedEOF)
			}
			return nil, err
		}
		if b > 0x7f {
			return nil, errNonASCIIHeader
		}

		header[length] = b
		length++
		if length >= 4 && header[length-4] == '\r' && header[length-3] == '\n' &&
			header[length-2] == '\r' && header[length-1] == '\n' {
			return header[:length], nil
		}
	}
}

func parseHeader(header []byte) (int, error) {
	if len(header) < 4 || !bytes.HasSuffix(header, []byte("\r\n\r\n")) {
		return 0, errInvalidHeader
	}

	fields := header[:len(header)-4]
	if len(fields) == 0 {
		return 0, errInvalidHeader
	}

	contentLength := -1
	contentTypeSeen := false
	for len(fields) > 0 {
		line := fields
		if end := bytes.Index(fields, []byte("\r\n")); end >= 0 {
			line = fields[:end]
			fields = fields[end+2:]
		} else {
			fields = nil
		}
		if len(line) == 0 {
			return 0, errInvalidHeader
		}

		colon := bytes.IndexByte(line, ':')
		if colon <= 0 {
			return 0, errInvalidHeader
		}
		name := line[:colon]
		for _, b := range name {
			if !isTokenByte(b) {
				return 0, errInvalidHeader
			}
		}
		value := trimOWS(line[colon+1:])
		if !validFieldValue(value) {
			return 0, errInvalidHeader
		}

		switch {
		case asciiEqualFold(name, "content-length"):
			if contentLength >= 0 {
				return 0, errDuplicateLength
			}
			parsedLength, err := parseContentLength(value)
			if err != nil {
				return 0, err
			}
			contentLength = parsedLength
		case asciiEqualFold(name, "content-type"):
			if contentTypeSeen {
				return 0, errDuplicateContentType
			}
			contentTypeSeen = true
			if err := validateContentType(value); err != nil {
				return 0, err
			}
		}
	}

	if contentLength < 0 {
		return 0, errMissingContentLength
	}
	return contentLength, nil
}

func parseContentLength(value []byte) (int, error) {
	if len(value) == 0 {
		return 0, errInvalidLength
	}

	length := 0
	for _, b := range value {
		if b < '0' || b > '9' {
			return 0, errInvalidLength
		}
		digit := int(b - '0')
		if length > (MaxBodyBytes-digit)/10 {
			return 0, errBodyTooLarge
		}
		length = length*10 + digit
	}
	return length, nil
}

func validateContentType(value []byte) error {
	_, parameters, err := mime.ParseMediaType(string(value))
	if err != nil {
		return errInvalidHeader
	}
	for name, charset := range parameters {
		if strings.EqualFold(name, "charset") &&
			!strings.EqualFold(charset, "utf-8") && !strings.EqualFold(charset, "utf8") {
			return errUnsupportedCharset
		}
	}
	return nil
}

func isTokenByte(b byte) bool {
	if b >= '0' && b <= '9' ||
		b >= 'A' && b <= 'Z' ||
		b >= 'a' && b <= 'z' {
		return true
	}
	switch b {
	case '!', '#', '$', '%', '&', '\'', '*', '+', '-', '.', '^', '_', '`', '|', '~':
		return true
	default:
		return false
	}
}

func validFieldValue(value []byte) bool {
	for _, b := range value {
		if b != '\t' && (b < ' ' || b > '~') {
			return false
		}
	}
	return true
}

func trimOWS(value []byte) []byte {
	start, end := 0, len(value)
	for start < end && isOWS(value[start]) {
		start++
	}
	for end > start && isOWS(value[end-1]) {
		end--
	}
	return value[start:end]
}

func isOWS(b byte) bool { return b == ' ' || b == '\t' }

func asciiEqualFold(left []byte, right string) bool {
	if len(left) != len(right) {
		return false
	}
	for i, b := range left {
		if b >= 'A' && b <= 'Z' {
			b += 'a' - 'A'
		}
		c := right[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if b != c {
			return false
		}
	}
	return true
}

// Encode marshals a JSON message and returns its complete LSP frame.
func Encode(message any) ([]byte, error) {
	body, err := json.Marshal(message)
	if err != nil {
		return nil, fmt.Errorf("lsp wire: marshal message: %w", err)
	}
	if len(body) > MaxBodyBytes {
		return nil, errBodyTooLarge
	}

	header := []byte("Content-Length: ")
	frame := make([]byte, 0, len(header)+len(strconv.Itoa(len(body)))+4+len(body))
	frame = append(frame, header...)
	frame = strconv.AppendInt(frame, int64(len(body)), 10)
	frame = append(frame, '\r', '\n', '\r', '\n')
	frame = append(frame, body...)
	return frame, nil
}

// Write writes a complete encoded frame, retrying short writes until all bytes
// are accepted or the writer makes no progress or returns an error.
func Write(output io.Writer, frame []byte) error {
	if output == nil {
		return errNilWriter
	}
	for len(frame) > 0 {
		written, err := output.Write(frame)
		if written < 0 || written > len(frame) {
			return fmt.Errorf("lsp wire: writer returned invalid count %d for %d bytes", written, len(frame))
		}
		frame = frame[written:]
		if err != nil {
			return err
		}
		if written == 0 {
			return io.ErrNoProgress
		}
	}
	return nil
}
