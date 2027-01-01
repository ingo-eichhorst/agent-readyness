package c3

import (
	"cmp"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"

	"github.com/ingo-eichhorst/agent-readyness/internal/analyzer/shared"
	"github.com/ingo-eichhorst/agent-readyness/internal/parser"
)

// pySourceRoots returns the folders named src that hold top-level modules, the deepest
// first. This is the src layout: src/pkg/a.py is imported as pkg.a, because Python finds
// the installed project and not its checkout.
//
// A src folder that is a package itself does not count: one with an __init__.py, and one
// that the project imports by its own name, as in "from src.pkg import f". There,
// "import datasets" means a third-party package and not src/datasets.
func pySourceRoots(files []*parser.ParsedTreeSitterFile) []string {
	roots := make(map[string]bool)
	for _, file := range files {
		for dir := path.Dir(filepath.ToSlash(file.RelPath)); dir != "."; dir = path.Dir(dir) {
			if path.Base(dir) == "src" {
				roots[dir] = true
			}
		}
	}
	for _, file := range files {
		if relPath := filepath.ToSlash(file.RelPath); path.Base(relPath) == "__init__.py" {
			delete(roots, path.Dir(relPath))
		}
	}
	for _, file := range files {
		if len(roots) == 0 {
			return nil
		}
		pyDropImportedFolders(roots, file)
	}
	return slices.SortedFunc(maps.Keys(roots), func(a, b string) int {
		return cmp.Or(strings.Count(b, "/")-strings.Count(a, "/"), cmp.Compare(a, b))
	})
}

// pyDropImportedFolders removes the folders that the file imports by their own name.
func pyDropImportedFolders(roots map[string]bool, file *parser.ParsedTreeSitterFile) {
	fromFile := filepath.ToSlash(file.RelPath)
	shared.WalkTree(file.Tree.RootNode(), func(node *tree_sitter.Node) {
		if !slices.Contains(pyImportKinds, node.Kind()) {
			return
		}
		for _, modName := range pyImportedModules(node, file.Content) {
			for root := range roots {
				if pyImportsFolder(fromFile, modName, root) {
					delete(roots, root)
				}
			}
		}
	})
}

// pyImportsFolder reports whether an import reaches a src folder by the name of that
// folder. A relative import does if it starts in the folder or above it. An absolute one
// may start at the scanned root or next to the folder.
func pyImportsFolder(fromFile, modName, root string) bool {
	folder := pyModulePrefix(root)
	if !strings.HasPrefix(modName, ".") {
		return strings.HasPrefix(modName+".", folder) ||
			strings.HasPrefix(modName+".", "src.") && pyIsBelow(fromFile, path.Dir(root))
	}
	dots := modName[:len(modName)-len(strings.TrimLeft(modName, "."))]
	start, _ := pyResolveRelativeImport(fromFile, dots)
	target, ok := pyResolveRelativeImport(fromFile, modName)
	startsBelow := len(start+".") > len(folder) // start is where target begins
	return ok && !startsBelow && strings.HasPrefix(target+".", folder)
}

// searchPath returns what the name of an absolute import is looked up with, in this order:
// the src folders that the file is in, the scanned root, and the src folders next to the
// file or to a folder above it, as for examples/demo.py. Each is a prefix for the name.
// Files in different projects of one repository do not see each other's src folder.
func (e pyImportExtractor) searchPath(fromFile, modName string, known moduleFiles) []string {
	var inside, beside []string
	for _, root := range e.sourceRoots {
		if pyIsBelow(fromFile, root) {
			inside = append(inside, pyModulePrefix(root))
		} else if pyIsBelow(fromFile, path.Dir(root)) {
			beside = append(beside, pyModulePrefix(root))
		}
	}
	// A script finds the modules in its own folder before those of an installed project.
	topLevel, _, _ := strings.Cut(modName, ".")
	if pyKnownModule(pyModulePrefix(path.Dir(fromFile))+topLevel, known) != nil {
		beside = nil
	}
	return slices.Concat(inside, []string{""}, beside)
}

// pyIsBelow reports whether a file is in a folder, both relative to the scanned root.
func pyIsBelow(file, folder string) bool {
	return folder == "." || strings.HasPrefix(file, folder+"/")
}

// pyModulePrefix turns a folder into the start of the names of its modules, with a dot.
func pyModulePrefix(folder string) string {
	return strings.ReplaceAll(folder, "/", ".") + "."
}
