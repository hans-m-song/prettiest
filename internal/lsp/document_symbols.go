package lsp

import (
	"context"
	"fmt"

	"prettiest/internal/languages"
	"prettiest/internal/lsp/textdoc"
	"prettiest/internal/terraformnav"
)

const (
	maxOutlineSourceBytes   = 4 << 20
	maxOutlineResponseBytes = 4 << 20
	maxOutlinePositionBytes = 16 << 20
)

// Outline providers return half-open byte ranges into the open snapshot.
type outlineSpan struct{ Start, End int }

type outlineSymbol struct {
	Name          string
	Kind          int
	Range         outlineSpan
	Selection     outlineSpan
	Detail        string
	ContainerName *string
	Children      []outlineSymbol
}

type documentSymbol struct {
	Name           string           `json:"name"`
	Detail         string           `json:"detail,omitempty"`
	Kind           int              `json:"kind"`
	Range          textdoc.Range    `json:"range"`
	SelectionRange textdoc.Range    `json:"selectionRange"`
	Children       []documentSymbol `json:"children,omitempty"`
}

type symbolInformation struct {
	ContainerName *string `json:"containerName,omitempty"`
	Name          string  `json:"name"`
	Kind          int     `json:"kind"`
	Location      struct {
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
	if d == nil || !languages.SupportsDocumentSymbols(d.language) {
		return s.reply(m.id, []any{})
	}
	if d.desynced || d.document == nil {
		return s.failure(m.id, requestFailed, "document synchronization lost")
	}
	label := outlineLabel(d.language)
	if len(d.document.Text()) > maxOutlineSourceBytes {
		return s.failure(m.id, requestFailed, label+" outline source exceeds 4 MiB")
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
	if d.language == "json" && d.parsed != nil && d.parsedGeneration == d.generation {
		r.outlineTree = d.parsed.Tree
	}
	select {
	case s.navigation.queue <- r:
		s.navigation.pending[m.key] = r
		return nil
	default:
		cancel()
		if d.language == "terraform" {
			return s.failure(m.id, requestFailed, "too many pending Terraform navigation requests")
		}
		return s.failure(m.id, requestFailed, "too many pending document symbol requests")
	}
}

func outlineLabel(language string) string {
	switch language {
	case "terraform":
		return "Terraform"
	case "go":
		return "Go"
	case "json":
		return "JSON"
	default:
		return language
	}
}

func (r *navigationWork) outline() (any, error) {
	if r.snapshot == nil {
		return nil, fmt.Errorf("document outline has no open document snapshot")
	}
	source := r.snapshot.Text()
	language := r.snapshot.LanguageID()
	label := outlineLabel(language)
	if len(source) > maxOutlineSourceBytes {
		return nil, fmt.Errorf("%s outline source exceeds 4 MiB", label)
	}

	var symbols []outlineSymbol
	var err error
	switch language {
	case "terraform":
		symbols, err = terraformOutline(r.ctx, source)
	case "markdown":
		symbols, err = markdownOutline(r.ctx, source)
	case "python":
		symbols, err = pythonOutline(r.ctx, source)
	case "html":
		symbols, err = htmlOutline(r.ctx, source)
	case "swift", "css", "yaml", "ansible", "toml":
		symbols, err = configOutline(r.ctx, source, language)
	case "javascript", "javascriptreact", "typescript":
		symbols, err = scriptOutline(r.ctx, source, language)
	case "go":
		symbols, err = goOutline(r.ctx, source)
	case "json":
		symbols, err = jsonOutline(r.ctx, source, r.outlineTree, r.hierarchicalSymbols)
	default:
		return []any{}, nil
	}
	if err != nil {
		return nil, err
	}
	if err := r.ctx.Err(); err != nil {
		return nil, err
	}

	mapping := outlineMapping{ctx: r.ctx, snapshot: r.snapshot, label: label, checkEncodedJSONSize: language == "json"}
	var result any
	if r.hierarchicalSymbols {
		result, err = mapping.documentSymbols(symbols)
	} else {
		if language != "go" && language != "terraform" && language != "json" {
			symbols = flattenOutline(symbols, nil, nil)
		}
		result, err = mapping.flatSymbols(r.documentURI, symbols, language == "terraform")
	}
	if err != nil {
		return nil, err
	}
	if language == "json" {
		if err := mapping.checkJSONResponse(result); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func terraformOutline(ctx context.Context, source string) ([]outlineSymbol, error) {
	symbols, err := terraformnav.Outline(ctx, source)
	if err != nil {
		return nil, err
	}
	if len(symbols) > terraformnav.MaxOutlineSymbols {
		return nil, fmt.Errorf("the Terraform outline exceeds %d symbols", terraformnav.MaxOutlineSymbols)
	}
	result := make([]outlineSymbol, 0, len(symbols))
	for _, symbol := range symbols {
		result = append(result, outlineSymbol{
			Name: symbol.Name, Kind: symbol.Kind,
			Range: outlineSpan(symbol.Range), Selection: outlineSpan(symbol.Selection),
		})
	}
	return result, nil
}

type outlineMapping struct {
	ctx                  context.Context
	snapshot             *textdoc.Document
	label                string
	scanned              int
	response             int
	checkEncodedJSONSize bool
}

func (m *outlineMapping) documentSymbols(symbols []outlineSymbol) ([]documentSymbol, error) {
	result := make([]documentSymbol, 0, len(symbols))
	for _, symbol := range symbols {
		if err := m.checkSymbol(symbol, 0, len(symbol.Detail)); err != nil {
			return nil, err
		}
		outer, err := m.convertRange(symbol.Range)
		if err != nil {
			return nil, err
		}
		selection, err := m.convertRange(symbol.Selection)
		if err != nil {
			return nil, err
		}
		item := documentSymbol{
			Name: symbol.Name, Kind: symbol.Kind, Detail: symbol.Detail, Range: outer, SelectionRange: selection,
		}
		if len(symbol.Children) > 0 {
			item.Children, err = m.documentSymbols(symbol.Children)
			if err != nil {
				return nil, err
			}
		}
		result = append(result, item)
	}
	return result, nil
}

func (m *outlineMapping) flatSymbols(uri string, symbols []outlineSymbol, useSelection bool) ([]symbolInformation, error) {
	result := make([]symbolInformation, 0, len(symbols))
	for _, symbol := range symbols {
		containerBytes := 0
		if symbol.ContainerName != nil {
			containerBytes = len(*symbol.ContainerName)
		}
		if err := m.checkSymbol(symbol, len(uri), containerBytes); err != nil {
			return nil, err
		}
		span := symbol.Range
		if useSelection {
			span = symbol.Selection
		}
		location, err := m.convertRange(span)
		if err != nil {
			return nil, err
		}
		item := symbolInformation{Name: symbol.Name, Kind: symbol.Kind, ContainerName: symbol.ContainerName}
		item.Location.URI = uri
		item.Location.Range = location
		result = append(result, item)
	}
	return result, nil
}

func (m *outlineMapping) checkSymbol(symbol outlineSymbol, uriBytes, detailBytes int) error {
	if err := m.ctx.Err(); err != nil {
		return err
	}
	if symbol.Name == "" || symbol.Kind < 1 || symbol.Kind > 26 {
		return fmt.Errorf("%s outline contains an invalid symbol", m.label)
	}
	if !symbol.Range.contains(symbol.Selection, len(m.snapshot.Text())) {
		return fmt.Errorf("%s outline contains an invalid source range", m.label)
	}
	if m.checkEncodedJSONSize {
		return nil
	}
	// Six bytes per input byte safely bounds JSON string escaping. The fixed
	// allowance covers field names, integer positions and separators.
	size := 512 + 6*(uriBytes+len(symbol.Name)+detailBytes)
	if size > maxOutlineResponseBytes-m.response {
		return fmt.Errorf("%s outline response exceeds 4 MiB", m.label)
	}
	m.response += size
	return nil
}

func (span outlineSpan) contains(selection outlineSpan, sourceLength int) bool {
	return 0 <= span.Start && span.Start <= selection.Start && selection.Start <= selection.End &&
		selection.End <= span.End && span.End <= sourceLength
}

func (m *outlineMapping) convertRange(span outlineSpan) (textdoc.Range, error) {
	start, err := m.position(span.Start)
	if err != nil {
		return textdoc.Range{}, err
	}
	end, err := m.position(span.End)
	if err != nil {
		return textdoc.Range{}, err
	}
	return textdoc.Range{Start: start, End: end}, nil
}

func (m *outlineMapping) position(offset int) (textdoc.Position, error) {
	work, err := m.snapshot.PositionScanBytes(offset)
	if err != nil {
		return textdoc.Position{}, fmt.Errorf("%s outline contains an invalid source position: %w", m.label, err)
	}
	if work > maxOutlinePositionBytes-m.scanned {
		return textdoc.Position{}, fmt.Errorf("%s outline position mapping exceeds 16 MiB", m.label)
	}
	m.scanned += work
	position, err := m.snapshot.Position(m.ctx, offset)
	if err != nil {
		return textdoc.Position{}, fmt.Errorf("convert %s outline position: %w", m.label, err)
	}
	return position, nil
}

// Legacy clients receive nested declarations as locations with the immediate
// enclosing symbol name. Go and JSON have distinct upstream legacy conventions.
func flattenOutline(symbols []outlineSymbol, parent *string, out []outlineSymbol) []outlineSymbol {
	for _, symbol := range symbols {
		children := symbol.Children
		symbol.ContainerName, symbol.Children = parent, nil
		out = append(out, symbol)
		out = flattenOutline(children, &symbol.Name, out)
	}
	return out
}
