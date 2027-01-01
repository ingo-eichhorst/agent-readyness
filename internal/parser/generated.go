package parser

import (
	"go/ast"
	"go/token"
	"go/types"
	"log"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/ingo-eichhorst/agent-readyness/internal/gosource"
	"github.com/ingo-eichhorst/agent-readyness/internal/termtext"
)

// isTestMain reports whether pkg is the main package that the go command writes
// to run the tests of another package. Its ID is "q.test" for a tested package q,
// ForTest is empty, and its only file lies in the build cache. A handwritten
// command in a directory called "x.test" has its files in that directory.
func isTestMain(pkg *packages.Package) bool {
	return pkg.Name == "main" && strings.HasSuffix(pkg.ID, ".test") &&
		!slices.ContainsFunc(pkg.GoFiles, func(goFile string) bool {
			return filepath.Dir(goFile) == pkg.Dir
		})
}

// removeGeneratedFiles takes generated files out of GoFiles, Syntax and Imports.
// Types and TypesInfo stay complete, so the other files keep their type information.
// It returns false if the package had only generated files.
func removeGeneratedFiles(pkg *ParsedPackage) bool {
	// All files of a package share one directory, so base names are unique.
	handwritten := make(map[string]bool, len(pkg.GoFiles))
	var goFiles []string
	for _, goFile := range pkg.GoFiles {
		generated, err := gosource.IsGenerated(goFile)
		if err != nil {
			log.Printf("warning: %s: failed to check generated status: %s", termtext.Name(goFile), termtext.Name(err.Error()))
		}
		handwritten[filepath.Base(goFile)] = !generated
		if !generated {
			goFiles = append(goFiles, goFile)
		}
	}

	var syntax []*ast.File
	for _, file := range pkg.Syntax {
		if handwritten[sourceName(pkg.Fset, file, handwritten)] {
			syntax = append(syntax, file)
		}
	}

	if len(goFiles) == len(pkg.GoFiles) && len(syntax) == len(pkg.Syntax) {
		return true
	}
	pkg.GoFiles = goFiles
	pkg.Syntax = syntax
	pkg.Imports = importsOf(syntax, pkg.Imports)
	return len(goFiles) > 0
}

// sourceName returns the base name of the package file that a syntax tree stands for.
//
// Usually that is the parsed file itself. A file that imports "C" is parsed from a
// copy in the build cache, which carries cgo's own "Code generated" header and names
// the original in a //line directive. The header of that copy says nothing about the
// original, so callers must look the name up instead of asking the syntax tree.
func sourceName(fset *token.FileSet, file *ast.File, known map[string]bool) string {
	name := filepath.Base(fset.File(file.FileStart).Name())
	if _, ok := known[name]; ok {
		return name
	}
	return filepath.Base(fset.Position(file.Package).Filename)
}

// importsOf returns the entries of imports that the given files import.
func importsOf(files []*ast.File, imports map[string]*packages.Package) map[string]*packages.Package {
	used := make(map[string]*packages.Package)
	for _, file := range files {
		for _, spec := range file.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				continue
			}
			if imported, ok := imports[path]; ok {
				used[path] = imported
			}
		}
	}
	return used
}

// dropEmptied removes source packages that have no files and whose tests were all
// generated. A directory with only tests is loaded as such a package plus its test
// variants, so without this step the shell of a dropped package would stay.
func dropEmptied(kept, generated []*ParsedPackage) []*ParsedPackage {
	onlyGeneratedTests := make(map[string]bool)
	for _, pkg := range generated {
		onlyGeneratedTests[pkg.ForTest] = true
	}
	for _, pkg := range kept {
		delete(onlyGeneratedTests, pkg.ForTest)
	}
	return slices.DeleteFunc(kept, func(pkg *ParsedPackage) bool {
		return pkg.ForTest == "" && len(pkg.GoFiles) == 0 && onlyGeneratedTests[pkg.PkgPath]
	})
}

// recordGeneratedUses notes in each source package which of its objects a package
// with only generated files uses. That package is not analyzed, but without this
// note C3 would call a handwritten export dead although generated code needs it.
func recordGeneratedUses(generated *ParsedPackage, sources map[string]*ParsedPackage) {
	if generated.TypesInfo == nil || generated.ForTest != "" {
		return // a use by tests does not keep an export alive, generated or not
	}
	for _, obj := range generated.TypesInfo.Uses {
		if obj.Pkg() == nil {
			continue
		}
		source, ok := sources[obj.Pkg().Path()]
		if !ok {
			continue
		}
		if source.UsedByGenerated == nil {
			source.UsedByGenerated = make(map[types.Object]bool)
		}
		source.UsedByGenerated[obj] = true
	}
}

// Declares reports whether obj is declared in one of the files in Syntax. Types
// also knows the objects of generated files, and this tells them apart.
func (p *ParsedPackage) Declares(obj types.Object) bool {
	return slices.ContainsFunc(p.Syntax, func(file *ast.File) bool {
		return file.FileStart <= obj.Pos() && obj.Pos() < file.FileEnd
	})
}
