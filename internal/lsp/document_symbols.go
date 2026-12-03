package lsp

import (
	"context"
	"fmt"

	"prettiest/internal/lsp/textdoc"
	"prettiest/internal/terraformnav"
)

const (
	maxTerraformOutlineSourceBytes   = 4 << 20
	maxTerraformOutlineResponseBytes = 4 << 20
	maxTerraformOutlinePositionBytes = 16 << 20
)

type documentSymbol struct {
	Name           string        `json:"name"`
	Kind           int           `json:"kind"`
	Range          textdoc.Range `json:"range"`
	SelectionRange textdoc.Range `json:"selectionRange"`
}

type symbolInformation struct {
	Name     string `json:"name"`
	Kind     int    `json:"kind"`
	Location struct {
		URI   string        `json:"uri"`
		Range textdoc.Range `json:"range"`
	} `json:"location"`
}

func (s *server) documentSymbolRequest(m message) error {
	var p struct {
		TextDocument struct {
			URI string `json:"uri"`
		} `json:"textDocument"`
	}
	if params(m.params, &p) != nil || p.TextDocument.URI == "" {
		return s.failure(m.id, invalidParams, "invalid document symbol parameters")
	}
	d := s.documents[p.TextDocument.URI]
	if d == nil || !terraformOutlineDocument(d) {
		return s.reply(m.id, []any{})
	}
	if d.desynced || d.document == nil {
		return s.failure(m.id, requestFailed, "document synchronization lost")
	}
	if len(d.document.Text()) > maxTerraformOutlineSourceBytes {
		return s.failure(m.id, requestFailed, "Terraform outline source exceeds 4 MiB")
	}
	if s.requests[m.key] != nil || s.navigation.pending[m.key] != nil {
		return s.failure(m.id, invalidRequest, "request id already in flight")
	}
	ctx, cancel := context.WithCancel(s.ctx)
	r := &navigationWork{
		ctx:                 ctx,
		cancel:              cancel,
		message:             m,
		documentURI:         d.uri,
		documentGeneration:  d.generation,
		snapshot:            d.document,
		directOutline:       true,
		hierarchicalSymbols: s.navigation.hierarchicalSymbols,
	}
	select {
	case s.navigation.queue <- r:
		s.navigation.pending[m.key] = r
		return nil
	default:
		cancel()
		return s.failure(m.id, requestFailed, "too many pending Terraform navigation requests")
	}
}

func terraformOutlineDocument(d *documentState) bool {
	return d != nil && d.language == "terraform"
}

func (r *navigationWork) outline() (any, error) {
	if r.snapshot == nil {
		return nil, fmt.Errorf("Terraform outline has no open document snapshot")
	}
	source := r.snapshot.Text()
	if len(source) > maxTerraformOutlineSourceBytes {
		return nil, fmt.Errorf("Terraform outline source exceeds 4 MiB")
	}
	symbols, err := terraformnav.Outline(r.ctx, source)
	if err != nil {
		return nil, err
	}
	if err := r.ctx.Err(); err != nil {
		return nil, err
	}
	if len(symbols) > terraformnav.MaxOutlineSymbols {
		return nil, fmt.Errorf("Terraform outline exceeds %d symbols", terraformnav.MaxOutlineSymbols)
	}
	for _, symbol := range symbols {
		if symbol.Name == "" || symbol.Kind < 1 || symbol.Kind > 26 {
			return nil, fmt.Errorf("Terraform outline contains an invalid symbol")
		}
	}
	if r.hierarchicalSymbols {
		if err := checkOutlineResponseSize("", symbols, false); err != nil {
			return nil, err
		}
		result := make([]documentSymbol, 0, len(symbols))
		positionBytes := 0
		for _, symbol := range symbols {
			outlineRange, selectionRange, err := r.outlineRanges(symbol.Range, symbol.Selection, &positionBytes)
			if err != nil {
				return nil, err
			}
			result = append(result, documentSymbol{
				Name:           symbol.Name,
				Kind:           symbol.Kind,
				Range:          outlineRange,
				SelectionRange: selectionRange,
			})
		}
		return result, nil
	}
	if err := checkOutlineResponseSize(r.documentURI, symbols, true); err != nil {
		return nil, err
	}
	result := make([]symbolInformation, 0, len(symbols))
	positionBytes := 0
	for _, symbol := range symbols {
		if !outlineSpan(symbol.Range, len(source)) || !outlineSpan(symbol.Selection, len(source)) || symbol.Range.Start > symbol.Selection.Start || symbol.Selection.End > symbol.Range.End {
			return nil, fmt.Errorf("Terraform outline contains an invalid source range")
		}
		outlineRange, err := r.outlineRange(symbol.Selection, &positionBytes)
		if err != nil {
			return nil, err
		}
		entry := symbolInformation{Name: symbol.Name, Kind: symbol.Kind}
		entry.Location.URI = r.documentURI
		entry.Location.Range = outlineRange
		result = append(result, entry)
	}
	return result, nil
}

func checkOutlineResponseSize(uri string, symbols []terraformnav.OutlineSymbol, flat bool) error {
	projected := 0
	uriBytes := 0
	if flat {
		uriBytes = len(uri)
	}
	for _, symbol := range symbols {
		// Six bytes per input byte safely bounds JSON string escaping. The fixed
		// allowance covers field names, integer positions and separators.
		item := 512 + 6*(uriBytes+len(symbol.Name))
		if item > maxTerraformOutlineResponseBytes-projected {
			return fmt.Errorf("Terraform outline response exceeds 4 MiB")
		}
		projected += item
	}
	return nil
}

func (r *navigationWork) outlineRanges(outer, selection terraformnav.Span, scanned *int) (textdoc.Range, textdoc.Range, error) {
	sourceLength := len(r.snapshot.Text())
	if !outlineSpan(outer, sourceLength) || !outlineSpan(selection, sourceLength) || outer.Start > selection.Start || selection.End > outer.End {
		return textdoc.Range{}, textdoc.Range{}, fmt.Errorf("Terraform outline contains an invalid source range")
	}
	outlineRange, err := r.outlineRange(outer, scanned)
	if err != nil {
		return textdoc.Range{}, textdoc.Range{}, err
	}
	selectionRange, err := r.outlineRange(selection, scanned)
	if err != nil {
		return textdoc.Range{}, textdoc.Range{}, err
	}
	return outlineRange, selectionRange, nil
}

func (r *navigationWork) outlineRange(span terraformnav.Span, scanned *int) (textdoc.Range, error) {
	start, err := r.outlinePosition(span.Start, scanned)
	if err != nil {
		return textdoc.Range{}, err
	}
	end, err := r.outlinePosition(span.End, scanned)
	if err != nil {
		return textdoc.Range{}, err
	}
	return textdoc.Range{Start: start, End: end}, nil
}

func outlineSpan(span terraformnav.Span, sourceLength int) bool {
	return span.Start >= 0 && span.Start <= span.End && span.End <= sourceLength
}

func (r *navigationWork) outlinePosition(offset int, scanned *int) (textdoc.Position, error) {
	work, err := r.snapshot.PositionScanBytes(offset)
	if err != nil {
		return textdoc.Position{}, fmt.Errorf("Terraform outline contains an invalid source position: %w", err)
	}
	if work > maxTerraformOutlinePositionBytes-*scanned {
		return textdoc.Position{}, fmt.Errorf("Terraform outline position mapping exceeds 16 MiB")
	}
	*scanned += work
	position, err := r.snapshot.Position(r.ctx, offset)
	if err != nil {
		return textdoc.Position{}, fmt.Errorf("convert Terraform outline position: %w", err)
	}
	return position, nil
}
