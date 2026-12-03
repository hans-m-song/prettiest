package lsp

import (
	"context"
	"encoding/json"
	"fmt"
	"unicode/utf8"

	"prettiest/internal/lsp/textdoc"
)

func (m *outlineMapping) checkJSONResponse(result any) error {
	upperBound, omissionAllowance, err := jsonOutlineResponseBounds(m.ctx, result, m.snapshot.URI())
	if err != nil {
		return err
	}
	if upperBound <= maxOutlineResponseBytes {
		return nil
	}
	if upperBound-omissionAllowance > maxOutlineResponseBytes {
		return fmt.Errorf("JSON outline response exceeds 4 MiB")
	}
	// The upper bound includes omitted optional fields. Only marshal when that
	// small, symbol-count-bounded allowance is the difference from the limit.
	// The complete allocation is then bounded by maxOutlineResponseBytes plus
	// at most 24 bytes for each of the 32,768 permitted symbols.
	encoded, err := json.Marshal(result)
	if err != nil {
		return fmt.Errorf("encode JSON outline response: %w", err)
	}
	if int64(len(encoded)) > upperBound {
		return fmt.Errorf("JSON outline response exceeded its size bound")
	}
	if len(encoded) > maxOutlineResponseBytes {
		return fmt.Errorf("JSON outline response exceeds 4 MiB")
	}
	return nil
}

// jsonOutlineResponseUpperBound counts Go's string escaping and adds
// conservative fixed structure. The source cap bounds every position to seven
// decimal digits; actual digit counts keep this bound tighter.
func jsonOutlineResponseUpperBound(ctx context.Context, result any, documentURI string) (int64, error) {
	upperBound, _, err := jsonOutlineResponseBounds(ctx, result, documentURI)
	return upperBound, err
}

func jsonOutlineResponseBounds(ctx context.Context, result any, documentURI string) (upperBound, omissionAllowance int64, err error) {
	if ctx == nil {
		return 0, 0, fmt.Errorf("JSON outline response bound requires a context")
	}
	if err := ctx.Err(); err != nil {
		return 0, 0, err
	}
	switch symbols := result.(type) {
	case []documentSymbol:
		size := int64(2) // []
		if len(symbols) > maxJSONOutlineSymbols {
			return 0, 0, fmt.Errorf("JSON outline exceeds %d symbols", maxJSONOutlineSymbols)
		}
		if len(symbols) > 0 {
			size += int64(len(symbols) - 1) // top-level commas
		}
		work := 0
		for _, symbol := range symbols {
			size, omissionAllowance, err = addDocumentSymbolUpperBound(ctx, size, omissionAllowance, symbol, &work)
			if err != nil {
				return 0, 0, err
			}
		}
		return size, omissionAllowance, ctx.Err()
	case []symbolInformation:
		if len(symbols) > maxJSONOutlineSymbols {
			return 0, 0, fmt.Errorf("JSON outline exceeds %d symbols", maxJSONOutlineSymbols)
		}
		size := int64(2) // []
		if len(symbols) == 0 {
			return size, 0, nil
		}
		if len(symbols) > 1 {
			size += int64(len(symbols) - 1) // array commas
		}
		uriMinBytes := int64(len(documentURI)) + 2 // URI bytes and JSON quotes
		if int64(len(symbols)) > int64(maxOutlineResponseBytes)/uriMinBytes {
			return 0, 0, fmt.Errorf("JSON outline response exceeds 4 MiB")
		}
		if len(documentURI) > maxOutlineResponseBytes/6 {
			return 0, 0, fmt.Errorf("JSON outline document URI exceeds the bounded response-size input")
		}
		uriJSON, err := json.Marshal(documentURI)
		if err != nil {
			return 0, 0, fmt.Errorf("encode JSON outline document URI: %w", err)
		}
		for index, symbol := range symbols {
			if index&255 == 0 {
				if err := ctx.Err(); err != nil {
					return 0, 0, err
				}
			}
			if symbol.Location.URI != documentURI {
				return 0, 0, fmt.Errorf("JSON outline contains a mismatched document URI")
			}
			size += symbolInformationUpperBound(symbol, int64(len(uriJSON)))
			if symbol.ContainerName == nil {
				omissionAllowance += int64(len(`"containerName":`) + len(`,"name":`) - len(`"name":`))
			}
		}
		return size, omissionAllowance, ctx.Err()
	default:
		return 0, 0, fmt.Errorf("JSON outline produced an unsupported response type %T", result)
	}
}

func addDocumentSymbolUpperBound(ctx context.Context, size, omissionAllowance int64, symbol documentSymbol, work *int) (int64, int64, error) {
	*work = *work + 1
	if *work > maxJSONOutlineSymbols {
		return 0, 0, fmt.Errorf("JSON outline exceeds %d symbols", maxJSONOutlineSymbols)
	}
	if *work&255 == 0 {
		if err := ctx.Err(); err != nil {
			return 0, 0, err
		}
	}

	size += documentSymbolStructureUpperBound(symbol)
	size += jsonStringEncodedUpperBound(symbol.Name)
	if symbol.Detail != "" {
		size += jsonStringEncodedUpperBound(symbol.Detail)
	} else {
		omissionAllowance += int64(len(`,"detail":`))
	}
	if len(symbol.Children) > 0 {
		size += int64(len(symbol.Children) - 1) // child-array commas
	} else {
		omissionAllowance += int64(len(`,"children":[]`))
	}
	for _, child := range symbol.Children {
		var err error
		size, omissionAllowance, err = addDocumentSymbolUpperBound(ctx, size, omissionAllowance, child, work)
		if err != nil {
			return 0, 0, err
		}
	}
	return size, omissionAllowance, nil
}

func documentSymbolStructureUpperBound(symbol documentSymbol) int64 {
	return int64(2+len(`"name":`)+len(`,"detail":`)+len(`,"kind":`)+len(`,"range":`)+len(`,"selectionRange":`)+len(`,"children":`)+len(`[]`)) +
		intJSONSize(symbol.Kind) + rangeJSONUpperBound(symbol.Range) + rangeJSONUpperBound(symbol.SelectionRange)
}

func symbolInformationUpperBound(symbol symbolInformation, uriJSONBytes int64) int64 {
	size := int64(2+len(`"containerName":`)+len(`,"name":`)+len(`,"kind":`)+len(`,"location":`)) +
		intJSONSize(symbol.Kind) +
		int64(len(`{"uri":`)+len(`,"range":`)+1) + uriJSONBytes + rangeJSONUpperBound(symbol.Location.Range)
	size += jsonStringEncodedUpperBound(symbol.Name)
	if symbol.ContainerName != nil {
		size += jsonStringEncodedUpperBound(*symbol.ContainerName)
	}
	return size
}

func rangeJSONUpperBound(value textdoc.Range) int64 {
	return int64(len(`{"start":`)+len(`,"end":`)+1) +
		positionJSONUpperBound(value.Start) + positionJSONUpperBound(value.End)
}

func positionJSONUpperBound(value textdoc.Position) int64 {
	return int64(len(`{"line":`)+len(`,"character":`)+1) + intJSONSize(value.Line) + intJSONSize(value.Character)
}

func intJSONSize(value int) int64 {
	digits := int64(1)
	if value < 0 {
		digits++
		for value <= -10 {
			value /= 10
			digits++
		}
		return digits
	}
	for value >= 10 {
		value /= 10
		digits++
	}
	return digits
}

// Go JSON encoder modes differ in how they serialize a malformed UTF-8 byte.
var jsonInvalidByteSize = func() int64 {
	encoded, _ := json.Marshal(string([]byte{0xff}))
	return int64(len(encoded) - 2) // exclude the enclosing quotes
}()

func jsonStringEncodedUpperBound(value string) int64 {
	size := int64(2) // quotes
	for index := 0; index < len(value); {
		character := value[index]
		switch character {
		case '"', '\\', '\b', '\f', '\n', '\r', '\t':
			size += 2
			index++
		case '<', '>', '&':
			size += 6
			index++
		default:
			if character < 0x20 {
				size += 6 // \u00xx
				index++
				continue
			}
			runeValue, width := utf8.DecodeRuneInString(value[index:])
			if runeValue == utf8.RuneError && width == 1 {
				size += jsonInvalidByteSize
				index++
			} else if runeValue == '\u2028' || runeValue == '\u2029' {
				size += 6
				index += width
			} else {
				size += int64(width)
				index += width
			}
		}
	}
	return size
}
