package width

import (
	"context"
	"testing"
)

func TestMeasurePinnedUnicodeAndSourceTextCases(t *testing.T) {
	tests := []struct {
		name string
		text string
		want int
	}{
		{name: "combining mark", text: "e\u0301", want: 1},
		{name: "fullwidth character", text: "界", want: 2},
		{name: "narrow emoji", text: "🌡", want: 1},
		{name: "narrow emoji with presentation selector", text: "🌡️", want: 2},
		{name: "ZWJ family sequence", text: "👨‍👩‍👧‍👦", want: 2},
		{name: "raw JSON unicode escape", text: `\u754c`, want: 6},
		{name: "ASCII DEL fast path", text: string([]byte{0x7f}), want: 1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := Measure(context.Background(), test.text, nil)
			if err != nil {
				t.Fatalf("Measure returned error: %v", err)
			}
			if got != test.want {
				t.Fatalf("Measure(%q) = %d, want %d", test.text, got, test.want)
			}
		})
	}
}
