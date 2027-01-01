package c3

import (
	"path"
	"path/filepath"
	"slices"
	"strings"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"

	"github.com/ingo-eichhorst/agent-readyness/internal/analyzer/shared"
	"github.com/ingo-eichhorst/agent-readyness/internal/parser"
)

// pySourceLayout knows the src folders of a project that hold top-level modules. This is
// the src layout: src/pkg/a.py is imported as pkg.a, because Python finds the installed
// project and not its checkout.
//
// A src folder that is a package itself does not count: one with an __init__.py, and one
// that the project imports by its own name, as in "from src.pkg import f". There,
// "import datasets" means a third-party package and not src/datasets.
type pySourceLayout struct {
	roots   map[string]bool // the src folders
	files   map[string]bool // all Python files
	folders map[string]bool // all folders with a Python file in or below them
}

func newPySourceLayout(files []*parser.ParsedTreeSitterFile) *pySourceLayout {
	layout := &pySourceLayout{
		roots:   make(map[string]bool),
		files:   make(map[string]bool, len(files)),
		folders: make(map[string]bool),
	}
	for _, file := range files {
		relPath := filepath.ToSlash(file.RelPath)
		layout.files[relPath] = true
		for dir := path.Dir(relPath); !layout.folders[dir]; dir = path.Dir(dir) {
			layout.folders[dir] = true
			if path.Base(dir) == "src" {
				layout.roots[dir] = true
			}
		}
	}
	for root := range layout.roots {
		if layout.isPackage(root) {
			delete(layout.roots, root)
		}
	}
	for _, file := range files {
		if len(layout.roots) == 0 {
			break
		}
		layout.dropImportedRoots(file)
	}
	return layout
}

func (l *pySourceLayout) isPackage(folder string) bool {
	return l.files[path.Join(folder, "__init__.py")]
}

// dropImportedRoots removes the src folders that the file imports by their own name.
func (l *pySourceLayout) dropImportedRoots(file *parser.ParsedTreeSitterFile) {
	fromFile := filepath.ToSlash(file.RelPath)
	shared.WalkTree(file.Tree.RootNode(), func(node *tree_sitter.Node) {
		if !slices.Contains(pyImportKinds, node.Kind()) {
			return
		}
		names := make(map[string]bool)
		if node.Kind() == "import_from_statement" {
			pyCollectNamesFromImport(node, file.Content, names)
		}
		for _, modName := range pyImportedModules(node, file.Content) {
			l.dropRootsOnPath(fromFile, modName, names["src"])
		}
	})
}

// dropRootsOnPath removes the src folders that an import passes on the way to its module:
// those in the name of the module, and the folder that a relative import starts from.
// withSrc says that src is one of the imported names, as in "from . import src".
func (l *pySourceLayout) dropRootsOnPath(fromFile, modName string, withSrc bool) {
	folder, name := ".", strings.TrimLeft(modName, ".")
	if dots := len(modName) - len(name); dots > 0 {
		folder = path.Dir(fromFile)
		for range dots - 1 {
			folder = path.Dir(folder)
		}
		delete(l.roots, folder)
	} else if strings.HasPrefix(modName+".", "src.") {
		// Python may have been started next to any src folder above the file.
		for dir := path.Dir(fromFile); dir != "."; dir = path.Dir(dir) {
			delete(l.roots, path.Join(dir, "src"))
		}
	}
	for _, part := range strings.Split(name, ".") {
		folder = path.Join(folder, part)
		delete(l.roots, folder)
	}
	if withSrc {
		delete(l.roots, path.Join(folder, "src"))
	}
}

// searchPath returns what the name of an absolute import is looked up with, in this order:
// the src folders that the file is in, the scanned root, and the src folders next to the
// file or to a folder above it, as for examples/demo.py. Each is a prefix for the name.
// Files in different projects of one repository do not see each other's src folder.
//
// A src folder is left out if a folder closer to the file has a module of that name. If
// Python was started there, as for a script, it finds that one first.
func (l *pySourceLayout) searchPath(fromFile, modName string) []string {
	if len(l.roots) == 0 {
		return []string{""}
	}
	topLevel, _, _ := strings.Cut(modName, ".")
	var inside, beside []string
	isHidden, isPartOfFolder := false, false
	isVisible := func(root string) bool {
		// A folder without __init__.py only hides others of its kind.
		return !isHidden && (!isPartOfFolder || l.hasModule(root, topLevel))
	}
	for dir := path.Dir(fromFile); ; dir = path.Dir(dir) {
		if l.roots[dir] && isVisible(dir) {
			inside = append(inside, pyModulePrefix(dir))
		}
		if !l.isPackage(dir) { // the folder of a package is not where Python looks
			isHidden = isHidden || l.hasModule(dir, topLevel)
			isPartOfFolder = isPartOfFolder || l.folders[path.Join(dir, topLevel)]
		}
		if root := path.Join(dir, "src"); l.roots[root] && !strings.HasPrefix(fromFile, root+"/") && isVisible(root) {
			beside = append(beside, pyModulePrefix(root))
		}
		if dir == "." {
			return slices.Concat(inside, []string{""}, beside)
		}
	}
}

// hasModule reports whether a folder holds name.py or the package name.
func (l *pySourceLayout) hasModule(folder, name string) bool {
	return l.files[path.Join(folder, name+".py")] || l.isPackage(path.Join(folder, name))
}

// pyModulePrefix turns a folder into the start of the names of its modules, with a dot.
func pyModulePrefix(folder string) string {
	return strings.ReplaceAll(folder, "/", ".") + "."
}
