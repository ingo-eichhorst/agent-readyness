package c3

import (
	"bytes"
	"go/ast"
	"go/token"
	gotypes "go/types"
	"maps"
	"path/filepath"
	"slices"

	"github.com/ingo-eichhorst/agent-readyness/internal/analyzer/shared"
	"github.com/ingo-eichhorst/agent-readyness/internal/parser"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// addImportGraph adds the files of a Python or TypeScript project and their imports to
// the code graph. Files must not contain tests.
func addImportGraph(code *types.CodeGraph, files []*parser.ParsedTreeSitterFile, imports *shared.ImportGraph) {
	for _, file := range files {
		code.Files[filepath.ToSlash(file.RelPath)] = lineCount(file.Content)
	}
	for file, targets := range imports.Forward {
		code.FileDeps[file] = slices.Sorted(slices.Values(targets))
	}
}

// lineCount returns the number of lines. The last one may end with a newline or not.
func lineCount(content []byte) int {
	lines := bytes.Count(content, []byte("\n"))
	if len(content) > 0 && content[len(content)-1] != '\n' {
		lines++
	}
	return lines
}

// addGoCode adds the Go files of a project, their named types and what both use to the
// code graph. The type checker knows where each name is declared, so the edges also
// cover files of the same package, which never import each other.
func addGoCode(code *types.CodeGraph, pkgs []*parser.ParsedPackage, target *types.AnalysisTarget) {
	known := make(map[string]types.SourceFile, len(target.Files))
	for _, file := range target.Files {
		known[file.Path] = file
	}
	collector := &goCollector{
		files:     make(map[string]string),
		classes:   code.Classes,
		fileDeps:  make(edgeSet),
		classDeps: make(edgeSet),
		origins:   make(map[gotypes.Object]goOrigin),
	}
	for _, pkg := range pkgs {
		for _, goFile := range pkg.GoFiles {
			if file, ok := known[goFile]; ok {
				relPath := filepath.ToSlash(file.RelPath)
				collector.files[goFile] = relPath
				code.Files[relPath] = lineCount(file.Content)
			}
		}
	}
	// All classes have to be known before the first edge to one of them is added.
	for _, pkg := range pkgs {
		collector.addClasses(pkg)
	}
	for _, pkg := range pkgs {
		collector.addDependencies(pkg)
	}
	collector.fileDeps.addTo(code.FileDeps)
	collector.classDeps.addTo(code.ClassDeps)
}

// goCollector gathers the files and named types of a Go module and their edges.
type goCollector struct {
	files     map[string]string // absolute path -> path relative to the root
	classes   map[string]string // named type -> file that declares it
	fileDeps  edgeSet
	classDeps edgeSet
	origins   map[gotypes.Object]goOrigin // every object is looked up once
}

// goOrigin says where an object comes from. Both fields are empty for everything outside
// the source files of the module.
type goOrigin struct {
	file  string // file that declares the object
	class string // the named type it is, or the receiver type if it is a method
}

// addClasses records the named types that a package declares at the top level. Types
// inside functions do not count, and neither do aliases, which only rename a type.
func (c *goCollector) addClasses(pkg *parser.ParsedPackage) {
	if pkg.Types == nil {
		return
	}
	scope := pkg.Types.Scope()
	for _, name := range scope.Names() {
		typeName, ok := scope.Lookup(name).(*gotypes.TypeName)
		if !ok || typeName.IsAlias() {
			continue
		}
		if file := c.fileAt(pkg.Fset, typeName.Pos()); file != "" {
			c.classes[className(typeName)] = file
		}
	}
}

// addDependencies records what the files and the named types of a package use.
func (c *goCollector) addDependencies(pkg *parser.ParsedPackage) {
	if pkg.TypesInfo == nil {
		return
	}
	for _, syntax := range pkg.Syntax {
		file := c.fileAt(pkg.Fset, syntax.Package)
		if file == "" {
			continue
		}
		c.eachUse(pkg, syntax, func(used goOrigin) {
			c.fileDeps.add(file, used.file)
		})
		for _, decl := range syntax.Decls {
			c.addClassDependencies(pkg, decl)
		}
	}
}

// addClassDependencies records what the type declarations and methods in decl use.
// Free functions, variables and constants belong to no class.
func (c *goCollector) addClassDependencies(pkg *parser.ParsedPackage, decl ast.Decl) {
	addFrom := func(name *ast.Ident, node ast.Node) {
		if class := c.origin(pkg, pkg.TypesInfo.Defs[name]).class; class != "" {
			c.eachUse(pkg, node, func(used goOrigin) {
				c.classDeps.add(class, used.class)
			})
		}
	}
	switch decl := decl.(type) {
	case *ast.FuncDecl:
		addFrom(decl.Name, decl)
	case *ast.GenDecl:
		for _, spec := range decl.Specs {
			if typeSpec, ok := spec.(*ast.TypeSpec); ok && !typeSpec.Assign.IsValid() {
				addFrom(typeSpec.Name, typeSpec)
			}
		}
	}
}

// eachUse calls visit with the origin of every name that node uses.
func (c *goCollector) eachUse(pkg *parser.ParsedPackage, node ast.Node, visit func(goOrigin)) {
	ast.Inspect(node, func(child ast.Node) bool {
		if name, ok := child.(*ast.Ident); ok {
			if object := pkg.TypesInfo.Uses[name]; object != nil {
				visit(c.origin(pkg, object))
			}
		}
		return true
	})
}

// origin looks an object up, or returns the zero value for nil.
func (c *goCollector) origin(pkg *parser.ParsedPackage, object gotypes.Object) goOrigin {
	if object == nil {
		return goOrigin{}
	}
	if origin, seen := c.origins[object]; seen {
		return origin
	}
	origin := goOrigin{file: c.fileAt(pkg.Fset, object.Pos())}
	if class := classOf(object); class != nil {
		if name := className(class); c.classes[name] != "" {
			origin.class = name
		}
	}
	c.origins[object] = origin
	return origin
}

// fileAt returns the source file of the module at a position, or "".
func (c *goCollector) fileAt(fset *token.FileSet, pos token.Pos) string {
	if !pos.IsValid() || fset == nil {
		return ""
	}
	file := fset.File(pos)
	if file == nil {
		return ""
	}
	if relPath, ok := c.files[file.Name()]; ok {
		return relPath
	}
	// A file that imports "C" is parsed from a copy that names the original.
	return c.files[file.Position(pos).Filename]
}

// classOf returns the named type that an object stands for: the type itself for a type
// name, the receiver type for a method, and nil for everything else. An alias leads to
// the type it renames, and an instance of a generic type to its declaration.
func classOf(object gotypes.Object) *gotypes.TypeName {
	var typ gotypes.Type
	switch object := object.(type) {
	case *gotypes.TypeName:
		typ = object.Type()
	case *gotypes.Func:
		receiver := object.Signature().Recv()
		if receiver == nil {
			return nil
		}
		typ = receiver.Type()
		if pointer, ok := gotypes.Unalias(typ).(*gotypes.Pointer); ok {
			typ = pointer.Elem()
		}
	default:
		return nil
	}
	named, ok := gotypes.Unalias(typ).(*gotypes.Named)
	if !ok {
		return nil
	}
	name := named.Obj() // the declaration, also for an instance of a generic type
	if name.Pkg() == nil || name.Parent() != name.Pkg().Scope() {
		return nil // built in, or declared inside a function
	}
	return name
}

// className returns the unique name of a named type: its import path and its name.
func className(name *gotypes.TypeName) string {
	return name.Pkg().Path() + "." + name.Name()
}

// edgeSet collects edges without duplicates.
type edgeSet map[string]map[string]bool

// add records that one node uses another. Empty names and edges to itself are ignored.
func (e edgeSet) add(from, to string) {
	if from == "" || to == "" || from == to {
		return
	}
	if e[from] == nil {
		e[from] = make(map[string]bool)
	}
	e[from][to] = true
}

// addTo writes the edges to lists in a fixed order.
func (e edgeSet) addTo(deps map[string][]string) {
	for from, targets := range e {
		deps[from] = slices.Sorted(maps.Keys(targets))
	}
}
