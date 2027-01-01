package c1

import (
	"fmt"
	"slices"
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// Duplicate blocks come in the order of the source, not in the order of a map of hashes.
func TestDuplicateBlocks_KeepSourceOrder(t *testing.T) {
	const groupCount = 20
	var goSeqs []stmtSeq
	var treeSeqs []dupSeq
	var want []string
	for _, file := range []string{"a", "b"} {
		for group := range groupCount {
			start := group*10 + 1
			hash := uint64(groupCount - group) // falls while the lines rise
			goSeqs = append(goSeqs, stmtSeq{hash: hash, file: file, startLine: start, endLine: start + 6})
			treeSeqs = append(treeSeqs, dupSeq{hash: hash, file: file, startLine: start, endLine: start + 6})
			if file == "a" {
				want = append(want, fmt.Sprintf("a:%d b:%d", start, start))
			}
		}
	}

	goBlocks, _ := findDuplicatePairs(groupByHash(goSeqs, func(s stmtSeq) uint64 { return s.hash }))
	treeBlocks, _ := treeFindDuplicateBlocks(groupByHash(treeSeqs, func(s dupSeq) uint64 { return s.hash }))

	for name, blocks := range map[string][]types.DuplicateBlock{"go": goBlocks, "tree-sitter": treeBlocks} {
		var got []string
		for _, b := range blocks {
			got = append(got, fmt.Sprintf("%s:%d %s:%d", b.FileA, b.StartA, b.FileB, b.StartB))
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %v\nwant %v", name, got, want)
		}
	}
}
