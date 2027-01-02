package c1

// Package-level duplication detection framework shared by Python and TypeScript analyzers.
// Language-specific behavior is injected via langDupConfig.

import (
	"bytes"
	"sort"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"

	"github.com/ingo-eichhorst/agent-readyness/internal/analyzer/shared"
	"github.com/ingo-eichhorst/agent-readyness/internal/parser"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// extractClassedFuncName extracts a function name node's text, prefixed with
// className if the function belongs to a class (e.g. "MyClass.doThing").
// Shared by Python and TypeScript function walkers.
func extractClassedFuncName(node *tree_sitter.Node, content []byte, className string) string {
	nameNode := node.ChildByFieldName("name")
	name := ""
	if nameNode != nil {
		name = shared.NodeText(nameNode, content)
	}
	if className != "" {
		name = className + "." + name
	}
	return name
}

// langDupConfig holds language-specific configuration for duplication detection.
type langDupConfig struct {
	// blockKinds are AST node kinds that contain statement sequences (e.g. "block", "statement_block").
	blockKinds []string
	// skipKinds are child node kinds to skip when collecting statements (e.g. "comment", "newline").
	skipKinds []string
}

// treeAnalyzeDuplication detects duplicate code blocks using statement-sequence hashing.
// Language-specific behavior is controlled by cfg.
func treeAnalyzeDuplication(files []*parser.ParsedTreeSitterFile, cfg langDupConfig) ([]types.DuplicateBlock, shared.Average) {
	sequences, totalLines := treeCollectAllDupSequences(files, cfg)
	return findDuplicates(sequences, totalLines, dupMaxBlocks)
}

// treeCollectAllDupSequences collects all hashed sequences from all files.
func treeCollectAllDupSequences(files []*parser.ParsedTreeSitterFile, cfg langDupConfig) ([]dupSeq, int) {
	var sequences []dupSeq
	totalLines := 0
	for _, f := range files {
		totalLines += bytes.Count(f.Content, []byte("\n")) + 1
		for _, stmts := range hashTree(f.Tree.RootNode(), f.RelPath, f.Content, cfg) {
			sequences = appendWindows(sequences, stmts)
		}
	}
	return sequences, totalLines
}

// treeKindInList checks if kind is present in the given list of node kinds.
// Used for both block-kind and skip-kind lookups.
func treeKindInList(kind string, kinds []string) bool {
	for _, k := range kinds {
		if kind == k {
			return true
		}
	}
	return false
}

// treeAnalyzeFileSizes computes file size metrics from a list of tree-sitter parsed files.
// Returns the metric summary and the individual file LOC counts.
func treeAnalyzeFileSizes(files []*parser.ParsedTreeSitterFile) (types.MetricSummary, []int) {
	if len(files) == 0 {
		return types.MetricSummary{}, nil
	}

	var sizes []int
	maxVal := 0
	maxEntity := ""

	for _, f := range files {
		lines := bytes.Count(f.Content, []byte("\n")) + 1
		sizes = append(sizes, lines)
		if lines > maxVal {
			maxVal = lines
			maxEntity = f.RelPath
		}
	}

	sum := 0
	for _, s := range sizes {
		sum += s
	}

	// Compute P90 percentile (tracked but not yet surfaced in output).
	if len(sizes) > 0 {
		sorted := make([]int, len(sizes))
		copy(sorted, sizes)
		sort.Ints(sorted)
		idx := int(float64(len(sorted)) * 0.9)
		if idx >= len(sorted) {
			idx = len(sorted) - 1
		}
		_ = sorted[idx]
	}

	return types.MetricSummary{
		Avg:       float64(sum) / float64(len(sizes)),
		Max:       maxVal,
		MaxEntity: maxEntity,
	}, sizes
}
