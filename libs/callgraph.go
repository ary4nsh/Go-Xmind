package libs

import (
	"go/ast"
	"go/types"
	"sort"
)

type funcKey struct {
	pkgPath string
	name    string
	recv    string
}

type callGraph struct {
	proj     *project
	funcs    map[funcKey]bool
	decls    map[funcKey]*ast.FuncDecl
	callees  map[funcKey][]funcKey
	callers  map[funcKey][]funcKey
	labels   map[funcKey]string
	initKeys map[funcKey]bool
}

func buildCallGraph(proj *project) *callGraph {
	g := &callGraph{
		proj:     proj,
		funcs:    make(map[funcKey]bool),
		decls:    make(map[funcKey]*ast.FuncDecl),
		callees:  make(map[funcKey][]funcKey),
		callers:  make(map[funcKey][]funcKey),
		labels:   make(map[funcKey]string),
		initKeys: make(map[funcKey]bool),
	}

	for _, lp := range proj.pkgs {
		for k, decl := range enumerateFuncDecls(lp) {
			g.funcs[k] = true
			g.decls[k] = decl
			g.labels[k] = formatKeyLabel(proj, k)
			if k.name == "init" {
				g.initKeys[k] = true
			}
		}
	}

	for k := range g.funcs {
		lp := proj.pkgs[k.pkgPath]
		calls := collectCalls(proj, lp, g.decls[k])
		seen := map[funcKey]bool{}
		for _, callee := range calls {
			if seen[callee] {
				continue
			}
			seen[callee] = true
			if proj.inModule(callee.pkgPath) && !g.funcs[callee] {
				continue
			}
			g.callees[k] = append(g.callees[k], callee)
			if proj.inModule(callee.pkgPath) {
				g.callers[callee] = append(g.callers[callee], k)
			}
			if _, ok := g.labels[callee]; !ok {
				g.labels[callee] = formatKeyLabel(proj, callee)
			}
		}
		sort.Slice(g.callees[k], func(i, j int) bool {
			return g.displayLabel(g.callees[k][i]) < g.displayLabel(g.callees[k][j])
		})
	}

	g.linkCommandHandlers()
	return g
}

func (g *callGraph) displayLabel(k funcKey) string {
	if lbl, ok := g.labels[k]; ok {
		return lbl
	}
	return formatKeyLabel(g.proj, k)
}

func collectCalls(proj *project, lp *loadedPkg, decl *ast.FuncDecl) []funcKey {
	if lp == nil || decl == nil || decl.Body == nil {
		return nil
	}

	seen := map[funcKey]bool{}
	var out []funcKey
	add := func(k funcKey) {
		if seen[k] {
			return
		}
		seen[k] = true
		out = append(out, k)
	}

	if lp.info != nil {
		ast.Inspect(decl.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			callee := resolveCallee(call, lp.info)
			if callee == nil {
				return true
			}
			cf, ok := callee.(*types.Func)
			if !ok || cf.Pkg() == nil {
				return true
			}
			k := funcKey{pkgPath: cf.Pkg().Path(), name: cf.Name()}
			if sig, ok := cf.Type().(*types.Signature); ok {
				if recv := sig.Recv(); recv != nil {
					k.recv = typeString(proj, recv.Type())
				}
			}
			add(k)
			return true
		})
	}

	for _, k := range collectCallsSyntactic(proj, lp, decl) {
		add(k)
	}

	return out
}

func resolveCallee(call *ast.CallExpr, info *types.Info) types.Object {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		return info.Uses[fun]
	case *ast.SelectorExpr:
		return info.Uses[fun.Sel]
	}
	return nil
}

func (g *callGraph) isProject(k funcKey) bool {
	return g.proj.inModule(k.pkgPath)
}
