// Package c3 analyzes C3 (Architecture) metrics for agent-readiness.
//
// C3 measures architectural complexity for Python codebases using Tree-sitter.
//
// Python-specific architectural patterns:
// - Imports use dotted module paths (e.g., "from pkg.sub import foo")
// - Relative imports with dots ("from .sibling import bar", "from ..parent import baz")
// - __init__.py files stand for their package; "from . import x" there can close a cycle
// - Dynamic imports (importlib, __import__) cannot be statically analyzed
// - site-packages and stdlib imports must be filtered (external dependencies)
// - __all__ list defines public API (unlike TypeScript's explicit export keyword)
//
// This file handles Python's import semantics and package structure for dependency
// analysis and dead code detection.
package c3

import (
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"

	"github.com/ingo-eichhorst/agent-readyness/internal/analyzer/shared"
	"github.com/ingo-eichhorst/agent-readyness/internal/parser"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// isTestFileByPath checks if a file path indicates a test file.
func isTestFileByPath(path string) bool {
	return shared.IsTestFileByPath(path)
}

// pyBuildImportGraph builds an import graph from Python files without tests.
//
// It tracks intra-project imports only (skips stdlib/third-party).
//
// Python-specific import edge cases:
// - Relative imports (from . import foo) start at the package the file is in
// - "from pkg import name" means the module pkg.name if there is one, otherwise pkg
// - Deferred imports (import inside function) still create dependencies for analysis
// - "from X import *" creates dependencies even without explicit names listed
//
// Absolute imports are looked up from the scanned root, and from the src folders that
// Python has on its path when the project is installed (see pySourceRoots).
//
// Python's import system technically supports cycles via deferred imports, but
// they still indicate poor architecture that confuses agents trying to understand
// module boundaries and dependency flow.
func pyBuildImportGraph(files []*parser.ParsedTreeSitterFile) *shared.ImportGraph {
	extractor := pyImportExtractor{sourceRoots: pySourceRoots(files)}
	return buildImportGraph(files, pyImportKinds, extractor)
}

// pyImportKinds are the syntax nodes that import something.
var pyImportKinds = []string{"import_statement", "import_from_statement"}

// pyImportExtractor implements importExtractor for Python source files.
type pyImportExtractor struct {
	sourceRoots []string // folders named src that hold top-level modules, the deepest first
}

// fileToModule converts a Python file rel path to its dotted module name.
func (pyImportExtractor) fileToModule(filePath string) string {
	return pyFileToModule(filePath)
}

// isTestFile reports whether the file is a Python test.
func (pyImportExtractor) isTestFile(filePath string) bool {
	return isTestFileByPath(filePath)
}

// extractImports returns intra-project module targets from Python import AST nodes.
func (e pyImportExtractor) extractImports(node *tree_sitter.Node, content []byte, fromFile string, known moduleFiles) []string {
	switch node.Kind() {
	case "import_statement":
		return e.extractImportStatement(node, content, fromFile, known)
	case "import_from_statement":
		return e.extractImportFromStatement(node, content, fromFile, known)
	}
	return nil
}

// extractImportStatement finds the modules of "import foo" / "import foo.bar" nodes.
func (e pyImportExtractor) extractImportStatement(node *tree_sitter.Node, content []byte, fromFile string, known moduleFiles) []string {
	var targets []string
	for _, modName := range pyImportedModules(node, content) {
		for _, prefix := range e.searchPath(fromFile, modName, known) {
			if found := pyKnownModule(prefix+modName, known); found != nil {
				targets = append(targets, found...)
				break
			}
		}
	}
	return targets
}

// extractImportFromStatement finds the modules of "from foo import bar" nodes.
func (e pyImportExtractor) extractImportFromStatement(node *tree_sitter.Node, content []byte, fromFile string, known moduleFiles) []string {
	modules := pyImportedModules(node, content)
	if len(modules) == 0 {
		return nil
	}
	modName, prefixes := modules[0], []string{""}
	if strings.HasPrefix(modName, ".") {
		resolved, ok := pyResolveRelativeImport(fromFile, modName)
		if !ok {
			return nil
		}
		modName = resolved
	} else {
		prefixes = e.searchPath(fromFile, modName, known)
	}

	names := make(map[string]bool)
	pyCollectNamesFromImport(node, content, names)
	for _, prefix := range prefixes {
		if found := pyKnownNames(prefix+modName, slices.Sorted(maps.Keys(names)), known); found != nil {
			return found
		}
	}
	return nil
}

// pyImportedModules returns the modules that an import statement names, as they are
// written: "pkg.sub", or "..sub" for a relative import.
func pyImportedModules(node *tree_sitter.Node, content []byte) []string {
	var modules []string
	for i := uint(0); i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil {
			continue
		}
		if child.Kind() == "aliased_import" {
			child = child.ChildByFieldName("name")
		}
		if child == nil || (child.Kind() != "dotted_name" && child.Kind() != "relative_import") {
			continue
		}
		// Python allows spaces around the dots, as in "from . core import load".
		modules = append(modules, strings.Join(strings.Fields(shared.NodeText(child, content)), ""))
		if node.Kind() == "import_from_statement" {
			break // what follows are the imported names
		}
	}
	return modules
}

// pyKnownNames returns the files that "from module import names" leads to. Each name is
// looked up on its own: in "from pkg import b, VERSION", b may be the module pkg/b.py
// while VERSION is defined in pkg/__init__.py. Without names it is "import *".
func pyKnownNames(modName string, names []string, known moduleFiles) []string {
	if len(names) == 0 {
		return pyKnownModule(modName, known)
	}
	var targets []string
	for _, name := range names {
		found := pyKnownModule(strings.TrimPrefix(modName+"."+name, "."), known)
		if found == nil {
			found = pyKnownModule(modName, known)
		}
		targets = append(targets, found...)
	}
	return targets
}

// pyKnownModule returns the file of a module, or nil if the project has none.
// The empty name is the scanned root, which is a package if it holds an __init__.py.
// Of pkg/__init__.py and pkg.py, Python imports the package.
func pyKnownModule(modName string, known moduleFiles) []string {
	if modName == "" {
		modName = "__init__"
	}
	files := known[modName]
	for _, file := range files {
		if path.Base(file) == "__init__.py" {
			return []string{file}
		}
	}
	if len(files) == 0 {
		return nil
	}
	return files[:1]
}

// pyFileToModule converts a file relative path to a Python module name.
// e.g., "utils.py" -> "utils", "pkg/sub/foo.py" -> "pkg.sub.foo"
func pyFileToModule(relPath string) string {
	// Remove .py extension
	name := strings.TrimSuffix(relPath, ".py")
	name = strings.TrimSuffix(name, ".pyi")
	// Replace path separators with dots
	name = strings.ReplaceAll(name, string(os.PathSeparator), ".")
	name = strings.ReplaceAll(name, "/", ".")
	// Remove __init__ suffix
	name = strings.TrimSuffix(name, ".__init__")
	return name
}

// pyResolveRelativeImport resolves a relative import to an absolute module name.
// One dot is the package the file is in, which is its folder for modules and for
// __init__.py alike. Each further dot goes up one package. The name is empty for
// the scanned root; ok is false if the import leaves the scanned root.
func pyResolveRelativeImport(fromFile, relImport string) (modName string, ok bool) {
	rest := strings.TrimLeft(relImport, ".")
	levelsUp := len(relImport) - len(rest) - 1

	var parts []string
	if dir := filepath.ToSlash(filepath.Dir(fromFile)); dir != "." {
		parts = strings.Split(dir, "/")
	}
	if levelsUp > len(parts) {
		return "", false
	}
	parts = parts[:len(parts)-levelsUp]
	if rest != "" {
		parts = append(parts, rest)
	}
	return strings.Join(parts, "."), true
}

// pyDetectDeadCode finds top-level functions and classes not imported by other files.
//
// Why dead code matters for agents: Unused exports inflate the API surface agents
// must parse and understand. Dead code also creates false leads during debugging
// ("this function looks relevant but isn't actually called anywhere"). Pruning
// dead exports focuses agent attention on the active codebase.
//
// Python-specific considerations:
// - __all__ list defines public API (if present, only those names are "public")
// - Private names (starting with _) are excluded by convention
// - Decorated definitions (@decorator) are unwrapped to find the actual def/class
//
// Limitation: Jupyter notebooks cannot be analyzed (dynamic execution model).
// pyDeadCodeExtractor implements deadCodeExtractor for Python files.
type pyDeadCodeExtractor struct{}

func pyDetectDeadCode(files []*parser.ParsedTreeSitterFile) []types.DeadExport {
	return detectTreeSitterDeadCode(files, pyDeadCodeExtractor{})
}

func (e pyDeadCodeExtractor) collectDefinitions(files []*parser.ParsedTreeSitterFile) []codeDefinition {
	return pyCollectTopLevelDefs(files)
}

func (e pyDeadCodeExtractor) collectImportedNames(files []*parser.ParsedTreeSitterFile) map[string]bool {
	return pyCollectImportedNames(files)
}

// pyCollectTopLevelDefs collects all public top-level function and class definitions.
func pyCollectTopLevelDefs(files []*parser.ParsedTreeSitterFile) []codeDefinition {
	var defs []codeDefinition
	for _, f := range files {
		if isTestFileByPath(f.RelPath) {
			continue
		}
		root := f.Tree.RootNode()
		for i := uint(0); i < root.ChildCount(); i++ {
			child := root.Child(i)
			if child == nil {
				continue
			}
			if d, ok := pyExtractDefinition(child, f.Content, f.RelPath); ok {
				defs = append(defs, d)
			}
		}
	}
	return defs
}

// pyExtractDefinition extracts a definition from a top-level AST node if it is a public function or class.
func pyExtractDefinition(node *tree_sitter.Node, content []byte, relPath string) (codeDefinition, bool) {
	kind := node.Kind()
	var nameNode *tree_sitter.Node
	var defKind string

	switch kind {
	case "function_definition":
		nameNode = node.ChildByFieldName("name")
		defKind = "func"
	case "class_definition":
		nameNode = node.ChildByFieldName("name")
		defKind = "type"
	case "decorated_definition":
		nameNode, defKind = pyUnwrapDecoratedDef(node)
	}

	if nameNode == nil {
		return codeDefinition{}, false
	}

	name := shared.NodeText(nameNode, content)
	if strings.HasPrefix(name, "_") {
		return codeDefinition{}, false
	}

	return codeDefinition{
		Name: name,
		File: relPath,
		Line: int(nameNode.StartPosition().Row) + 1,
		Kind: defKind,
	}, true
}

// pyUnwrapDecoratedDef unwraps a decorated_definition to find the inner function or class name node.
func pyUnwrapDecoratedDef(node *tree_sitter.Node) (*tree_sitter.Node, string) {
	for j := uint(0); j < node.ChildCount(); j++ {
		inner := node.Child(j)
		if inner == nil {
			continue
		}
		switch inner.Kind() {
		case "function_definition":
			return inner.ChildByFieldName("name"), "func"
		case "class_definition":
			return inner.ChildByFieldName("name"), "type"
		}
	}
	return nil, ""
}

// pyCollectImportedNames gathers all names imported via import_from_statement across files.
func pyCollectImportedNames(files []*parser.ParsedTreeSitterFile) map[string]bool {
	importedNames := make(map[string]bool)
	for _, f := range files {
		root := f.Tree.RootNode()
		shared.WalkTree(root, func(node *tree_sitter.Node) {
			if node.Kind() != "import_from_statement" {
				return
			}
			pyCollectNamesFromImport(node, f.Content, importedNames)
		})
	}
	return importedNames
}

// pyCollectNamesFromImport extracts imported symbol names from a single import_from_statement.
// The module and the plain names are all dotted_name nodes, so the module is told
// apart by its field: in "from app.core import load", only load is an imported name.
func pyCollectNamesFromImport(node *tree_sitter.Node, content []byte, names map[string]bool) {
	module := node.ChildByFieldName("module_name")
	for i := uint(0); i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil {
			continue
		}
		switch child.Kind() {
		case "aliased_import":
			nameNode := child.ChildByFieldName("name")
			if nameNode != nil {
				names[shared.NodeText(nameNode, content)] = true
			}
		case "dotted_name":
			if module != nil && child.StartByte() == module.StartByte() {
				continue
			}
			names[shared.NodeText(child, content)] = true
		}
	}
}

// appendUnique appends s to slice only if not already present.
func appendUnique(slice []string, s string) []string {
	for _, existing := range slice {
		if existing == s {
			return slice
		}
	}
	return append(slice, s)
}
