package lsp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"prettiest/internal/files"
	"prettiest/internal/languages"
	"prettiest/internal/lsp/textdoc"
	"prettiest/internal/syntax"
	"prettiest/internal/terraformnav"
)

type workspaceFolder struct {
	URI string `json:"uri"`
}

type navigationSession struct {
	schemaDirectory     string
	schemas             map[string]*schemaBinding
	schemaPools         map[string][]*schemaBinding
	lastProviderUse     map[string]providerUse
	completionSnippets  bool
	definitionLinks     bool
	hierarchicalSymbols bool
	roots               map[string]bool
	mirrorBase          string
	readWorkspace       bool
	watchedFiles        bool
	revision            uint64
	canRefresh          bool
	refreshTimer        *time.Timer
	refresh             <-chan time.Time
	refreshID           uint64
	queue               chan *navigationWork
	results             chan navigationResult
	pending             map[string]*navigationWork
}

type navigationWork struct {
	outlineTree         *syntax.Tree
	schema              schemaSelection
	schemaUse           providerUse
	schemaReader        *schemaReader
	argumentSite        *terraformnav.ArgumentCompletionSite
	completionSnippets  bool
	definitionLinks     bool
	ctx                 context.Context
	cancel              context.CancelFunc
	message             message
	documentURI         string
	documentGeneration  uint64
	snapshot            *textdoc.Document
	directOutline       bool
	hierarchicalSymbols bool
	root, file          string
	overlayScope        string
	offset              int
	reuseSnapshot       bool
	bufferOnly          bool
	revision            uint64
	includeDeclaration  bool
	overlays            map[string]string
	documents           map[string]*textdoc.Document
}

type navigationResult struct {
	request *navigationWork
	value   any
	err     error
}

func (s *server) startNavigation() {
	n := &s.navigation
	n.pending = make(map[string]*navigationWork)
	n.queue = make(chan *navigationWork, 8)
	n.results = make(chan navigationResult)
	go func() {
		var workspace, completionWorkspace terraformnav.Workspace
		var bindings documentBindingCache
		var reader schemaReader
		var cached *terraformnav.Index
		var root, scope string
		var revision uint64
		for {
			select {
			case <-s.ctx.Done():
				return
			case r := <-n.queue:
				if r.ctx.Err() != nil {
					continue
				}
				var err error
				var value any
				r.schemaReader = &reader
				switch {
				case r.message.method == "textDocument/documentSymbol":
					value, err = r.outline()
				case r.snapshot != nil && r.message.method == "textDocument/semanticTokens/full":
					if r.snapshot.LanguageID() == "go" {
						value, err = r.goTokens()
					} else {
						value, err = r.bufferNavigation(&bindings)
					}
				case r.snapshot != nil && r.message.method == "textDocument/hover" && r.snapshot.LanguageID() == "toml":
					value, err = r.tomlHover()
				case r.snapshot != nil && r.message.method == "textDocument/hover":
					if r.snapshot.LanguageID() == "go" {
						value, err = r.goHover()
					} else {
						value, err = r.bufferNavigation(&bindings)
					}
				case r.snapshot != nil && r.message.method == "textDocument/completion":
					switch r.snapshot.LanguageID() {
					case "go":
						value, err = r.goCompletions()
					case "python":
						value, err = r.pythonCompletions()
					case "json":
						value, err = r.jsonPointerCompletion()
					case "html":
						value, err = r.htmlFragmentCompletion()
					case "css":
						value, err = r.cssVariableCompletion()
					case "javascript", "javascriptreact", "typescript":
						value, err = r.scriptCompletions()
					case "swift":
						value, err = r.swiftCompletions()
					case "markdown":
						value, err = r.markdownCompletions()
					case "yaml", "ansible":
						value, err = r.yamlAliasCompletions()
					}
				case r.snapshot != nil && (r.message.method == "textDocument/definition" || r.message.method == "textDocument/references" || r.message.method == "textDocument/codeLens"):
					value, err = r.bufferNavigation(&bindings)
				case r.message.method == "textDocument/semanticTokens/full":
					value, err = r.semanticTokens()
				case r.message.method == "textDocument/completion":
					if filepath.Ext(r.file) == ".tf" {
						r.argumentSite = terraformnav.ArgumentCompletionAt(r.file, r.documents[r.file].Text(), r.offset)
					}
					if r.argumentSite == nil {
						value, err = r.completeTerraform(&completionWorkspace)
						break
					}
					if !r.argumentSite.NeedsChildModule() {
						var idx *terraformnav.Index
						idx, err = completionWorkspace.LoadModule(r.ctx, r.root, r.file, r.overlays)
						if err == nil || (r.ctx.Err() == nil && !r.argumentSite.NeedsProviderSchema()) {
							// Core language fields remain available from the current
							// buffer when the module exceeds the indexing limits.
							value, err = r.completions(idx)
						}
						break
					}
					// Inputs of a local module can be declared in unopened child files.
					fallthrough
				default:
					if !r.reuseSnapshot || cached == nil || root != r.root || scope != r.overlayScope || revision != r.revision {
						cached, err = workspace.Load(r.ctx, r.root, r.file, r.overlays)
						root, scope, revision = r.root, r.overlayScope, r.revision
					}
					if err == nil {
						value, err = r.evaluate(cached)
					}
				}
				select {
				case n.results <- navigationResult{r, value, err}:
				case <-s.ctx.Done():
					return
				}
			}
		}
	}()
}

func localFilePath(uri string) string {
	if !strings.HasPrefix(uri, "file:") {
		return ""
	}
	p, err := documentURI(uri)
	if err != nil {
		return ""
	}
	return filepath.FromSlash(p)
}

func (n *navigationSession) initialize(root string, folders []workspaceFolder, options json.RawMessage) {
	n.roots = make(map[string]bool)
	if folders == nil {
		folders = []workspaceFolder{{root}}
	}
	for _, f := range folders {
		if p := localFilePath(f.URI); p != "" {
			n.roots[p] = true
		}
	}
	var prefs struct {
		SchemaDirectory string `json:"terraformSchemaDirectory"`
		MirrorBase      string `json:"terraformRemoteMirrorBase"`
		Watched         bool   `json:"terraformWatchedFiles"`
		Disk            *bool  `json:"terraformWorkspaceFiles"`
	}
	_ = json.Unmarshal(options, &prefs)
	n.schemas = make(map[string]*schemaBinding)
	n.schemaPools = make(map[string][]*schemaBinding)
	n.lastProviderUse = make(map[string]providerUse)
	n.schemaDirectory = localFilePath(prefs.SchemaDirectory)
	n.mirrorBase = localFilePath(prefs.MirrorBase)
	n.watchedFiles = prefs.Watched
	n.readWorkspace = prefs.Disk == nil || *prefs.Disk
}

// Mirrored SSH paths share a private base directory, with a separate first
// component for each authority. A local workspace can encompass the temp
// directory, so lexical ancestry alone cannot establish workspace membership.
func (n *navigationSession) authorityDirectory(file string) string {
	if n.mirrorBase == "" || file == "" {
		return ""
	}
	rel, err := filepath.Rel(n.mirrorBase, file)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return ""
	}
	component, _, _ := strings.Cut(rel, string(filepath.Separator))
	return filepath.Join(n.mirrorBase, component)
}

func (n *navigationSession) workspaceRoot(file string) string {
	var best string
	authority := n.authorityDirectory(file)
	for root := range n.roots {
		if n.authorityDirectory(root) != authority {
			continue
		}
		rel, err := filepath.Rel(root, file)
		if err == nil && filepath.IsLocal(rel) && len(root) > len(best) {
			best = root
		}
	}
	return best
}

func (n *navigationSession) rootFor(file string) string {
	if !n.readWorkspace {
		return ""
	}
	return n.workspaceRoot(file)
}

// Restricted folders and loose SSH files are indexed from open documents
// alone. Keep those overlays scoped even when no on-disk root is supplied.
func (n *navigationSession) overlayGroup(file string) string {
	if authority := n.authorityDirectory(file); authority != "" {
		if root := n.workspaceRoot(file); root != "" {
			return root
		}
		return authority
	}
	return ""
}

func (s *server) updateNavigationWorkspace(m message) error {
	switch m.method {
	case "prettiest/terraformSchemaCache":
		s.navigation.updateSchema(m)
		return nil
	case "prettiest/terraformWorkspaceTrust":
		var p struct {
			Trusted *bool `json:"trusted"`
		}
		if params(m.params, &p) != nil || p.Trusted == nil {
			return nil
		}
		s.navigation.readWorkspace = *p.Trusted
		clear(s.navigation.schemaPools)
		clear(s.navigation.lastProviderUse)
		if !*p.Trusted {
			clear(s.navigation.schemas)
		}
	case "workspace/didChangeWorkspaceFolders":
		clear(s.navigation.schemaPools)
		var p struct {
			Event struct{ Added, Removed []workspaceFolder }
		}
		if params(m.params, &p) != nil {
			return nil
		}
		for _, f := range p.Event.Removed {
			removed := localFilePath(f.URI)
			for key := range s.navigation.schemas {
				if s.navigation.workspaceRoot(key) == removed {
					delete(s.navigation.schemas, key)
				}
			}
			delete(s.navigation.roots, removed)
		}
		for _, f := range p.Event.Added {
			if path := localFilePath(f.URI); path != "" {
				s.navigation.roots[path] = true
			}
		}
	case "workspace/didChangeWatchedFiles":
		var p struct{ Changes []workspaceFolder }
		if !s.navigation.readWorkspace || params(m.params, &p) != nil {
			return nil
		}
		for _, change := range p.Changes {
			if file := localFilePath(change.URI); filepath.Ext(file) == ".tf" && s.navigation.rootFor(file) != "" {
				return s.invalidateNavigation(true)
			}
		}
		return nil
	}
	return s.navigationChanged()
}

func (s *server) navigationChanged() error {
	return s.invalidateNavigation(false)
}

func (s *server) invalidateNavigation(diskOnly bool) error {
	n := &s.navigation
	n.revision++
	if n.canRefresh {
		if n.refreshTimer == nil {
			n.refreshTimer = time.NewTimer(200 * time.Millisecond)
		} else {
			n.refreshTimer.Reset(200 * time.Millisecond)
		}
		n.refresh = n.refreshTimer.C
	}
	for _, request := range s.navigation.pending {
		if request.snapshot != nil || (diskOnly && request.bufferOnly) {
			continue
		}
		if err := s.stopNavigation(request, -32801, "Terraform documents changed"); err != nil {
			return err
		}
	}
	return nil
}

func (s *server) cancelDocumentNavigation(uri string) error {
	for _, request := range s.navigation.pending {
		if request.snapshot != nil && request.documentURI == uri {
			if err := s.stopNavigation(request, -32801, outlineLabel(request.snapshot.LanguageID())+" document changed"); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *server) stopNavigation(r *navigationWork, code int, reason string) error {
	delete(s.navigation.pending, r.message.key)
	r.cancel()
	return s.failure(r.message.id, code, reason)
}

func (s *server) cancelNavigation(code int, reason string) error {
	for _, r := range s.navigation.pending {
		if err := s.stopNavigation(r, code, reason); err != nil {
			return err
		}
	}
	return nil
}

func (s *server) emptyNavigationReply(m message) error {
	if m.method == "textDocument/hover" || m.method == "textDocument/semanticTokens/full" {
		return s.reply(m.id, nil)
	}
	return s.reply(m.id, []any{})
}

func (s *server) navigationRequest(m message) error {
	if m.method == "textDocument/documentSymbol" {
		return s.documentSymbolRequest(m)
	}
	var p struct {
		TextDocument struct {
			URI string `json:"uri"`
		} `json:"textDocument"`
		Position   *textdoc.Position `json:"position"`
		BufferOnly bool              `json:"prettiestBufferOnly"`
		Context    struct {
			IncludeDeclaration bool `json:"includeDeclaration"`
		} `json:"context"`
	}
	if params(m.params, &p) != nil || p.TextDocument.URI == "" || (m.method != "textDocument/codeLens" && m.method != "textDocument/semanticTokens/full" && p.Position == nil) {
		return s.failure(m.id, invalidParams, "invalid navigation parameters")
	}
	d := s.documents[p.TextDocument.URI]
	if d != nil && languages.SupportsBufferMethod(d.language, m.method) {
		var position textdoc.Position
		if p.Position != nil {
			position = *p.Position
		}
		return s.bufferNavigationRequest(m, d, position, p.Context.IncludeDeclaration)
	}
	file := localFilePath(p.TextDocument.URI)
	extension := filepath.Ext(file)
	completing := m.method == "textDocument/completion"
	if d == nil || (extension != ".tf" && !(completing && extension == ".tfvars")) {
		return s.emptyNavigationReply(m)
	}
	if completing {
		if files.Excluded(file) || !languages.SupportsCompletion(d.language, file) {
			return s.emptyNavigationReply(m)
		}
	} else if language, _ := s.documentLanguage(d); language != "terraform" {
		return s.emptyNavigationReply(m)
	}
	if d.desynced || d.document == nil {
		return s.failure(m.id, requestFailed, "document synchronization lost")
	}
	if s.requests[m.key] != nil || s.navigation.pending[m.key] != nil {
		return s.failure(m.id, invalidRequest, "request id already in flight")
	}
	offset := 0
	if p.Position != nil {
		var err error
		offset, err = d.document.Offset(s.ctx, *p.Position)
		if err != nil {
			return s.failure(m.id, invalidParams, "position is outside the document")
		}
	}
	ctx, cancel := context.WithCancel(s.ctx)
	r := &navigationWork{
		ctx: ctx, cancel: cancel, message: m,
		file: file, root: s.navigation.rootFor(file), offset: offset,
		completionSnippets: s.navigation.completionSnippets,
		definitionLinks:    s.navigation.definitionLinks,
		overlayScope:       s.navigation.overlayGroup(file),
		reuseSnapshot:      s.navigation.watchedFiles, revision: s.navigation.revision,
		includeDeclaration: p.Context.IncludeDeclaration,
		overlays:           make(map[string]string), documents: make(map[string]*textdoc.Document),
	}
	// SSH completion can run before the mirror has published a coherent
	// snapshot. Index only open buffers in the same workspace during this time.
	bufferOnly := completing && p.BufferOnly && s.navigation.authorityDirectory(file) != ""
	if bufferOnly {
		r.root = ""
		r.bufferOnly = true
		r.reuseSnapshot = false
	}
	// The extension's published schema cache is independent of the SSH source
	// mirror. schemaFor checks workspace trust before selecting a binding.
	if m.method == "textDocument/hover" || completing {
		r.schema = s.navigation.schemaFor(file)
	}
	r.documents[file] = d.document
	if m.method != "textDocument/semanticTokens/full" {
		for _, open := range s.documents {
			path := localFilePath(open.uri)
			if completing && path == file && open != d {
				continue
			}
			if filepath.Ext(path) != ".tf" {
				continue
			}
			if r.root == "" && (s.navigation.overlayGroup(path) != r.overlayScope || (!bufferOnly && s.navigation.rootFor(path) != "")) {
				continue
			}
			r.overlays[path] = ""
			if !open.desynced && open.document != nil {
				r.documents[path] = open.document
				r.overlays[path] = open.document.Text()
			}
		}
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

type navigationDefinitionLink struct {
	OriginSelectionRange textdoc.Range `json:"originSelectionRange"`
	TargetURI            string        `json:"targetUri"`
	TargetRange          textdoc.Range `json:"targetRange"`
	TargetSelectionRange textdoc.Range `json:"targetSelectionRange"`
}

type navigationLocation struct {
	URI   string        `json:"uri"`
	Range textdoc.Range `json:"range"`
}

func (r *navigationWork) location(idx *terraformnav.Index, loc terraformnav.Location) (navigationLocation, error) {
	doc := r.documents[loc.Path]
	if doc == nil {
		uri := (&url.URL{Scheme: "file", Path: filepath.ToSlash(loc.Path)}).String()
		// A module source targets the beginning of the file.
		if loc.Span == (terraformnav.Span{}) {
			return navigationLocation{URI: uri}, nil
		}
		var err error
		doc, err = textdoc.New(r.ctx, uri, "terraform", idx.Source(loc.Path), 0)
		if err != nil {
			return navigationLocation{}, err
		}
		r.documents[loc.Path] = doc
	}
	start, err := doc.Position(r.ctx, loc.Span.Start)
	if err != nil {
		return navigationLocation{}, err
	}
	end, err := doc.Position(r.ctx, loc.Span.End)
	return navigationLocation{doc.URI(), textdoc.Range{Start: start, End: end}}, err
}

func (r *navigationWork) evaluate(idx *terraformnav.Index) (any, error) {
	if r.message.method == "textDocument/completion" {
		return r.completions(idx)
	}
	if r.message.method == "textDocument/hover" {
		return r.hover(idx)
	}
	if r.message.method == "textDocument/codeLens" {
		result := []any{}
		for _, lens := range idx.Lenses(r.file) {
			loc, err := r.location(idx, lens.Location)
			if err != nil {
				return nil, err
			}
			unit := "reference"
			if lens.Count != 1 {
				unit += "s"
			}
			title := fmt.Sprintf("%d %s", lens.Count, unit)
			result = append(result, map[string]any{"range": loc.Range, "command": map[string]any{"title": title, "command": "prettiest.showTerraformReferences", "arguments": []any{loc.URI, loc.Range.Start}}})
		}
		return result, nil
	}
	if r.message.method == "textDocument/definition" {
		origin, target, found := idx.DefinitionLink(r.file, r.offset)
		if !found {
			return []navigationLocation{}, nil
		}
		dest, err := r.location(idx, target)
		if err != nil {
			return nil, err
		}
		if !r.definitionLinks {
			return []navigationLocation{dest}, nil
		}
		src, err := r.location(idx, terraformnav.Location{Path: r.file, Span: origin})
		if err != nil {
			return nil, err
		}
		return []navigationDefinitionLink{{
			OriginSelectionRange: src.Range,
			TargetURI:            dest.URI,
			TargetRange:          dest.Range,
			TargetSelectionRange: dest.Range,
		}}, nil
	}
	locations := idx.References(r.file, r.offset, r.includeDeclaration)
	result := make([]navigationLocation, 0, len(locations))
	for _, l := range locations {
		loc, err := r.location(idx, l)
		if err != nil {
			return nil, err
		}
		result = append(result, loc)
	}
	return result, nil
}

func (s *server) finishNavigation(result navigationResult) error {
	r := result.request
	if s.navigation.pending[r.message.key] != r {
		return nil
	}
	delete(s.navigation.pending, r.message.key)
	defer r.cancel()
	if r.snapshot != nil {
		d := s.documents[r.documentURI]
		if d == nil || d.document != r.snapshot || d.generation != r.documentGeneration || d.desynced {
			reason := outlineLabel(r.snapshot.LanguageID()) + " document changed"
			if r.directOutline {
				reason += " while producing symbols"
			}
			return s.failure(r.message.id, -32801, reason)
		}
	}
	if errors.Is(result.err, context.Canceled) {
		return s.failure(r.message.id, requestCancelled, "request cancelled")
	}
	if result.err != nil {
		return s.failure(r.message.id, requestFailed, result.err.Error())
	}
	if err := s.reply(r.message.id, result.value); err != nil {
		return err
	}
	use := r.schemaUse
	n := &s.navigation
	if use.binding == nil || n.schemas[use.binding.root] != use.binding || n.lastProviderUse[r.file] == use {
		return nil
	}
	n.lastProviderUse[r.file] = use
	return s.send(map[string]any{"jsonrpc": "2.0", "method": "prettiest/terraformSchemaUse", "params": map[string]any{
		"documentUri": (&url.URL{Scheme: "file", Path: filepath.ToSlash(r.file)}).String(),
		"rootUri":     (&url.URL{Scheme: "file", Path: filepath.ToSlash(use.binding.root)}).String(),
		"provider":    use.provider, "version": use.version, "needsExport": use.needsExport,
	}})
}
