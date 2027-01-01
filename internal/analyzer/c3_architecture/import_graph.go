package c3

import (
	"maps"
	"path/filepath"
	"slices"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"

	"github.com/ingo-eichhorst/agent-readyness/internal/analyzer/shared"
	"github.com/ingo-eichhorst/agent-readyness/internal/parser"
)

// moduleFiles maps the name under which a file is imported to its path relative to the
// root. Usually one file has a name, but pkg.py and pkg/__init__.py share one, and so
// do lib.ts and lib/index.ts. The language decides which of them an import means.
type moduleFiles map[string][]string

// importExtractor is implemented by each language to extract import edges from AST nodes.
type importExtractor interface {
	// extractImports returns the files imported by the given AST node, as they are
	// listed in known. Only intra-project imports should be returned; third-party
	// and stdlib imports must be filtered by the implementation. fromFile is the
	// path of the file being parsed (used for relative import resolution).
	extractImports(node *tree_sitter.Node, content []byte, fromFile string, known moduleFiles) []string

	// fileToModule converts a file's RelPath to the name under which it is imported
	// (e.g. dotted Python module name, or normalized TS path).
	fileToModule(filePath string) string

	// isTestFile reports whether the file at this RelPath is a test. Tests are not
	// part of the graph: they depend on the code, the code does not depend on them.
	isTestFile(filePath string) bool
}

// buildImportGraph builds a forward/reverse import graph from parsed Tree-sitter files.
// It is the only place that builds the graph for Python and TypeScript, so everything
// that reads the graph agrees on its files and edges. Each file is a node of its own,
// keyed by its path relative to the root. Test files are left out.
// It delegates language-specific AST interpretation to the provided importExtractor.
// importNodeTypes lists the AST node kinds to visit (e.g. "import_statement"); pass nil
// to visit every node (TypeScript needs call_expression for require() calls).
func buildImportGraph(files []*parser.ParsedTreeSitterFile, importNodeTypes []string, extractor importExtractor) *shared.ImportGraph {
	graph := &shared.ImportGraph{
		Forward: make(map[string][]string),
		Reverse: make(map[string][]string),
	}
	files = shared.FilterTreeSitterFiles(files, extractor.isTestFile)

	// Build map of all known modules so extractors can filter to intra-project.
	known := make(moduleFiles)
	for _, f := range files {
		module := extractor.fileToModule(f.RelPath)
		known[module] = append(known[module], filepath.ToSlash(f.RelPath))
	}

	nodeTypeSet := make(map[string]bool, len(importNodeTypes))
	for _, t := range importNodeTypes {
		nodeTypeSet[t] = true
	}
	filterByType := len(importNodeTypes) > 0

	for _, f := range files {
		root := f.Tree.RootNode()
		from := filepath.ToSlash(f.RelPath)

		shared.WalkTree(root, func(node *tree_sitter.Node) {
			if filterByType && !nodeTypeSet[node.Kind()] {
				return
			}
			targets := extractor.extractImports(node, f.Content, from, known)
			for _, to := range targets {
				if to == from {
					continue
				}
				graph.Forward[from] = appendUnique(graph.Forward[from], to)
				graph.Reverse[to] = appendUnique(graph.Reverse[to], from)
			}
		})
	}

	return graph
}

// detectCircularDeps returns the groups of files or packages that depend on each
// other, largest first. Each group counts once, whatever its size and however many
// loops run through it.
//
// For Go the compiler prevents import cycles, so this returns nothing.
func detectCircularDeps(graph *shared.ImportGraph) [][]string {
	// A node that imports nothing cannot be in a cycle, so the keys are enough.
	return shared.Cycles(slices.Collect(maps.Keys(graph.Forward)), graph.Forward)
}
