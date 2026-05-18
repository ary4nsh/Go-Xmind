package libs

import (
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"
)

const xmlHeader = `<?xml version="1.0" encoding="UTF-8"?>` + "\n"

func writeOPML(w io.Writer, proj *project, g *callGraph, title string) error {
	roots := g.entryRoots()
	if len(roots) == 0 {
		return fmt.Errorf("no main.main() found in project")
	}

	if _, err := io.WriteString(w, xmlHeader); err != nil {
		return err
	}
	if _, err := io.WriteString(w, "<opml version=\"2.0\">\n"); err != nil {
		return err
	}
	if _, err := io.WriteString(w, "  <head>\n"); err != nil {
		return err
	}
	if _, err := io.WriteString(w, "    <title>"+xmlEscape(title)+"</title>\n"); err != nil {
		return err
	}
	if _, err := io.WriteString(w, "  </head>\n  <body>\n"); err != nil {
		return err
	}

	for _, root := range roots {
		if err := writeOutline(w, 2, g.buildOutline(root, map[funcKey]bool{})); err != nil {
			return err
		}
	}

	if _, err := io.WriteString(w, "  </body>\n</opml>\n"); err != nil {
		return err
	}
	return nil
}

func writeOutline(w io.Writer, depth int, node outline) error {
	indent := strings.Repeat("  ", depth)
	text := xmlEscape(node.Text)
	if len(node.Children) == 0 {
		_, err := fmt.Fprintf(w, "%s<outline text=\"%s\"/>\n", indent, text)
		return err
	}
	if _, err := fmt.Fprintf(w, "%s<outline text=\"%s\">\n", indent, text); err != nil {
		return err
	}
	for _, child := range node.Children {
		if err := writeOutline(w, depth+1, child); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(w, "%s</outline>\n", indent)
	return err
}

func xmlEscape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "\"", "&quot;")
	return s
}

type outline struct {
	Text     string
	Children []outline
}

func (g *callGraph) entryRoots() []funcKey {
	var roots []funcKey
	for k := range g.funcs {
		lp := g.proj.pkgs[k.pkgPath]
		if lp == nil || lp.name != "main" || !g.proj.isPrimaryMainPkg(k.pkgPath) {
			continue
		}
		if k.name == "main" || k.name == "init" {
			roots = append(roots, k)
		}
	}
	sort.Slice(roots, func(i, j int) bool {
		if roots[i].name == "main" {
			return true
		}
		if roots[j].name == "main" {
			return false
		}
		return roots[i].name < roots[j].name
	})
	return roots
}

func (g *callGraph) buildOutline(k funcKey, stack map[funcKey]bool) outline {
	node := outline{Text: g.displayLabel(k)}
	if stack[k] {
		return node
	}
	stack[k] = true
	defer delete(stack, k)

	callees := append([]funcKey(nil), g.callees[k]...)
	sort.Slice(callees, func(i, j int) bool {
		return g.displayLabel(callees[i]) < g.displayLabel(callees[j])
	})

	for _, callee := range callees {
		if g.isProject(callee) && g.funcs[callee] {
			node.Children = append(node.Children, g.buildOutline(callee, stack))
			continue
		}
		if !g.isProject(callee) {
			node.Children = append(node.Children, outline{Text: g.displayLabel(callee)})
		}
	}
	return node
}

func projectName(proj *project) string {
	if proj.modulePath != "" {
		return pathBase(proj.modulePath)
	}
	return filepath.Base(proj.root)
}

func defaultOutputPath(proj *project) string {
	return sanitizeFilename(projectName(proj)) + "-callgraph.opml"
}

func sanitizeFilename(name string) string {
	const invalid = `\/:*?"<>|`
	name = strings.TrimSpace(name)
	var b strings.Builder
	for _, r := range name {
		if strings.ContainsRune(invalid, r) {
			b.WriteByte('-')
			continue
		}
		b.WriteRune(r)
	}
	if s := strings.Trim(b.String(), ". "); s != "" {
		return s
	}
	return "project"
}

func projectTitle(proj *project) string {
	if proj.modulePath != "" {
		return proj.modulePath + " — call graph"
	}
	return "Go project — call graph"
}
