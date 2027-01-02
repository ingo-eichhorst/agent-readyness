package c1

// The search for duplicates among hashed statement sequences. The Go, Python and
// TypeScript analyzers share it; they differ only in how they collect the sequences.

import (
	"cmp"
	"encoding/binary"
	"hash/fnv"
	"slices"

	"github.com/ingo-eichhorst/agent-readyness/internal/analyzer/shared"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// dupMaxBlocks is how many duplicate blocks are kept per language. The evidence of
// duplication_rate shows the longest five and nothing else reads the blocks.
const dupMaxBlocks = 5

// dupSeq represents a hashed statement sequence for duplication detection.
// Its startLine is below its endLine, because it spans at least dupMinLines lines.
type dupSeq struct {
	hash      uint64
	file      string
	startLine int
	endLine   int
}

func (s dupSeq) lineCount() int {
	return s.endLine - s.startLine + 1
}

// overlaps checks if two sequences share code. To end on the line where the other
// one starts is not an overlap.
func (s dupSeq) overlaps(other dupSeq) bool {
	return s.file == other.file && s.startLine < other.endLine && other.startLine < s.endLine
}

// dupStmt is a statement of a block. Statements with the same hash are copies.
type dupStmt struct {
	hash      uint64
	file      string
	startLine int
	endLine   int
}

// appendWindows appends the sequences that the statements of one block form: every window of
// dupMinStatements to dupMaxWindowSize statements that spans at least dupMinLines lines.
// The hash of a window is the hash of the hashes of its statements, so a window that is
// one statement longer only adds that one.
func appendWindows(sequences []dupSeq, stmts []dupStmt) []dupSeq {
	window := fnv.New64a()
	var stmtHash [8]byte
	for i := 0; i <= len(stmts)-dupMinStatements; i++ {
		first := stmts[i]
		window.Reset()
		for j := i; j < min(i+dupMaxWindowSize, len(stmts)); j++ {
			binary.BigEndian.PutUint64(stmtHash[:], stmts[j].hash)
			window.Write(stmtHash[:])
			if j-i+1 < dupMinStatements || stmts[j].endLine-first.startLine+1 < dupMinLines {
				continue
			}
			sequences = append(sequences, dupSeq{
				hash:      window.Sum64(),
				file:      first.file,
				startLine: first.startLine,
				endLine:   stmts[j].endLine,
			})
		}
	}
	return sequences
}

// findDuplicates compares sequences by hash. Two sequences with the same hash that do
// not overlap are partners, and each such pair is a duplicate block. It returns the
// longest maxBlocks blocks and how many of totalLines lie in any block.
//
// A group of n equal sequences has up to n*(n-1)/2 pairs, and real code has groups with
// thousands of sequences. So nothing here may walk all pairs.
func findDuplicates(sequences []dupSeq, totalLines, maxBlocks int) ([]types.DuplicateBlock, shared.Average) {
	groups := groupByHash(sequences)
	duplicated := shared.Average{Sum: countDuplicatedLines(groups), Count: totalLines}
	return longestBlocks(groups, maxBlocks), duplicated
}

// groupByHash puts sequences with the same hash into one group. Groups come in the
// order of their first sequence, so that the blocks found in them keep the order of
// the source in every run.
func groupByHash(sequences []dupSeq) [][]dupSeq {
	position := make(map[uint64]int)
	var groups [][]dupSeq
	for _, seq := range sequences {
		i, seen := position[seq.hash]
		if !seen {
			i = len(groups)
			position[seq.hash] = i
			groups = append(groups, nil)
		}
		groups[i] = append(groups[i], seq)
	}
	return groups
}

// dupExtent sums up where a set of sequences lies. That is enough to decide whether a
// sequence has a partner in the set, without a look at each of them.
type dupExtent struct {
	count     int
	file      string // file of the first sequence added
	manyFiles bool   // not all sequences are in that file
	minEnd    int    // the following two are only used if all are in one file
	maxStart  int
}

func (e *dupExtent) add(s dupSeq) {
	if e.count == 0 {
		e.file, e.minEnd, e.maxStart = s.file, s.endLine, s.startLine
	}
	e.count++
	e.manyFiles = e.manyFiles || s.file != e.file
	e.minEnd = min(e.minEnd, s.endLine)
	e.maxStart = max(e.maxStart, s.startLine)
}

// hasPartner tells if a sequence of the set does not overlap s. The set may contain s,
// which is not its own partner: it starts before it ends.
func (e *dupExtent) hasPartner(s dupSeq) bool {
	if e.count == 0 {
		return false
	}
	return e.manyFiles || s.file != e.file || e.minEnd <= s.startLine || e.maxStart >= s.endLine
}

// countDuplicatedLines counts the lines of all sequences that have a partner. A line
// that lies in several sequences counts once.
func countDuplicatedLines(groups [][]dupSeq) int {
	duplicated := make(map[string][]dupSeq)
	for _, group := range groups {
		var all dupExtent
		for _, seq := range group {
			all.add(seq)
		}
		for _, seq := range group {
			if all.hasPartner(seq) {
				duplicated[seq.file] = append(duplicated[seq.file], seq)
			}
		}
	}

	count := 0
	for _, seqs := range duplicated {
		slices.SortFunc(seqs, func(a, b dupSeq) int { return cmp.Compare(a.startLine, b.startLine) })
		counted := 0 // last line that is counted
		for _, seq := range seqs {
			if seq.endLine > counted {
				count += seq.endLine - max(seq.startLine, counted+1) + 1
				counted = seq.endLine
			}
		}
	}
	return count
}

// pairStart is a sequence that has a partner behind it in its group.
type pairStart struct {
	group []dupSeq
	index int
}

// longestBlocks returns the first maxBlocks duplicate blocks in the order of the
// evidence: longest first, then by file and line of the first sequence, then in the
// order of the source.
func longestBlocks(groups [][]dupSeq, maxBlocks int) []types.DuplicateBlock {
	var starts []pairStart
	for _, group := range groups {
		first := len(starts)
		var behind dupExtent
		for i := len(group) - 1; i >= 0; i-- {
			if behind.hasPartner(group[i]) {
				starts = append(starts, pairStart{group, i})
			}
			behind.add(group[i])
		}
		slices.Reverse(starts[first:])
	}
	slices.SortStableFunc(starts, func(x, y pairStart) int {
		a, b := x.group[x.index], y.group[y.index]
		return cmp.Or(
			cmp.Compare(b.lineCount(), a.lineCount()),
			cmp.Compare(a.file, b.file),
			cmp.Compare(a.startLine, b.startLine),
		)
	})

	// Each start adds at least one block, so this reads at most maxBlocks groups.
	var blocks []types.DuplicateBlock
	for _, start := range starts {
		if len(blocks) >= maxBlocks {
			break
		}
		blocks = appendBlocks(blocks, start, maxBlocks)
	}
	return blocks
}

// appendBlocks adds the blocks of one sequence with its partners behind it, until
// there are maxBlocks blocks.
func appendBlocks(blocks []types.DuplicateBlock, start pairStart, maxBlocks int) []types.DuplicateBlock {
	a := start.group[start.index]
	for _, b := range start.group[start.index+1:] {
		if len(blocks) >= maxBlocks {
			break
		}
		if a.overlaps(b) {
			continue
		}
		blocks = append(blocks, types.DuplicateBlock{
			FileA: a.file, StartA: a.startLine, EndA: a.endLine,
			FileB: b.file, StartB: b.startLine, EndB: b.endLine,
			LineCount: a.lineCount(),
		})
	}
	return blocks
}
