package wire

import (
	"bytes"
	"errors"
	"io"
	"strconv"
	"testing"
)

func TestReadPreservesLengthDelimitedUTF8Body(t *testing.T) {
	body := []byte(`{"text":"café"}`)
	frame := append([]byte("content-length: "+strconv.Itoa(len(body))+"\r\nContent-Type: application/vscode-jsonrpc; charset=utf-8\r\n\r\n"), body...)

	reader := NewReader(bytes.NewReader(frame))
	got, err := reader.Read()
	if err != nil {
		t.Fatalf("Read returned error: %v", err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("Read body = %q, want exact body %q", got, body)
	}
	if _, err := reader.Read(); !errors.Is(err, io.EOF) {
		t.Fatalf("Read after final frame returned %v, want EOF", err)
	}
}

func TestReadRejectsDuplicateLengthAndTruncatedBody(t *testing.T) {
	tests := []struct {
		name  string
		frame string
		want  error
	}{
		{
			name:  "duplicate content length",
			frame: "Content-Length: 0\r\ncontent-length: 0\r\n\r\n",
		},
		{
			name:  "truncated body",
			frame: "Content-Length: 2\r\n\r\n{",
			want:  io.ErrUnexpectedEOF,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewReader(bytes.NewBufferString(test.frame)).Read()
			if err == nil {
				t.Fatal("Read accepted a malformed frame")
			}
			if test.want != nil && !errors.Is(err, test.want) {
				t.Fatalf("Read error = %v, want %v", err, test.want)
			}
		})
	}
}
