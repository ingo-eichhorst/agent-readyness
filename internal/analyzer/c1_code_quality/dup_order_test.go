package c1

import (
	"fmt"
	"slices"
	"testing"
)

// Blocks with the same length and the same first place come in the order of the source,
// not in the order of a map of hashes.
func TestDuplicateBlocks_KeepSourceOrder(t *testing.T) {
	const groupCount = 20
	var sequences []dupSeq
	var want []string
	for group := range groupCount {
		hash, start := uint64(groupCount-group), group*10+1
		sequences = append(sequences,
			dupSeq{hash: hash, file: "a", startLine: 1, endLine: 7},
			dupSeq{hash: hash, file: "b", startLine: start, endLine: start + 6},
		)
		want = append(want, fmt.Sprintf("a:1 b:%d", start))
	}

	blocks, _ := findDuplicates(sequences, 1000, groupCount+1)

	var got []string
	for _, b := range blocks {
		got = append(got, fmt.Sprintf("%s:%d %s:%d", b.FileA, b.StartA, b.FileB, b.StartB))
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
}
