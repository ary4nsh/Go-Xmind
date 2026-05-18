package libs

import (
	"go/ast"
	"go/types"
	"strings"
)

func importMap(lp *loadedPkg) map[string]string {
	m := make(map[string]string)
	for _, f := range lp.files {
		for _, imp := range f.Imports {
			path, err := strconvUnquote(imp.Path.Value)
			if err != nil {
				continue
			}
			name := pathBase(path)
			if imp.Name != nil {
				name = imp.Name.Name
			}
			m[name] = path
		}
	}
	return m
}

func pathBase(path string) string {
	if i := strings.LastIndex(path, "/"); i >= 0 {
		seg := path[i+1:]
		if j := strings.Index(seg, "."); j >= 0 {
			return seg[:j]
		}
		return seg
	}
	return path
}

func keyFromDecl(lp *loadedPkg, fd *ast.FuncDecl) funcKey {
	k := funcKey{pkgPath: lp.path, name: fd.Name.Name}
	k.recv = recvTypeString(fd)
	return k
}

func recvTypeString(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return ""
	}
	return exprTypeString(fd.Recv.List[0].Type)
}

func exprTypeString(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		inner := exprTypeString(t.X)
		if strings.HasPrefix(inner, "*") {
			return inner
		}
		return "*" + inner
	case *ast.SelectorExpr:
		return exprTypeString(t.X) + "." + t.Sel.Name
	case *ast.IndexExpr:
		return exprTypeString(t.X)
	case *ast.IndexListExpr:
		return exprTypeString(t.X)
	case *ast.ParenExpr:
		return exprTypeString(t.X)
	default:
		return ""
	}
}

func enumerateFuncDecls(lp *loadedPkg) map[funcKey]*ast.FuncDecl {
	out := make(map[funcKey]*ast.FuncDecl)
	for _, f := range lp.files {
		ast.Inspect(f, func(n ast.Node) bool {
			fd, ok := n.(*ast.FuncDecl)
			if !ok || fd.Name == nil || fd.Body == nil {
				return true
			}
			k := keyFromDecl(lp, fd)
			out[k] = fd
			return true
		})
	}
	return out
}

func findFuncDeclByKey(lp *loadedPkg, k funcKey) *ast.FuncDecl {
	for _, decl := range enumerateFuncDecls(lp) {
		if declKey(lp, decl) == k {
			return decl
		}
	}
	return nil
}

func declKey(lp *loadedPkg, fd *ast.FuncDecl) funcKey {
	return keyFromDecl(lp, fd)
}

func collectCallsSyntactic(proj *project, lp *loadedPkg, decl *ast.FuncDecl) []funcKey {
	if decl == nil || decl.Body == nil {
		return nil
	}
	imports := importMap(lp)
	var out []funcKey
	seen := map[funcKey]bool{}

	add := func(k funcKey) {
		if seen[k] {
			return
		}
		seen[k] = true
		out = append(out, k)
	}

	ast.Inspect(decl.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch fun := call.Fun.(type) {
		case *ast.Ident:
			if lp.pkg != nil {
				if obj := lp.pkg.Scope().Lookup(fun.Name); obj != nil {
					if fn, ok := obj.(*types.Func); ok && fn.Pkg() != nil {
						add(funcKey{pkgPath: fn.Pkg().Path(), name: fn.Name()})
						return true
					}
				}
			}
			if calleeLP, ok := proj.pkgs[lp.path]; ok {
				if fd := findFuncByName(calleeLP, fun.Name, ""); fd != nil {
					add(keyFromDecl(calleeLP, fd))
				}
			}
		case *ast.SelectorExpr:
			if id, ok := fun.X.(*ast.Ident); ok {
				if impPath, ok := imports[id.Name]; ok {
					k := funcKey{pkgPath: impPath, name: fun.Sel.Name}
					if proj.inModule(impPath) {
						if calleeLP, ok := proj.pkgs[impPath]; ok {
							if fd := findFuncByName(calleeLP, fun.Sel.Name, ""); fd != nil {
								add(keyFromDecl(calleeLP, fd))
							} else {
								add(k)
							}
						} else {
							add(k)
						}
					} else {
						add(k)
					}
					return true
				}
			}
			if lp.info != nil {
				if sel, ok := lp.info.Selections[fun]; ok && sel.Obj() != nil {
					if fn, ok := sel.Obj().(*types.Func); ok && fn.Pkg() != nil {
						k := funcKey{pkgPath: fn.Pkg().Path(), name: fn.Name()}
						if sig, ok := fn.Type().(*types.Signature); ok {
							if recv := sig.Recv(); recv != nil {
								k.recv = typeString(proj, recv.Type())
							}
						}
						add(k)
					}
				}
			}
		}
		return true
	})
	return out
}

func findFuncByName(lp *loadedPkg, name, recv string) *ast.FuncDecl {
	for _, fd := range enumerateFuncDecls(lp) {
		if fd.Name.Name != name {
			continue
		}
		r := recvTypeString(fd)
		if recv == "" || r == recv || strings.TrimPrefix(r, "*") == strings.TrimPrefix(recv, "*") {
			return fd
		}
	}
	return nil
}
