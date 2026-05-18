package libs

import (
	"os"
	"path/filepath"
)

// Generate analyzes the project at root and writes the call-graph OPML file.
// It returns the path of the written file.
func Generate(root string) (string, error) {
	proj, err := loadProject(root)
	if err != nil {
		return "", err
	}

	graph := buildCallGraph(proj)
	outPath := filepath.Join(root, defaultOutputPath(proj))

	f, err := os.Create(outPath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	if err := writeOPML(f, proj, graph, projectTitle(proj)); err != nil {
		return "", err
	}
	return outPath, nil
}
