package jsonstream

import (
	"bufio"
	"context"
	"fmt"
	"io"
)

const (
	objectScannerBufferSize = 4 << 10
	objectScannerMaxDepth   = 256
	contextCheckBytes       = 256
)

// member records source spans for one root object member. All spans are
// absolute byte offsets and have exclusive ends.
type member struct {
	keyStart, keyEnd int64
	valueStart, end  int64
	last             bool
	blankBefore      bool
}

// objectScanner frames members in a root JSON object without retaining their
// bytes. Leaf token semantics remain the responsibility of the JSON parser.
type objectScanner struct {
	ctx    context.Context
	reader *bufio.Reader
	end    int64
	offset int64

	lastContextCheck int64

	done    bool
	err     error
	pending member

	// openNewline reports a CR or LF between the root opening brace and its
	// first member, matching jsonfmt's sourceBreak hint.
	openNewline bool
}

// newObjectScanner creates a bounded reader over source[start:end].
func newObjectScanner(ctx context.Context, source io.ReaderAt, start, end int64) (*objectScanner, error) {
	if ctx == nil {
		return nil, fmt.Errorf("JSON object scanner requires a context")
	}
	if source == nil {
		return nil, fmt.Errorf("JSON object scanner requires a source")
	}
	if start < 0 || end < start {
		return nil, fmt.Errorf("invalid JSON object source range %d:%d", start, end)
	}

	section := io.NewSectionReader(source, start, end-start)
	scanner := &objectScanner{
		ctx:              ctx,
		reader:           bufio.NewReaderSize(section, objectScannerBufferSize),
		end:              end,
		offset:           start,
		lastContextCheck: start,
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := scanner.initialize(); err != nil {
		return nil, err
	}
	return scanner, nil
}

// Next returns the next root object member. A false result means the complete
// root object and its trailing JSON whitespace have been validated.
func (s *objectScanner) Next() (member, bool, error) {
	if s.err != nil {
		return member{}, false, s.err
	}
	if err := s.ctx.Err(); err != nil {
		return s.fail(err)
	}
	if s.done {
		return member{}, false, nil
	}
	current := s.pending
	if err := s.scanValue(); err != nil {
		return s.fail(err)
	}
	current.end = s.offset

	var gap sourceGap
	if err := s.skipWhitespaceWithGap(&gap); err != nil {
		return s.fail(err)
	}
	delimiter, ok, err := s.peekByte()
	if err != nil {
		return s.fail(err)
	}
	if !ok {
		return s.fail(s.syntax("unterminated root object"))
	}
	switch delimiter {
	case '}':
		if _, err := s.readByte(); err != nil {
			return s.fail(err)
		}
		if err := s.validateRootTail(); err != nil {
			return s.fail(err)
		}
		current.last = true
		s.done = true
		return current, true, nil
	case ',':
		if _, err := s.readByte(); err != nil {
			return s.fail(err)
		}
		gap.add(',')
		if err := s.skipWhitespaceWithGap(&gap); err != nil {
			return s.fail(err)
		}
		keyStart, ok, err := s.peekByte()
		if err != nil {
			return s.fail(err)
		}
		if !ok {
			return s.fail(s.syntax("expected object member after comma"))
		}
		if keyStart == '}' {
			return s.fail(s.syntax("trailing comma in root object"))
		}
		if keyStart != '"' {
			return s.fail(s.syntax("expected quoted object member name"))
		}
		next, err := s.readMemberHeader(gap.blank)
		if err != nil {
			return s.fail(err)
		}
		s.pending = next
		current.last = false
		return current, true, nil
	default:
		return s.fail(s.syntax("expected ',' or '}' after object member"))
	}
}

func (s *objectScanner) initialize() error {
	if _, err := s.skipWhitespace(); err != nil {
		return err
	}
	root, ok, err := s.peekByte()
	if err != nil {
		return err
	}
	if !ok {
		return s.syntax("expected a JSON object")
	}
	if root != '{' {
		if isJSONValueStart(root) {
			return ErrUnsupported
		}
		return s.syntax("expected a JSON object")
	}
	if _, err := s.readByte(); err != nil {
		return err
	}

	newline, err := s.skipWhitespace()
	if err != nil {
		return err
	}
	s.openNewline = newline
	next, ok, err := s.peekByte()
	if err != nil {
		return err
	}
	if !ok {
		return s.syntax("unterminated root object")
	}
	if next == '}' {
		if _, err := s.readByte(); err != nil {
			return err
		}
		if err := s.validateRootTail(); err != nil {
			return err
		}
		s.done = true
		return nil
	}
	if next != '"' {
		return s.syntax("expected quoted object member name or '}'")
	}
	first, err := s.readMemberHeader(false)
	if err != nil {
		return err
	}
	s.pending = first
	return nil
}

func (s *objectScanner) readMemberHeader(blankBefore bool) (member, error) {
	var current member
	current.keyStart = s.offset
	if err := s.scanString(); err != nil {
		return member{}, err
	}
	current.keyEnd = s.offset
	if _, err := s.skipWhitespace(); err != nil {
		return member{}, err
	}
	if err := s.readExpected(':', "expected ':' after object member name"); err != nil {
		return member{}, err
	}
	if _, err := s.skipWhitespace(); err != nil {
		return member{}, err
	}
	value, ok, err := s.peekByte()
	if err != nil {
		return member{}, err
	}
	if !ok || value == ',' || value == '}' || value == ']' {
		return member{}, s.syntax("expected object member value")
	}
	current.valueStart = s.offset
	current.blankBefore = blankBefore
	return current, nil
}

func (s *objectScanner) scanValue() error {
	value, ok, err := s.peekByte()
	if err != nil {
		return err
	}
	if !ok {
		return s.syntax("expected JSON value")
	}
	switch value {
	case '"':
		return s.scanString()
	case '{', '[':
		return s.scanComposite(value)
	case ',', '}', ']':
		return s.syntax("expected JSON value")
	default:
		return s.scanScalar()
	}
}

func (s *objectScanner) scanComposite(open byte) error {
	// The containing object accounts for one level.
	var stack [objectScannerMaxDepth - 1]byte
	if _, err := s.readByte(); err != nil {
		return err
	}
	stack[0] = matchingClose(open)
	stackDepth := 1

	for stackDepth > 0 {
		value, ok, err := s.peekByte()
		if err != nil {
			return err
		}
		if !ok {
			return s.syntax("unterminated JSON container")
		}
		if value == '"' {
			if err := s.scanString(); err != nil {
				return err
			}
			continue
		}
		if value == '{' || value == '[' {
			if stackDepth == len(stack) {
				return fmt.Errorf("%w: JSON nesting exceeds %d levels at byte %d", ErrUnsupported, objectScannerMaxDepth, s.offset)
			}
			if _, err := s.readByte(); err != nil {
				return err
			}
			stack[stackDepth] = matchingClose(value)
			stackDepth++
			continue
		}
		if value == '}' || value == ']' {
			if value != stack[stackDepth-1] {
				return s.syntaxAt(s.offset, "mismatched JSON container delimiter")
			}
			if _, err := s.readByte(); err != nil {
				return err
			}
			stackDepth--
			continue
		}
		if _, err := s.readByte(); err != nil {
			return err
		}
	}
	return nil
}

func matchingClose(open byte) byte {
	if open == '{' {
		return '}'
	}
	return ']'
}

func (s *objectScanner) scanString() error {
	quoteStart := s.offset
	if err := s.readExpected('"', "expected JSON string"); err != nil {
		return err
	}
	for {
		value, err := s.readByte()
		if err != nil {
			if err == io.EOF {
				return &SyntaxError{Offset: quoteStart, Message: "unterminated JSON string"}
			}
			return err
		}
		switch value {
		case '"':
			return nil
		case '\\':
			if _, err := s.readByte(); err != nil {
				if err == io.EOF {
					return &SyntaxError{Offset: quoteStart, Message: "unterminated JSON string escape"}
				}
				return err
			}
		}
	}
}

func (s *objectScanner) scanScalar() error {
	for {
		value, ok, err := s.peekByte()
		if err != nil {
			return err
		}
		if !ok || isJSONWhitespace(value) || value == ',' || value == '}' || value == ']' {
			return nil
		}
		if _, err := s.readByte(); err != nil {
			return err
		}
	}
}

func (s *objectScanner) validateRootTail() error {
	if _, err := s.skipWhitespace(); err != nil {
		return err
	}
	if _, ok, err := s.peekByte(); err != nil {
		return err
	} else if ok {
		return s.syntax("unexpected data after root object")
	}
	return nil
}

func (s *objectScanner) readExpected(expected byte, message string) error {
	value, ok, err := s.peekByte()
	if err != nil {
		return err
	}
	if !ok || value != expected {
		return s.syntax(message)
	}
	_, err = s.readByte()
	return err
}

func (s *objectScanner) skipWhitespace() (bool, error) {
	newline := false
	for {
		value, ok, err := s.peekByte()
		if err != nil {
			return newline, err
		}
		if !ok || !isJSONWhitespace(value) {
			return newline, nil
		}
		value, err = s.readByte()
		if err != nil {
			return newline, err
		}
		if value == '\r' || value == '\n' {
			newline = true
		}
	}
}

func (s *objectScanner) skipWhitespaceWithGap(gap *sourceGap) error {
	for {
		value, ok, err := s.peekByte()
		if err != nil {
			return err
		}
		if !ok || !isJSONWhitespace(value) {
			return nil
		}
		value, err = s.readByte()
		if err != nil {
			return err
		}
		gap.add(value)
	}
}

func (s *objectScanner) peekByte() (byte, bool, error) {
	if err := s.pollContext(); err != nil {
		return 0, false, err
	}
	value, err := s.reader.Peek(1)
	if err == io.EOF {
		if s.offset < s.end {
			return 0, false, io.ErrUnexpectedEOF
		}
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return value[0], true, nil
}

func (s *objectScanner) readByte() (byte, error) {
	if err := s.pollContext(); err != nil {
		return 0, err
	}
	value, err := s.reader.ReadByte()
	if err == nil {
		s.offset++
	} else if err == io.EOF && s.offset < s.end {
		return 0, io.ErrUnexpectedEOF
	}
	return value, err
}

func (s *objectScanner) pollContext() error {
	if s.offset-s.lastContextCheck < contextCheckBytes {
		return nil
	}
	if err := s.ctx.Err(); err != nil {
		return err
	}
	s.lastContextCheck = s.offset
	return nil
}

func (s *objectScanner) syntax(message string) error {
	return &SyntaxError{Offset: s.offset, Message: message}
}

func (s *objectScanner) syntaxAt(offset int64, message string) error {
	return &SyntaxError{Offset: offset, Message: message}
}

func (s *objectScanner) fail(err error) (member, bool, error) {
	s.err = err
	return member{}, false, err
}

type sourceGap struct {
	firstNewline bool
	afterCR      bool
	afterFirst   bool
	blank        bool
}

func (g *sourceGap) add(value byte) {
	if g.blank {
		return
	}
	if !g.firstNewline {
		switch value {
		case '\r':
			g.firstNewline = true
			g.afterFirst = true
			g.afterCR = true
		case '\n':
			g.firstNewline = true
			g.afterFirst = true
		default:
			// printSourceBlankLine allows the separating comma before its
			// first newline and otherwise accepts JSON whitespace only.
		}
		return
	}
	if g.afterCR {
		g.afterCR = false
		if value == '\n' {
			return
		}
	}
	if !g.afterFirst {
		return
	}
	switch value {
	case ' ', '\t':
	case '\r', '\n':
		g.blank = true
	default:
		g.afterFirst = false
	}
}

func isJSONWhitespace(value byte) bool {
	switch value {
	case ' ', '\t', '\r', '\n':
		return true
	default:
		return false
	}
}

func isJSONValueStart(value byte) bool {
	return value == '{' || value == '[' || value == '"' || value == '-' ||
		value == 't' || value == 'f' || value == 'n' || value >= '0' && value <= '9'
}
