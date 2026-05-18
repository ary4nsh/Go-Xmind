package libs

import (
	"fmt"
	"go/types"
)

func typeString(proj *project, t types.Type) string {
	return types.TypeString(t, func(p *types.Package) string {
		if p == nil {
			return ""
		}
		return packageName(proj, p.Path())
	})
}

func formatFuncLabel(proj *project, fn *types.Func, rootInit bool) string {
	if fn.Pkg() == nil {
		return fn.Name() + "()"
	}
	k := funcKey{pkgPath: fn.Pkg().Path(), name: fn.Name()}
	if sig, ok := fn.Type().(*types.Signature); ok {
		if recv := sig.Recv(); recv != nil {
			k.recv = typeString(proj, recv.Type())
		}
	}
	return formatKeyLabelEx(proj, k, rootInit)
}

func formatKeyLabel(proj *project, k funcKey) string {
	return formatKeyLabelEx(proj, k, false)
}

func formatKeyLabelEx(proj *project, k funcKey, rootInit bool) string {
	if k.name == "init" && rootInit {
		return k.pkgPath + ".init()"
	}
	if k.recv != "" {
		return fmt.Sprintf("(%s).%s()", k.recv, k.name)
	}

	inMod := proj.inModule(k.pkgPath)
	pkgName := packageName(proj, k.pkgPath)

	if inMod && pkgName == "main" {
		if k.name == "main" {
			return "main.main()"
		}
		return k.name + "()"
	}

	if inMod {
		return pkgName + "." + k.name + "()"
	}

	// Standard library and third-party: short package name.
	if pkgName != "" {
		return pkgName + "." + k.name + "()"
	}
	return k.pkgPath + "." + k.name + "()"
}

func packageName(proj *project, importPath string) string {
	if lp, ok := proj.pkgs[importPath]; ok {
		return lp.name
	}
	if proj.importNames != nil {
		if name, ok := proj.importNames[importPath]; ok {
			return name
		}
	}
	return pathBase(importPath)
}
