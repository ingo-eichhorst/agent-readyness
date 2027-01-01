// Package c3 analyzes C3 (Architecture) metrics for agent-readiness.
//
// C3 measures architectural complexity: directory depth, module fanout, circular
// dependencies, and dead code. Poor architecture forces agents to understand
// large dependency graphs before making changes, increasing error rates.
//
// TypeScript-specific challenges:
// - Imports use relative paths ("./" "../") unlike Go's package-based imports
// - tsconfig.json path aliases ("@/components") require resolution
// - node_modules imports must be filtered (external dependencies)
// - Index files (index.ts) create multiple valid import paths for same module
// - ESM (import/export) and CommonJS (require/module.exports) both common
//
// This file uses Tree-sitter parsing since TypeScript lacks a standard AST API
// like Go's go/packages or Python's ast module.
package c3

import (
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

// tsIsTestFile checks if a TypeScript file path indicates a test file.
func tsIsTestFile(path string) bool {
	return shared.TsIsTestFile(path)
}

// tsBuildImportGraph builds an import graph from TypeScript files without tests.
//
// It tracks intra-project imports only (skips node_modules/third-party): relative
// paths, and aliases from the tsconfig.json files below rootDir (see tsConfigs).
//
// Why circular dependencies matter for agents: Agents struggle to reason about
// circular deps because they create bidirectional knowledge requirements. To modify
// module A, the agent must understand module B, which requires understanding A,
// creating an infinite reasoning loop. Breaking cycles into DAGs (directed acyclic
// graphs) allows agents to reason bottom-up with confidence.
func tsBuildImportGraph(files []*parser.ParsedTreeSitterFile, rootDir string) *shared.ImportGraph {
	extractor := tsImportExtractor{configs: newTSConfigs(rootDir)}
	// Pass nil importNodeTypes so every node is visited (needed for calls of require and import).
	return buildImportGraph(files, nil, extractor)
}

// tsImportExtractor implements importExtractor for TypeScript/JavaScript source files.
type tsImportExtractor struct {
	configs *tsConfigs
}

// fileToModule converts a TypeScript file rel path to its normalized path key.
func (e tsImportExtractor) fileToModule(filePath string) string {
	return tsNormalizePath(filePath)
}

// isTestFile reports whether the file is a TypeScript test.
func (e tsImportExtractor) isTestFile(filePath string) bool {
	return tsIsTestFile(filepath.ToSlash(filePath))
}

// extractImports returns the intra-project files imported by this AST node.
// An import that leads to no known file is third-party, or not TypeScript.
func (e tsImportExtractor) extractImports(node *tree_sitter.Node, content []byte, fromFile string, known moduleFiles) []string {
	importPath := tsExtractModulePath(node, content)
	if importPath == "" {
		return nil
	}

	fromDir := filepath.ToSlash(filepath.Dir(fromFile))
	var candidates []string
	if strings.HasPrefix(importPath, ".") {
		candidates = []string{path.Join(fromDir, importPath)}
	} else {
		candidates = e.configs.candidates(fromFile, importPath)
	}

	for _, candidate := range candidates {
		if file := tsFindFile(candidate, tsNamesFolder(importPath), known); file != "" {
			return []string{file}
		}
	}
	return nil
}

// tsNamesFolder reports whether an import can only mean the index file of a folder,
// as in "..", "./lib/" and "../.".
func tsNamesFolder(importPath string) bool {
	last := importPath[strings.LastIndex(importPath, "/")+1:]
	return last == "" || last == "." || last == ".."
}

// tsFindFile returns the file that a path from an import means, or "". Like TypeScript it
// prefers lib.ts to lib.tsx, both to lib.d.ts, and all of them to lib/index.ts, unless
// the import names the folder. An import of lib.js means the file lib.ts that it is
// compiled from, and one of lib.jsx means lib.tsx first.
func tsFindFile(candidate string, isFolder bool, known moduleFiles) string {
	var names []string
	if !isFolder {
		names = append(names, candidate)
		if stem, isJS := strings.CutSuffix(candidate, ".js"); isJS {
			names = append(names, stem+".ts", stem+".tsx", stem+".d.ts")
		} else if stem, isJSX := strings.CutSuffix(candidate, ".jsx"); isJSX {
			names = append(names, stem+".tsx", stem+".ts", stem+".d.ts")
		}
		names = append(names, candidate+".ts", candidate+".tsx", candidate+".d.ts")
	}
	for _, index := range []string{"index.ts", "index.tsx", "index.d.ts"} {
		names = append(names, path.Join(candidate, index))
	}
	for _, name := range names {
		if slices.Contains(known[tsNormalizePath(name)], name) {
			return name
		}
	}
	return ""
}

// tsExtractModulePath extracts the module path from an import, a re-export
// (export ... from), import x = require("..."), or a call of require or import.
func tsExtractModulePath(node *tree_sitter.Node, content []byte) string {
	switch node.Kind() {
	case "import_statement", "export_statement", "import_require_clause":
		src := node.ChildByFieldName("source")
		if src != nil {
			return tsStripQuotes(shared.NodeText(src, content))
		}
	case "call_expression":
		return tsExtractCallPath(node, content)
	}
	return ""
}

// tsExtractCallPath extracts the module path from a require("...") or import("...")
// call. The parser reads the type import("...").Name as a call too. A path that is put
// together when the program runs is unknown.
func tsExtractCallPath(node *tree_sitter.Node, content []byte) string {
	fn := node.ChildByFieldName("function")
	if fn == nil || (fn.Kind() != "import" && shared.NodeText(fn, content) != "require") {
		return ""
	}
	args := node.ChildByFieldName("arguments")
	if args == nil {
		return ""
	}
	for i := uint(0); i < args.NamedChildCount(); i++ {
		child := args.NamedChild(i)
		if child == nil || child.Kind() == "comment" { // as in import(/* webpackChunkName: "b" */ "./b")
			continue
		}
		text := shared.NodeText(child, content)
		if child.Kind() == "string" || (child.Kind() == "template_string" && !strings.Contains(text, "${")) {
			return tsStripQuotes(text)
		}
		return "" // only the first argument is the path
	}
	return ""
}

// tsExtensions are the endings that an import may leave out.
var tsExtensions = []string{".ts", ".tsx", ".js", ".jsx"}

// tsNormalizePath normalizes a TypeScript file path for import graph matching.
// Strips .ts/.tsx/.js extensions and normalizes separators.
func tsNormalizePath(p string) string {
	p = strings.ReplaceAll(p, string(os.PathSeparator), "/")
	for _, ext := range tsExtensions {
		p = strings.TrimSuffix(p, ext)
	}
	// Handle index files
	p = strings.TrimSuffix(p, "/index")
	return p
}

// tsStripQuotes removes surrounding quotes from a string literal.
func tsStripQuotes(s string) string {
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') || (s[0] == '`' && s[len(s)-1] == '`') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

// tsDetectDeadCode finds exported symbols not imported by other project files.
//
// Why track dead exports for agent-readiness: Dead exports bloat the API surface
// agents must understand. When an agent sees 50 exported functions but only 10
// are actually used, it wastes reasoning capacity on irrelevant code. Pruning
// dead exports reduces cognitive load and improves agent focus on active APIs.
//
// Limitation: Test files are excluded from the "imported by" check because test
// imports don't represent production usage. This may flag some exports as dead
// when they're only used in tests - acceptable trade-off for simpler analysis.
// tsDeadCodeExtractor implements deadCodeExtractor for TypeScript files.
type tsDeadCodeExtractor struct{}

func tsDetectDeadCode(files []*parser.ParsedTreeSitterFile) []types.DeadExport {
	return detectTreeSitterDeadCode(files, tsDeadCodeExtractor{})
}

func (e tsDeadCodeExtractor) collectDefinitions(files []*parser.ParsedTreeSitterFile) []codeDefinition {
	raw := tsCollectExportedDefinitions(files)
	defs := make([]codeDefinition, len(raw))
	for i, d := range raw {
		defs[i] = codeDefinition{Name: d.name, File: d.file, Line: d.line, Kind: d.kind}
	}
	return defs
}

func (e tsDeadCodeExtractor) collectImportedNames(files []*parser.ParsedTreeSitterFile) map[string]bool {
	return tsCollectAllImportedNames(files)
}

func tsCollectExportedDefinitions(files []*parser.ParsedTreeSitterFile) []tsExportDef {
	var defs []tsExportDef

	for _, f := range files {
		if tsIsTestFile(f.RelPath) {
			continue
		}
		root := f.Tree.RootNode()
		for i := uint(0); i < root.ChildCount(); i++ {
			child := root.Child(i)
			if child == nil {
				continue
			}

			if child.Kind() == "export_statement" {
				tsCollectExportedDefs(child, f.Content, f.RelPath, &defs)
			}
		}
	}

	return defs
}

func tsCollectAllImportedNames(files []*parser.ParsedTreeSitterFile) map[string]bool {
	importedNames := make(map[string]bool)

	for _, f := range files {
		root := f.Tree.RootNode()
		shared.WalkTree(root, func(node *tree_sitter.Node) {
			if node.Kind() == "import_statement" {
				tsCollectImportedNames(node, f.Content, importedNames)
			}
		})
	}

	return importedNames
}

// tsExportDef represents an exported definition found during dead code detection.
type tsExportDef struct {
	name string
	file string
	line int
	kind string
}

// tsCollectExportedDefs collects exported function/class/variable definitions from an export statement.
func tsCollectExportedDefs(exportNode *tree_sitter.Node, content []byte, relPath string, defs *[]tsExportDef) {
	for i := uint(0); i < exportNode.ChildCount(); i++ {
		child := exportNode.Child(i)
		if child == nil {
			continue
		}

		tsProcessExportChild(child, content, relPath, defs)
	}
}

// tsProcessExportChild processes a child node of an export statement.
func tsProcessExportChild(child *tree_sitter.Node, content []byte, relPath string, defs *[]tsExportDef) {
	childKind := child.Kind()
	switch childKind {
	case "function_declaration":
		tsAddFunctionExport(child, content, relPath, defs)
	case "class_declaration":
		tsAddClassExport(child, content, relPath, defs)
	case "lexical_declaration":
		tsAddLexicalExports(child, content, relPath, defs)
	case "export_clause":
		tsAddExportClauseItems(child, content, relPath, defs)
	}
}

// tsAddFunctionExport adds an exported function definition.
func tsAddFunctionExport(node *tree_sitter.Node, content []byte, relPath string, defs *[]tsExportDef) {
	nameNode := node.ChildByFieldName("name")
	if nameNode != nil {
		*defs = append(*defs, tsExportDef{
			name: shared.NodeText(nameNode, content),
			file: relPath,
			line: int(nameNode.StartPosition().Row) + 1,
			kind: "func",
		})
	}
}

// tsAddClassExport adds an exported class definition.
func tsAddClassExport(node *tree_sitter.Node, content []byte, relPath string, defs *[]tsExportDef) {
	nameNode := node.ChildByFieldName("name")
	if nameNode != nil {
		*defs = append(*defs, tsExportDef{
			name: shared.NodeText(nameNode, content),
			file: relPath,
			line: int(nameNode.StartPosition().Row) + 1,
			kind: "type",
		})
	}
}

// tsAddLexicalExports adds exported variable declarations (export const foo = ...).
func tsAddLexicalExports(node *tree_sitter.Node, content []byte, relPath string, defs *[]tsExportDef) {
	for j := uint(0); j < node.ChildCount(); j++ {
		declChild := node.Child(j)
		if declChild != nil && declChild.Kind() == "variable_declarator" {
			nameNode := declChild.ChildByFieldName("name")
			if nameNode != nil {
				*defs = append(*defs, tsExportDef{
					name: shared.NodeText(nameNode, content),
					file: relPath,
					line: int(nameNode.StartPosition().Row) + 1,
					kind: "var",
				})
			}
		}
	}
}

// tsAddExportClauseItems adds items from export clause (export { foo, bar }).
func tsAddExportClauseItems(node *tree_sitter.Node, content []byte, relPath string, defs *[]tsExportDef) {
	for j := uint(0); j < node.ChildCount(); j++ {
		spec := node.Child(j)
		if spec != nil && spec.Kind() == "export_specifier" {
			nameNode := spec.ChildByFieldName("name")
			if nameNode != nil {
				*defs = append(*defs, tsExportDef{
					name: shared.NodeText(nameNode, content),
					file: relPath,
					line: int(nameNode.StartPosition().Row) + 1,
					kind: "var",
				})
			}
		}
	}
}

// tsCollectImportedNames collects imported identifiers from an import statement.
func tsCollectImportedNames(importNode *tree_sitter.Node, content []byte, names map[string]bool) {
	for i := uint(0); i < importNode.ChildCount(); i++ {
		child := importNode.Child(i)
		if child == nil {
			continue
		}

		childKind := child.Kind()
		switch childKind {
		case "import_clause":
			for j := uint(0); j < child.ChildCount(); j++ {
				inner := child.Child(j)
				if inner == nil {
					continue
				}
				switch inner.Kind() {
				case "identifier":
					names[shared.NodeText(inner, content)] = true
				case "named_imports":
					for k := uint(0); k < inner.ChildCount(); k++ {
						spec := inner.Child(k)
						if spec != nil && spec.Kind() == "import_specifier" {
							nameNode := spec.ChildByFieldName("name")
							if nameNode != nil {
								names[shared.NodeText(nameNode, content)] = true
							}
						}
					}
				case "namespace_import":
					// import * as foo
					nameNode := inner.ChildByFieldName("name")
					if nameNode == nil {
						// fallback: look for identifier child
						for k := uint(0); k < inner.ChildCount(); k++ {
							c := inner.Child(k)
							if c != nil && c.Kind() == "identifier" {
								names[shared.NodeText(c, content)] = true
							}
						}
					} else {
						names[shared.NodeText(nameNode, content)] = true
					}
				}
			}
		}
	}
}
