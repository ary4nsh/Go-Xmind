package main

import (
	"fmt"
	"os"
	"path/filepath"

	"go-xmind/libs"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintf(os.Stderr, "usage: %s /path/to/project\n", filepath.Base(os.Args[0]))
		os.Exit(2)
	}

	outPath, err := libs.Generate(os.Args[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}

	fmt.Printf("wrote %s\n", outPath)
}
