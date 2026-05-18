package libs

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

type listPkg struct {
	ImportPath string
	Dir        string
	Name       string
	GoFiles    []string
	Module     *struct {
		Path string
	}
	Error *struct {
		ImportStack []string
		Err         string
	}
}

type loadedPkg struct {
	path    string
	name    string
	dir     string
	files   map[string]*ast.File
	info    *types.Info
	pkg     *types.Package
}

type project struct {
	root        string
	modulePath  string
	fset        *token.FileSet
	pkgs        map[string]*loadedPkg
	importNames map[string]string // import path -> local name used in source
}

func loadProject(root string) (*project, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}

	cmd := exec.Command("go", "list", "-e", "-json", "./...")
	cmd.Dir = root
	listOut, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
			return nil, fmt.Errorf("go list: %w\n%s", err, ee.Stderr)
		}
		return nil, fmt.Errorf("go list: %w", err)
	}

	var entries []listPkg
	dec := json.NewDecoder(strings.NewReader(string(listOut)))
	for dec.More() {
		var p listPkg
		if err := dec.Decode(&p); err != nil {
			return nil, fmt.Errorf("decode go list json: %w", err)
		}
		if p.Error != nil {
			continue
		}
		if len(p.GoFiles) == 0 {
			continue
		}
		entries = append(entries, p)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("no Go packages found under %s", root)
	}

	proj := &project{
		root: root,
		fset: token.NewFileSet(),
		pkgs: make(map[string]*loadedPkg),
	}
	for _, e := range entries {
		if e.Module != nil && e.Module.Path != "" {
			proj.modulePath = e.Module.Path
			break
		}
	}
	if proj.modulePath == "" {
		proj.modulePath, _ = modulePathFromDir(root)
	}

	for _, e := range entries {
		if err := proj.parsePackage(e); err != nil {
			return nil, fmt.Errorf("%s: %w", e.ImportPath, err)
		}
	}
	proj.buildImportNames()

	order, err := topoSort(proj.pkgs)
	if err != nil {
		return nil, err
	}

	typed := make(map[string]*types.Package)
	stubs := make(map[string]*types.Package)
	imp := newForgivingImporter(typed, stubs, proj.pkgs)

	for _, path := range order {
		lp := proj.pkgs[path]
		files := sortedFiles(proj, lp)

		cfg := types.Config{
			Importer: imp,
			Error:    func(error) {},
		}
		info := &types.Info{
			Uses:       make(map[*ast.Ident]types.Object),
			Defs:       make(map[*ast.Ident]types.Object),
			Selections: make(map[*ast.SelectorExpr]*types.Selection),
		}
		pkg, _ := cfg.Check(path, proj.fset, files, info)
		lp.info = info
		if pkg != nil {
			lp.pkg = pkg
			typed[path] = pkg
		} else {
			lp.pkg = types.NewPackage(path, lp.name)
			typed[path] = lp.pkg
		}
	}

	return proj, nil
}

func sortedFiles(proj *project, lp *loadedPkg) []*ast.File {
	files := make([]*ast.File, 0, len(lp.files))
	for _, f := range lp.files {
		files = append(files, f)
	}
	sort.Slice(files, func(i, j int) bool {
		return proj.fset.Position(files[i].Pos()).Filename <
			proj.fset.Position(files[j].Pos()).Filename
	})
	return files
}

func (p *project) parsePackage(e listPkg) error {
	files := make(map[string]*ast.File)
	for _, name := range e.GoFiles {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		path := filepath.Join(e.Dir, name)
		f, err := parser.ParseFile(p.fset, path, nil, 0)
		if err != nil {
			return err
		}
		files[path] = f
	}
	if len(files) == 0 {
		return nil
	}
	p.pkgs[e.ImportPath] = &loadedPkg{
		path:  e.ImportPath,
		name:  e.Name,
		dir:   e.Dir,
		files: files,
	}
	return nil
}

type forgivingImporter struct {
	typed map[string]*types.Package
	stubs map[string]*types.Package
	local map[string]*loadedPkg
	std   types.Importer
}

func newForgivingImporter(typed, stubs map[string]*types.Package, local map[string]*loadedPkg) *forgivingImporter {
	return &forgivingImporter{
		typed: typed,
		stubs: stubs,
		local: local,
		std:   importer.Default(),
	}
}

func (i *forgivingImporter) Import(path string) (*types.Package, error) {
	if p, ok := i.typed[path]; ok {
		return p, nil
	}
	if p, err := i.std.Import(path); err == nil {
		return p, nil
	}
	if p, ok := i.stubs[path]; ok {
		return p, nil
	}
	name := pathBase(path)
	if lp, ok := i.local[path]; ok {
		name = lp.name
	}
	p := types.NewPackage(path, name)
	i.stubs[path] = p
	return p, nil
}

func topoSort(pkgs map[string]*loadedPkg) ([]string, error) {
	imports := make(map[string][]string)
	for path := range pkgs {
		imports[path] = nil
	}
	for path, lp := range pkgs {
		seen := map[string]bool{path: true}
		for _, f := range lp.files {
			for _, imp := range f.Imports {
				impPath, err := strconvUnquote(imp.Path.Value)
				if err != nil {
					continue
				}
				if _, local := pkgs[impPath]; local && !seen[impPath] {
					seen[impPath] = true
					imports[path] = append(imports[path], impPath)
				}
			}
		}
	}

	var order []string
	visiting := map[string]bool{}
	visited := map[string]bool{}
	var visit func(string) error
	visit = func(n string) error {
		if visited[n] {
			return nil
		}
		if visiting[n] {
			return fmt.Errorf("import cycle involving %s", n)
		}
		visiting[n] = true
		for _, dep := range imports[n] {
			if err := visit(dep); err != nil {
				return err
			}
		}
		visiting[n] = false
		visited[n] = true
		order = append(order, n)
		return nil
	}
	paths := make([]string, 0, len(pkgs))
	for p := range pkgs {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		if err := visit(p); err != nil {
			return nil, err
		}
	}
	return order, nil
}

func strconvUnquote(s string) (string, error) {
	if len(s) < 2 {
		return "", fmt.Errorf("invalid string")
	}
	return s[1 : len(s)-1], nil
}

func modulePathFromDir(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			f := strings.Fields(line)
			if len(f) >= 2 {
				return strings.Trim(f[1], `"`), nil
			}
		}
	}
	return "", fmt.Errorf("module path not found in go.mod")
}

func (p *project) buildImportNames() {
	p.importNames = make(map[string]string)
	for _, lp := range p.pkgs {
		for _, f := range lp.files {
			for _, imp := range f.Imports {
				path, err := strconvUnquote(imp.Path.Value)
				if err != nil {
					continue
				}
				if _, ok := p.importNames[path]; ok {
					continue
				}
				name := pathBase(path)
				if imp.Name != nil {
					name = imp.Name.Name
				}
				p.importNames[path] = name
			}
		}
	}
}

func (p *project) isPrimaryMainPkg(pkgPath string) bool {
	if p.modulePath == "" {
		return false
	}
	if pkgPath == p.modulePath+"/main" || pkgPath == p.modulePath {
		return true
	}
	return false
}

func (p *project) inModule(pkgPath string) bool {
	if p.modulePath == "" {
		for path := range p.pkgs {
			if path == pkgPath {
				return true
			}
		}
		return false
	}
	return pkgPath == p.modulePath || strings.HasPrefix(pkgPath, p.modulePath+"/")
}