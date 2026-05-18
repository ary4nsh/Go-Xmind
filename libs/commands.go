package libs

import (
	"go/ast"
	"sort"
	"strings"
)

// linkCommandHandlers adds edges from base.Execute to command Run targets
// registered via &base.Command{Run: handler} literals (dynamic dispatch).
func (g *callGraph) linkCommandHandlers() {
	executeKey := g.findExecuteKey()
	if executeKey == nil {
		return
	}
	k := *executeKey
	seen := map[funcKey]bool{}
	for _, callee := range g.callees[k] {
		seen[callee] = true
	}

	addHandler := func(lp *loadedPkg, name string) {
		if fd := findFuncByName(lp, name, ""); fd != nil {
			h := keyFromDecl(lp, fd)
			if !seen[h] {
				seen[h] = true
				g.callees[k] = append(g.callees[k], h)
				g.callers[h] = append(g.callers[h], k)
			}
		}
	}

	for _, lp := range g.proj.pkgs {
		for _, f := range lp.files {
			ast.Inspect(f, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.CompositeLit:
					if !isCommandComposite(n) {
						return true
					}
					for _, elt := range n.Elts {
						kv, ok := elt.(*ast.KeyValueExpr)
						if !ok {
							continue
						}
						key, ok := kv.Key.(*ast.Ident)
						if !ok || key.Name != "Run" {
							continue
						}
						if id, ok := kv.Value.(*ast.Ident); ok {
							addHandler(lp, id.Name)
						}
					}
				case *ast.AssignStmt:
					for i, lhs := range n.Lhs {
						sel, ok := lhs.(*ast.SelectorExpr)
						if !ok || sel.Sel.Name != "Run" || i >= len(n.Rhs) {
							continue
						}
						if id, ok := n.Rhs[i].(*ast.Ident); ok {
							addHandler(lp, id.Name)
						}
					}
				}
				return true
			})
		}
	}

	sortCallees(g, k)
}

func (g *callGraph) findExecuteKey() *funcKey {
	for k := range g.funcs {
		if k.name == "Execute" {
			if lp := g.proj.pkgs[k.pkgPath]; lp != nil && strings.HasSuffix(k.pkgPath, "/main/commands/base") {
				return &k
			}
		}
	}
	return nil
}

func isCommandComposite(lit *ast.CompositeLit) bool {
	return typeLooksLikeCommand(lit.Type)
}

func typeLooksLikeCommand(t ast.Expr) bool {
	if t == nil {
		return false
	}
	switch e := t.(type) {
	case *ast.SelectorExpr:
		if e.Sel.Name == "Command" {
			return true
		}
	case *ast.Ident:
		if e.Name == "Command" {
			return true
		}
	case *ast.StarExpr:
		return typeLooksLikeCommand(e.X)
	case *ast.IndexExpr:
		return typeLooksLikeCommand(e.X)
	case *ast.IndexListExpr:
		return typeLooksLikeCommand(e.X)
	}
	return false
}

func sortCallees(g *callGraph, k funcKey) {
	sort.Slice(g.callees[k], func(i, j int) bool {
		return g.displayLabel(g.callees[k][i]) < g.displayLabel(g.callees[k][j])
	})
}
