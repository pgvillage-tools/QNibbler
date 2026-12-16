// Command mkdocs makes the documentation folder of a package from docs/: every file
// copied, every .md also as a readable .html page, and the pages that open the manual
// at a chapter (the Help menu uses them). build/package.sh runs it:
//
//	go run ./build/mkdocs -logo internal/report/nibble-logo.png -jump keyboard-and-tips docs <package>/docs
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"QNibbler/internal/mdhtml"
)

func main() {
	logoFile := flag.String("logo", "", "PNG file shown at the top of every page")
	jumps := flag.String("jump", "", "heading ids, separated by commas, that get a page opening the document there")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: mkdocs [-logo file.png] [-jump id,id] SRC DEST")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 2 {
		flag.Usage()
		os.Exit(2)
	}
	var logo []byte
	if *logoFile != "" {
		var err error
		if logo, err = os.ReadFile(*logoFile); err != nil {
			fmt.Fprintln(os.Stderr, "mkdocs:", err)
			os.Exit(1)
		}
	}
	var ids []string
	for _, id := range strings.Split(*jumps, ",") {
		if id = strings.TrimSpace(id); id != "" {
			ids = append(ids, id)
		}
	}
	files, err := mdhtml.BuildDocs(flag.Arg(0), flag.Arg(1), logo, ids)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mkdocs:", err)
		os.Exit(1)
	}
	fmt.Printf("Documentation: %s\n", strings.Join(files, ", "))
}
