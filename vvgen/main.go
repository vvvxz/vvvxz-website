package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"path/filepath"

	mkd "github.com/gomarkdown/markdown"
	"github.com/gomarkdown/markdown/html"
	"github.com/gomarkdown/markdown/parser"
)

// Exits if there is an error.
func check(e error) {
	if e != nil {
		// panic(e)
		fmt.Fprintf(os.Stderr, "error: %v\n", e)
		os.Exit(1)
	}
}

// Check if a path is to a directory.
// Exits if path is invalid. This is fine because the code should exit.
func isDir(s string) bool {
	stat, err := os.Stat(s)
	check(err)

	return stat.IsDir()
}

// A target file to be converted to HTML.
type target struct {
	fd   *os.File
	name string
}

// Taken from the documentation.
func mdToHTML(md []byte) []byte {
	// create markdown parser with extensions
	extensions := parser.CommonExtensions | parser.AutoHeadingIDs | parser.NoEmptyLineBeforeBlock | parser.Footnotes
	p := parser.NewWithExtensions(extensions)
	doc := p.Parse(md)

	// create HTML renderer with extensions
	htmlFlags := html.CommonFlags | html.HrefTargetBlank | html.FootnoteReturnLinks | html.LazyLoadImages
	opts := html.RendererOptions{Flags: htmlFlags}
	renderer := html.NewRenderer(opts)

	return mkd.Render(doc, renderer)
}

func main() {
	var err error

	var paths []string
	var dest string
	var template *os.File
	// Prompt if user give no arguments
	if len(os.Args) == 1 {
		fmt.Print("Usage: vvgen [TEMPLATE] [DESTINATION] [TARGETS]\n")
		os.Exit(0)
	}

	// Check for no template flag
	var args []string
	noTemplate := slices.Index(os.Args, "-p")
	if noTemplate > -1 {
		args = slices.Delete(os.Args, noTemplate, noTemplate+1)
		template = nil
	} else {
		// Attempt to open the template
		temp_path := os.Args[1]
		if isDir(temp_path) {
			fmt.Fprintf(os.Stderr, "error: template %q is a directory\n", dest)
			os.Exit(1)
		}

		// Open the template, don't read until the other checks have finished
		template, err = os.Open(temp_path)
		check(err)

		args = os.Args[1:] // We can do this because the following code will just ignore the first element.
	}

	// If there are no args, set destination to current directory
	if len(args) > 1 {
		dest = args[1]
		if !isDir(dest) {
			fmt.Fprintf(os.Stderr, "error: destination %q is not a directory\n", dest)
			os.Exit(1)
		}
	} else {
		dest, err = os.Getwd()
		check(err)
	}

	// If there are no args besides the destination,
	// set the path to the current working directory
	if len(args) > 2 {
		paths = args[2:]
	} else {
		wd, err := os.Getwd()
		check(err)
		paths = append(paths, wd)
	}

	// Loop through paths and look for directories
	// If there is a directory, add the files to the paths
	// Don't add more directories
	// If it is not a directory, add it to targets
	var targets []target
	for i := 0; i < len(paths); i++ { // using a c-style for loop because len(paths) could change
		path := paths[i]
		// Is a directory
		if isDir(path) {
			entries, err := os.ReadDir(path)
			check(err)

			for _, e := range entries {
				if !e.IsDir() {
					paths = append(paths, e.Name())
				}
			}
		} else {
			// Is not a directory
			// Must be .md file
			ext := filepath.Ext(path)
			base := filepath.Base(path)
			if ext != ".md" {
				continue
			}
			fd, err := os.Open(path)
			check(err)
			tgt := target{
				fd:   fd,
				name: strings.TrimSuffix(base, ext),
			}
			targets = append(targets, tgt)
		}
	}

	keyword := []byte("<!-- ... -->")

	// Checks have finished, time to start reading template_data
	// Read from template first.
	var template_data []byte
	if template != nil {
		template_data, err = io.ReadAll(template)
		check(err)
		template.Close()
	} else {
		template_data = bytes.Clone(keyword)
	}

	// Scan for keyword: <!-- ... -->
	pos := bytes.Index(template_data, keyword)
	if pos < 0 {
		fmt.Fprintf(os.Stderr, "error: template %q does not have keyword %q\n", dest, keyword)
		os.Exit(1)
	}

	// Convert targets, merge with template, and write to dest
	for _, target := range targets {
		target_data, err := io.ReadAll(target.fd)
		check(err)
		target.fd.Close()

		insert_html := mdToHTML(target_data)
		file_data := make([]byte, 0, len(template_data)+len(insert_html)-len(keyword))
		file_data = append(file_data, template_data[:pos]...)
		file_data = append(file_data, insert_html...)
		file_data = append(file_data, template_data[pos+len(keyword):]...)

		file_path := filepath.Clean(dest) + "/" + target.name + ".html"
		err = os.WriteFile(file_path, file_data, 0644)
		check(err)

		cwd, err := os.Getwd()
		check(err)

		// Please fix this hellish code later
		path, err := filepath.Abs(file_path)
		check(err)
		rel_path, err := filepath.Rel(cwd, path)
		check(err)
		fmt.Printf("Converted %q to --> %q\n", target.name+".md", rel_path)
	}
}
