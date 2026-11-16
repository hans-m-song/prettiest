// Package textdoc stores immutable LSP document snapshots and converts between
// UTF-8 byte offsets and LSP UTF-16 positions.
package textdoc

import (
	"bytes"
	"encoding/json"
	"fmt"
)

const maxLSPUInteger = 1<<31 - 1

// Position is an LSP position measured in UTF-16 code units.
type Position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

// Range is a half-open LSP range.
type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

// Change is one sequential LSP text document change. A nil Range replaces the
// complete document.
type Change struct {
	Range       *Range `json:"range,omitempty"`
	RangeLength *int   `json:"rangeLength,omitempty"`
	Text        string `json:"text"`
}

func (position *Position) UnmarshalJSON(data []byte) error {
	if position == nil {
		return fmt.Errorf("unmarshal position: nil receiver")
	}
	fields, err := decodeObject(data, "position")
	if err != nil {
		return err
	}
	line, err := requiredUInteger(fields, "line", "position")
	if err != nil {
		return err
	}
	character, err := requiredUInteger(fields, "character", "position")
	if err != nil {
		return err
	}
	*position = Position{Line: line, Character: character}
	return nil
}

func (documentRange *Range) UnmarshalJSON(data []byte) error {
	if documentRange == nil {
		return fmt.Errorf("unmarshal range: nil receiver")
	}
	fields, err := decodeObject(data, "range")
	if err != nil {
		return err
	}
	startData, err := requiredValue(fields, "start", "range")
	if err != nil {
		return err
	}
	endData, err := requiredValue(fields, "end", "range")
	if err != nil {
		return err
	}
	var start, end Position
	if err := json.Unmarshal(startData, &start); err != nil {
		return fmt.Errorf("range start: %w", err)
	}
	if err := json.Unmarshal(endData, &end); err != nil {
		return fmt.Errorf("range end: %w", err)
	}
	*documentRange = Range{Start: start, End: end}
	return nil
}

func (change *Change) UnmarshalJSON(data []byte) error {
	if change == nil {
		return fmt.Errorf("unmarshal change: nil receiver")
	}
	fields, err := decodeObject(data, "change")
	if err != nil {
		return err
	}
	textData, err := requiredValue(fields, "text", "change")
	if err != nil {
		return err
	}
	var text string
	if err := json.Unmarshal(textData, &text); err != nil {
		return fmt.Errorf("change text: %w", err)
	}

	var documentRange *Range
	if rangeData, ok := fields["range"]; ok {
		if isNull(rangeData) {
			return fmt.Errorf("change range must be an object when present")
		}
		var value Range
		if err := json.Unmarshal(rangeData, &value); err != nil {
			return fmt.Errorf("change range: %w", err)
		}
		documentRange = &value
	}

	var rangeLength *int
	if lengthData, ok := fields["rangeLength"]; ok {
		if isNull(lengthData) {
			return fmt.Errorf("change rangeLength must be an integer when present")
		}
		value, err := decodeUInteger(lengthData, "change rangeLength")
		if err != nil {
			return err
		}
		rangeLength = &value
	}

	*change = Change{Range: documentRange, RangeLength: rangeLength, Text: text}
	return nil
}

func decodeObject(data []byte, name string) (map[string]json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, fmt.Errorf("%s must be an object: %w", name, err)
	}
	if fields == nil {
		return nil, fmt.Errorf("%s must be an object", name)
	}
	return fields, nil
}

func requiredValue(fields map[string]json.RawMessage, name, parent string) (json.RawMessage, error) {
	value, ok := fields[name]
	if !ok {
		return nil, fmt.Errorf("%s is missing required field %q", parent, name)
	}
	if isNull(value) {
		return nil, fmt.Errorf("%s field %q must not be null", parent, name)
	}
	return value, nil
}

func requiredUInteger(fields map[string]json.RawMessage, name, parent string) (int, error) {
	value, err := requiredValue(fields, name, parent)
	if err != nil {
		return 0, err
	}
	return decodeUInteger(value, fmt.Sprintf("%s field %q", parent, name))
}

func decodeUInteger(data []byte, name string) (int, error) {
	var value int
	if err := json.Unmarshal(data, &value); err != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", name, err)
	}
	if value < 0 || value > maxLSPUInteger {
		return 0, fmt.Errorf("%s must be between 0 and %d", name, maxLSPUInteger)
	}
	return value, nil
}

func isNull(data []byte) bool {
	return bytes.Equal(bytes.TrimSpace(data), []byte("null"))
}
