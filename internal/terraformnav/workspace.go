package terraformnav

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

const (
	moduleSource      Kind = "module-source"
	maxFileBytes           = 4 << 20
	maxWorkspaceSize       = 64 << 20
	maxWorkspaceFiles      = 4096
	maxWorkspaceItems      = 65536
	maxWorkspaceDepth      = 64
	maxSymbols             = 262144
)

// Workspace owns the cache for the most recent successful load. Use it from
// one goroutine. The zero value is ready to use.
type Workspace struct {
	root  string
	cache map[string]cachedFile
	index *Index
}

type cachedFile struct {
	file *indexedFile
	info fs.FileInfo
}

type diskTimestamp struct {
	seconds     int64
	nanoseconds int64
}

type indexedFile struct {
	source  string
	symbols Symbols
}

// Location identifies a byte span in a file in the index snapshot.
type Location struct {
	Path string
	Span Span
}

// Lens identifies a declaration and its number of resolved references.
type Lens struct {
	Location Location
	Count    int
}

type symbol struct {
	directory string
	kind      Kind
	name      string
}

type definition struct {
	providerName      string
	multipleInstances bool
	location          Location
	child             string
	description       string
	typeName          string
	typeHover         string
	required          bool
	nullable          VariableFlag
	sensitive         VariableFlag
	ephemeral         VariableFlag
	constant          VariableFlag
	deprecated        string
	hasDeprecated     bool
	deprecatedKnown   bool
	validationCount   int
	duplicate         bool
}

// Index is an immutable snapshot of open buffers and eligible saved files.
type Index struct {
	root                 string
	files                map[string]cachedFile
	definitions          map[symbol]definition
	references           map[symbol][]Location
	providerRequirements map[string]map[string]providerRequirement
}

// Load uses absolute filesystem paths. Without a trusted root for the active
// file, it indexes open buffers without touching the filesystem.
func (workspace *Workspace) Load(ctx context.Context, root, active string, overlays map[string]string) (*Index, error) {
	return workspace.load(ctx, root, active, "", overlays)
}

// LoadModule limits the same index to declarations in the active module.
// Expression completion and provider requirements use declarations in this module.
func (workspace *Workspace) LoadModule(ctx context.Context, root, active string, overlays map[string]string) (*Index, error) {
	module := filepath.Dir(active)
	if !visiblePath(module) {
		return nil, nil
	}
	return workspace.load(ctx, root, active, module, overlays)
}

func (workspace *Workspace) load(ctx context.Context, root, active, module string, overlays map[string]string) (*Index, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if root != "" {
		root = filepath.Clean(root)
		if !visiblePath(root) {
			return nil, errors.New("invalid Terraform workspace root")
		}
		if !pathWithin(root, active) {
			root = ""
		}
	}
	load := workspaceLoad{
		ctx:      ctx,
		files:    make(map[string]cachedFile),
		overlays: make(map[string]string),
	}
	if workspace.root == root {
		load.previous = workspace.cache
	}
	for path, source := range overlays {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if path == filepath.Clean(path) && terraformPath(path) &&
			(module == "" || filepath.Dir(path) == module) && (root == "" || pathWithin(root, path)) {
			if len(load.overlays) == maxWorkspaceFiles {
				return nil, workspaceLimit()
			}
			load.overlays[path] = source
		}
	}
	if root == "" {
		for path, source := range load.overlays {
			if err := load.add(path, source, nil); err != nil {
				return nil, err
			}
		}
	} else {
		directory, err := openWorkspaceRoot(root)
		if err != nil {
			return nil, err
		}
		defer func() { _ = directory.Close() }()
		scanDirectory, scanPath := directory, root
		if module != "" && module != root {
			scanDirectory, err = openIndexedModule(directory, root, module)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, err
			}
			if scanDirectory != nil {
				defer func() { _ = scanDirectory.Close() }()
				scanPath = module
			}
		}
		if scanDirectory != nil {
			if err := load.scan(scanDirectory, scanPath, 0, module == ""); err != nil {
				return nil, err
			}
		}
		for path, source := range load.overlays {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if acceptsOverlay(directory, root, path) {
				if err := load.add(path, source, nil); err != nil {
					return nil, err
				}
			}
		}
	}
	index := workspace.index
	if index == nil || workspace.root != root || !sameFiles(index.files, load.files) {
		var err error
		index, err = newIndex(ctx, root, load.files)
		if err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	workspace.root, workspace.cache, workspace.index = root, load.files, index
	return index, nil
}

type workspaceLoad struct {
	ctx      context.Context
	previous map[string]cachedFile
	files    map[string]cachedFile
	overlays map[string]string
	items    int
	bytes    int
	symbols  int
}

func (load *workspaceLoad) scan(directory *os.Root, path string, depth int, recursive bool) error {
	if err := load.ctx.Err(); err != nil {
		return err
	}
	if depth > maxWorkspaceDepth {
		return workspaceLimit()
	}
	reader, err := directory.Open(".")
	if err != nil {
		return err
	}
	defer func() { _ = reader.Close() }()
	for {
		entries, err := reader.ReadDir(128)
		for _, entry := range entries {
			if err := load.ctx.Err(); err != nil {
				return err
			}
			load.items++
			if load.items > maxWorkspaceItems {
				return workspaceLimit()
			}
			if excludedName(entry.Name()) || entry.Type()&os.ModeSymlink != 0 {
				continue
			}
			childPath := filepath.Join(path, entry.Name())
			if recursive && entry.IsDir() {
				child, err := openDirectory(directory, entry.Name())
				if err != nil {
					return err
				}
				err = load.scan(child, childPath, depth+1, true)
				_ = child.Close()
				if err != nil {
					return err
				}
				continue
			}
			if entry.Type().IsRegular() && filepath.Ext(childPath) == ".tf" {
				if err := load.diskFile(directory, entry.Name(), childPath); err != nil {
					return err
				}
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func (load *workspaceLoad) diskFile(directory *os.Root, name, path string) error {
	if _, open := load.overlays[path]; open {
		return nil
	}
	info, err := directory.Lstat(name)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return nil
	}
	if info.Size() > maxFileBytes || info.Size() > int64(maxWorkspaceSize-load.bytes) {
		return workspaceLimit()
	}
	// Without a change time, reread the file so a rewrite that restores its
	// modification time still becomes visible. add reuses an unchanged parse.
	previous := load.previous[path]
	if previous.info != nil && fileChangeTime(info) != (diskTimestamp{}) && sameDiskFile(previous.info, info) {
		return load.keep(path, previous)
	}
	source, err := readRegular(directory, name, info)
	if err != nil {
		return err
	}
	return load.add(path, source, info)
}

func (load *workspaceLoad) add(path, source string, info fs.FileInfo) error {
	if err := load.ctx.Err(); err != nil {
		return err
	}
	if len(source) > maxFileBytes || len(source) > maxWorkspaceSize-load.bytes || len(load.files) == maxWorkspaceFiles {
		return workspaceLimit()
	}
	file := load.previous[path].file
	if file == nil || file.source != source {
		symbols, err := Parse(load.ctx, source, path)
		if err != nil {
			return err
		}
		file = &indexedFile{source: source, symbols: symbols}
	}
	return load.keep(path, cachedFile{file: file, info: info})
}

func (load *workspaceLoad) keep(path string, file cachedFile) error {
	load.bytes += len(file.file.source)
	load.symbols += symbolCount(file.file.symbols)
	if load.bytes > maxWorkspaceSize || load.symbols > maxSymbols || len(load.files) == maxWorkspaceFiles {
		return workspaceLimit()
	}
	load.files[path] = file
	return nil
}

func symbolCount(symbols Symbols) int {
	count := len(symbols.Declarations) + len(symbols.Uses) + len(symbols.inputs)
	if count > maxSymbols {
		return maxSymbols + 1
	}
	for _, use := range symbols.Uses {
		if len(use.Aliases) > maxSymbols-count {
			return maxSymbols + 1
		}
		count += len(use.Aliases)
	}
	return count
}

func workspaceLimit() error {
	return errors.New("the Terraform navigation workspace exceeds indexing limits")
}

func visiblePath(path string) bool {
	if !filepath.IsAbs(path) || strings.IndexByte(path, 0) >= 0 {
		return false
	}
	for _, part := range strings.Split(filepath.ToSlash(path[len(filepath.VolumeName(path)):]), "/") {
		if excludedName(part) {
			return false
		}
	}
	return true
}

func terraformPath(path string) bool {
	return filepath.Ext(path) == ".tf" && visiblePath(path)
}

func excludedName(name string) bool {
	return strings.HasPrefix(name, ".") || strings.EqualFold(name, "node_modules") || strings.EqualFold(name, "secrets.yaml")
}

func pathWithin(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	return err == nil && filepath.IsLocal(relative)
}

// Root selection may use an alias, such as /tmp on macOS. Resolve links in
// the selected root's path before scanning, stopping at excluded components.
func openWorkspaceRoot(path string) (*os.Root, error) {
	for range 40 {
		volume := filepath.VolumeName(path) + string(os.PathSeparator)
		directory, err := os.OpenRoot(volume)
		if err != nil {
			return nil, err
		}
		parts := strings.Split(path[len(volume):], string(os.PathSeparator))
		parent := volume
		redirect := false
		for offset, part := range parts {
			if part == "" || part == "." {
				continue
			}
			if part == ".." {
				_ = directory.Close()
				path = appendPath(filepath.Dir(parent), parts[offset+1:])
				redirect = true
				break
			}
			if excludedName(part) {
				_ = directory.Close()
				return nil, errors.New("excluded Terraform workspace root")
			}
			info, err := directory.Lstat(part)
			if err != nil {
				_ = directory.Close()
				return nil, err
			}
			if info.Mode()&os.ModeSymlink != 0 {
				target, err := directory.Readlink(part)
				_ = directory.Close()
				if err != nil {
					return nil, err
				}
				if !filepath.IsAbs(target) {
					target = appendPath(parent, []string{target})
				}
				path = appendPath(target, parts[offset+1:])
				redirect = true
				break
			}
			next, err := openCheckedDirectory(directory, part, info)
			_ = directory.Close()
			if err != nil {
				return nil, err
			}
			directory = next
			parent = filepath.Join(parent, part)
		}
		if !redirect {
			return directory, nil
		}
	}
	return nil, errors.New("the Terraform workspace root exceeds path resolution limits")
}

// Keep parent components until the preceding symbolic links are resolved.
func appendPath(path string, parts []string) string {
	if len(parts) == 0 {
		return path
	}
	separator := string(os.PathSeparator)
	return strings.TrimRight(path, separator) + separator + strings.Join(parts, separator)
}

func openDirectory(parent *os.Root, name string) (*os.Root, error) {
	info, err := parent.Lstat(name)
	if err != nil {
		return nil, err
	}
	return openCheckedDirectory(parent, name, info)
}

func openCheckedDirectory(parent *os.Root, name string, info fs.FileInfo) (*os.Root, error) {
	if !info.IsDir() {
		return nil, fmt.Errorf("%q: expected a Terraform workspace directory", name)
	}
	child, err := parent.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	opened, err := child.Stat(".")
	if err != nil {
		_ = child.Close()
		return nil, err
	}
	current, err := parent.Lstat(name)
	if err != nil {
		_ = child.Close()
		return nil, err
	}
	if current.IsDir() && os.SameFile(current, opened) && os.SameFile(opened, info) {
		return child, nil
	}
	_ = child.Close()
	return nil, fmt.Errorf("%q: Terraform workspace directory changed during indexing", name)
}

// Open module components beneath the already checked workspace root. As
// with the recursive scan, symlinks below the workspace root are excluded.
func openIndexedModule(directory *os.Root, root, module string) (*os.Root, error) {
	relative, err := filepath.Rel(root, module)
	if err != nil || !filepath.IsLocal(relative) {
		return nil, fs.ErrNotExist
	}
	parts := strings.Split(relative, string(os.PathSeparator))
	if len(parts) > maxWorkspaceDepth {
		return nil, workspaceLimit()
	}
	current := directory
	for _, part := range parts {
		info, err := current.Lstat(part)
		var next *os.Root
		if err == nil {
			if info.IsDir() {
				next, err = openCheckedDirectory(current, part, info)
			} else {
				err = fs.ErrNotExist
			}
		}
		if current != directory {
			_ = current.Close()
		}
		if err != nil {
			return nil, err
		}
		current = next
	}
	return current, nil
}

func acceptsOverlay(directory *os.Root, root, path string) bool {
	relative, err := filepath.Rel(root, path)
	if err != nil || !filepath.IsLocal(relative) {
		return false
	}
	parts := strings.Split(relative, string(os.PathSeparator))
	current := directory
	defer func() {
		if current != directory {
			_ = current.Close()
		}
	}()
	for _, part := range parts[:len(parts)-1] {
		next, err := openDirectory(current, part)
		if err != nil {
			return errors.Is(err, fs.ErrNotExist)
		}
		if current != directory {
			_ = current.Close()
		}
		current = next
	}
	info, err := current.Lstat(parts[len(parts)-1])
	return errors.Is(err, fs.ErrNotExist) || (err == nil && info.Mode().IsRegular())
}

func readRegular(directory *os.Root, name string, info fs.FileInfo) (string, error) {
	file, err := directory.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	opened, err := file.Stat()
	if err != nil {
		return "", err
	}
	current, err := directory.Lstat(name)
	if err != nil {
		return "", err
	}
	if !sameDiskFile(info, opened) || !sameDiskFile(info, current) {
		return "", fmt.Errorf("%q: Terraform source changed while opening", name)
	}
	content, err := io.ReadAll(io.LimitReader(file, maxFileBytes+1))
	if err != nil {
		return "", err
	}
	if len(content) > maxFileBytes {
		return "", workspaceLimit()
	}
	current, err = directory.Lstat(name)
	if err != nil {
		return "", err
	}
	if !sameDiskFile(info, current) || int64(len(content)) != info.Size() {
		return "", fmt.Errorf("%q: Terraform source changed while reading", name)
	}
	return string(content), nil
}

func sameDiskFile(left, right fs.FileInfo) bool {
	return right.Mode().IsRegular() && os.SameFile(left, right) && left.Mode() == right.Mode() &&
		left.Size() == right.Size() && left.ModTime().Equal(right.ModTime()) && fileChangeTime(left) == fileChangeTime(right)
}

func sameFiles(previous, current map[string]cachedFile) bool {
	if len(previous) != len(current) {
		return false
	}
	for path, file := range current {
		if previous[path].file != file.file {
			return false
		}
	}
	return true
}

func newIndex(ctx context.Context, root string, files map[string]cachedFile) (*Index, error) {
	index := &Index{
		root:                 root,
		files:                files,
		definitions:          make(map[symbol]definition),
		references:           make(map[symbol][]Location),
		providerRequirements: make(map[string]map[string]providerRequirement),
	}
	paths := make([]string, 0, len(files))
	for path := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		paths = append(paths, path)
	}
	slices.Sort(paths)
	moduleTargets := moduleTargetFiles(paths)
	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		file := files[path]
		directory := filepath.Dir(path)
		if providers := file.file.symbols.providers; len(providers) != 0 {
			index.providerRequirements[directory] = mergeProviderRequirements(index.providerRequirements[directory], providers)
		}
		for _, declaration := range file.file.symbols.Declarations {
			if declaration.Kind == Module && declaration.Source != "" && validSpan(declaration.SourceSpan, len(file.file.source)) {
				child := moduleDirectory(root, directory, declaration.Source)
				if child != "" {
					target := moduleTargets[child]
					if target != "" {
						sourceKey := moduleSourceSymbol(child)
						if _, ok := index.definitions[sourceKey]; !ok {
							index.definitions[sourceKey] = definition{
								location: Location{Path: target},
								child:    child,
							}
						}
						index.references[sourceKey] = append(index.references[sourceKey], Location{
							Path: path,
							Span: declaration.SourceSpan,
						})
					}
				}
			}
			key := symbol{directory, declaration.Kind, declaration.Name}
			previous, duplicate := index.definitions[key]
			if duplicate {
				previous.duplicate = true
				index.definitions[key] = previous
				continue
			}
			index.definitions[key] = definition{
				providerName:      declaration.providerName,
				multipleInstances: declaration.multipleInstances,
				location:          Location{Path: path, Span: declaration.Span},
				child:             moduleDirectory(root, directory, declaration.Source),
				description:       declaration.Description,
				typeName:          declaration.Type,
				typeHover:         declaration.TypeHover,
				required:          declaration.Required,
				nullable:          declaration.Nullable,
				sensitive:         declaration.Sensitive,
				ephemeral:         declaration.Ephemeral,
				constant:          declaration.Constant,
				deprecated:        declaration.Deprecated,
				hasDeprecated:     declaration.HasDeprecated,
				deprecatedKnown:   declaration.DeprecatedKnown,
				validationCount:   declaration.ValidationCount,
			}
		}
	}
	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		directory := filepath.Dir(path)
		for _, use := range files[path].file.symbols.Uses {
			key := index.usedSymbol(directory, use)
			if _, ok := index.unique(key); ok {
				index.references[key] = append(index.references[key], Location{Path: path, Span: use.Span})
			}
		}
	}
	return index, nil
}

func moduleDirectory(root, directory, source string) string {
	if !strings.HasPrefix(source, "./") && !strings.HasPrefix(source, "../") {
		return ""
	}
	child := filepath.Join(directory, filepath.FromSlash(source))
	if !visiblePath(child) || (root != "" && !pathWithin(root, child)) {
		return ""
	}
	return child
}

func moduleSourceSymbol(directory string) symbol {
	return symbol{directory, moduleSource, ""}
}

func moduleTargetFiles(paths []string) map[string]string {
	targets := make(map[string]string)
	for _, path := range paths {
		if filepath.Ext(path) != ".tf" {
			continue
		}
		directory := filepath.Dir(path)
		if _, found := targets[directory]; !found || filepath.Base(path) == "main.tf" {
			targets[directory] = path
		}
	}
	return targets
}

func validSpan(span Span, sourceLength int) bool {
	return span.Start >= 0 && span.End > span.Start && span.End <= sourceLength
}

func (index *Index) usedSymbol(directory string, use Use) symbol {
	if use.Kind == Output {
		module, ok := index.unique(symbol{directory, Module, use.Module})
		if !ok || module.child == "" {
			return symbol{}
		}
		directory = module.child
	}
	return symbol{directory, use.Kind, use.Name}
}

func (index *Index) unique(key symbol) (definition, bool) {
	definition, found := index.definitions[key]
	return definition, found && !definition.duplicate
}

func (index *Index) symbolAt(path string, offset int) (symbol, Span) {
	file := index.files[path].file
	if file == nil {
		return symbol{}, Span{}
	}
	directory := filepath.Dir(path)
	for _, declaration := range file.symbols.Declarations {
		if declaration.Span.Start <= offset && offset < declaration.Span.End {
			return symbol{directory, declaration.Kind, declaration.Name}, declaration.Span
		}
	}
	for _, use := range file.symbols.Uses {
		if use.Span.Start <= offset && offset < use.Span.End {
			return index.usedSymbol(directory, use), use.Span
		}
		for _, alias := range use.Aliases {
			if alias.Start <= offset && offset < alias.End {
				return index.usedSymbol(directory, use), alias
			}
		}
	}
	for _, declaration := range file.symbols.Declarations {
		if declaration.Kind == Module && validSpan(declaration.SourceSpan, len(file.source)) &&
			declaration.SourceSpan.Start <= offset && offset < declaration.SourceSpan.End {
			child := moduleDirectory(index.root, directory, declaration.Source)
			if child != "" {
				return moduleSourceSymbol(child), declaration.SourceSpan
			}
		}
	}
	return symbol{}, Span{}
}

// Module inputs are definition targets only. They do not participate in the
// reference list or CodeLens count for uses of var.<name> inside a module.
func (index *Index) moduleInputAt(path string, offset int) (moduleInput, definition, bool) {
	file := index.files[path].file
	if file != nil {
		for _, input := range file.symbols.inputs {
			if input.span.Start <= offset && offset < input.span.End {
				call, ok := index.unique(symbol{filepath.Dir(path), Module, input.module})
				if ok && call.child != "" {
					variable, found := index.unique(symbol{call.child, Variable, input.name})
					return input, variable, found
				}
			}
		}
	}
	return moduleInput{}, definition{}, false
}

func (index *Index) ModuleInputDocumentation(path string, offset int) (Span, string, bool) {
	input, variable, found := index.moduleInputAt(path, offset)
	if !found {
		return Span{}, "", false
	}
	return input.span, moduleInputHover(input.name, variable), true
}

// Definition returns the unique declaration of the symbol at offset.
func (index *Index) Definition(file string, offset int) []Location {
	if _, target, ok := index.DefinitionLink(file, offset); ok {
		return []Location{target}
	}
	return nil
}

// DefinitionLink returns the source span under the cursor and its unique target.
func (index *Index) DefinitionLink(file string, offset int) (Span, Location, bool) {
	if input, target, found := index.moduleInputAt(file, offset); found {
		return input.span, target.location, true
	}
	key, origin := index.symbolAt(file, offset)
	target, ok := index.unique(key)
	return origin, target.location, ok
}

// References returns uses of the uniquely declared symbol at offset.
func (index *Index) References(file string, offset int, includeDeclaration bool) []Location {
	key, _ := index.symbolAt(file, offset)
	definition, ok := index.unique(key)
	if !ok {
		return nil
	}
	locations := slices.Clone(index.references[key])
	if includeDeclaration {
		locations = append(locations, definition.location)
	}
	return locations
}

// Lenses returns counts for declarations with at least one resolved reference.
func (index *Index) Lenses(file string) []Lens {
	current := index.files[file].file
	if current == nil {
		return nil
	}
	var lenses []Lens
	directory := filepath.Dir(file)
	for _, declaration := range current.symbols.Declarations {
		key := symbol{directory, declaration.Kind, declaration.Name}
		count := len(index.references[key])
		if count == 0 {
			continue
		}
		if definition, ok := index.unique(key); ok {
			lenses = append(lenses, Lens{Location: definition.location, Count: count})
		}
	}
	return lenses
}

// Source returns the exact bytes used to produce a file's spans.
func (index *Index) Source(file string) string {
	if indexed := index.files[file].file; indexed != nil {
		return indexed.source
	}
	return ""
}
