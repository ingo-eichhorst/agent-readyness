package c1

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/internal/scoring"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// pairByPair is the search as it was before findDuplicates: it walks all pairs of each
// group, keeps a block for every pair without overlap and marks the lines of both.
func pairByPair(sequences []dupSeq, totalLines int) ([]types.DuplicateBlock, float64) {
	var blocks []types.DuplicateBlock
	marked := make(map[string]bool)
	for _, group := range groupByHash(sequences) {
		for i, a := range group {
			for _, b := range group[i+1:] {
				if a.file == b.file && a.startLine < b.endLine && b.startLine < a.endLine {
					continue
				}
				blocks = append(blocks, types.DuplicateBlock{
					FileA: a.file, StartA: a.startLine, EndA: a.endLine,
					FileB: b.file, StartB: b.startLine, EndB: b.endLine,
					LineCount: a.endLine - a.startLine + 1,
				})
				for _, s := range []dupSeq{a, b} {
					for line := s.startLine; line <= s.endLine; line++ {
						marked[fmt.Sprintf("%s:%d", s.file, line)] = true
					}
				}
			}
		}
	}
	return blocks, float64(len(marked)) / float64(totalLines) * 100
}

// randomSequences returns sequences in few files, on few lines and with few hashes, so
// that overlaps, sequences that only touch and equal places are all frequent.
func randomSequences(rng *rand.Rand) []dupSeq {
	files, hashes, lines := 1+rng.IntN(3), 1+rng.IntN(4), 10+rng.IntN(60)
	sequences := make([]dupSeq, rng.IntN(25))
	for i := range sequences {
		start := 1 + rng.IntN(lines)
		sequences[i] = dupSeq{
			hash:      uint64(rng.IntN(hashes)),
			file:      fmt.Sprintf("f%d.go", rng.IntN(files)),
			startLine: start,
			endLine:   start + dupMinLines - 1 + rng.IntN(12),
		}
	}
	return sequences
}

// duplicationEvidence returns what a scan shows as evidence for these blocks.
func duplicationEvidence(t *testing.T, blocks []types.DuplicateBlock) []types.EvidenceItem {
	t.Helper()
	scorer := &scoring.Scorer{Config: scoring.DefaultConfig()}
	scored, err := scorer.Score([]*types.AnalysisResult{{
		Category: "C1",
		Metrics:  map[string]types.CategoryMetrics{"c1": &types.C1Metrics{DuplicatedBlocks: blocks}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, sub := range scored.Categories[0].SubScores {
		if sub.MetricName == "duplication_rate" {
			return sub.Evidence
		}
	}
	t.Fatal("no duplication_rate in the C1 score")
	return nil
}

func TestFindDuplicates_SameAsPairByPair(t *testing.T) {
	const totalLines = 500
	rng := rand.New(rand.NewPCG(1, 2))
	overlaps, cut := 0, 0
	for round := range 3000 {
		sequences := randomSequences(rng)
		all, wantRate := pairByPair(sequences, totalLines)

		sorted := slices.Clone(all)
		slices.SortStableFunc(sorted, func(a, b types.DuplicateBlock) int {
			return cmp.Or(cmp.Compare(b.LineCount, a.LineCount), cmp.Compare(a.FileA, b.FileA), cmp.Compare(a.StartA, b.StartA))
		})
		for _, maxBlocks := range []int{1, dupMaxBlocks, len(all) + 1} {
			blocks, duplicated := findDuplicates(sequences, totalLines, maxBlocks)
			if rate := duplicated.Percent(); rate != wantRate {
				t.Fatalf("round %d: rate = %v, want %v\n%v", round, rate, wantRate, sequences)
			}
			if want := sorted[:min(maxBlocks, len(sorted))]; !slices.Equal(blocks, want) {
				t.Fatalf("round %d, %d blocks: got %v\nwant %v\n%v", round, maxBlocks, blocks, want, sequences)
			}
		}

		// The blocks that are left out must not be missing in the evidence, which is taken
		// from the joined blocks of all languages.
		other := randomSequences(rng)
		blocks, _ := findDuplicates(sequences, totalLines, dupMaxBlocks)
		otherBlocks, _ := findDuplicates(other, totalLines, dupMaxBlocks)
		otherAll, _ := pairByPair(other, totalLines)
		joined := slices.Concat(all, otherAll)
		got, want := duplicationEvidence(t, slices.Concat(blocks, otherBlocks)), duplicationEvidence(t, joined)
		if !slices.Equal(got, want) || (len(joined) > 0) != (len(want) > 0) {
			t.Fatalf("round %d: evidence %v\nwant %v", round, got, want)
		}

		pairs := 0
		for _, group := range groupByHash(sequences) {
			pairs += len(group) * (len(group) - 1) / 2
		}
		if len(all) < pairs {
			overlaps++
		}
		if len(all) > dupMaxBlocks {
			cut++
		}
	}
	if overlaps < 1000 || cut < 1000 {
		t.Errorf("only %d rounds with an overlap and %d with more than %d blocks: the input is too easy", overlaps, cut, dupMaxBlocks)
	}
}

func TestFindDuplicates_Partners(t *testing.T) {
	tests := []struct {
		name      string
		sequences []dupSeq
		blocks    int
		lines     int
	}{
		{"none", nil, 0, 0},
		{"single", []dupSeq{{1, "a", 1, 6}}, 0, 0},
		{"overlap", []dupSeq{{1, "a", 1, 6}, {1, "a", 5, 10}}, 0, 0},
		{"touch on one line", []dupSeq{{1, "a", 1, 6}, {1, "a", 6, 11}}, 1, 11},
		{"same lines in two files", []dupSeq{{1, "a", 1, 6}, {1, "b", 1, 6}}, 1, 12},
		{"other hash", []dupSeq{{1, "a", 1, 6}, {2, "b", 1, 6}}, 0, 0},
		// The middle one overlaps both others, which are partners of each other.
		{"chain", []dupSeq{{1, "a", 1, 10}, {1, "a", 8, 20}, {1, "a", 15, 24}}, 1, 20},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			blocks, duplicated := findDuplicates(tt.sequences, 100, dupMaxBlocks)
			if len(blocks) != tt.blocks || duplicated.Sum != tt.lines {
				t.Errorf("got %d blocks and %d lines, want %d and %d", len(blocks), duplicated.Sum, tt.blocks, tt.lines)
			}
		})
	}

	if _, duplicated := findDuplicates(nil, 0, dupMaxBlocks); duplicated.Percent() != 0 {
		t.Errorf("rate without any line = %v, want 0", duplicated.Percent())
	}
}

// One group with a million sequences has 500 billion pairs. A search that only compares
// them, without keeping anything, already runs into the time limit of go test.
func TestFindDuplicates_LargeGroup(t *testing.T) {
	const n = 1_000_000

	t.Run("side by side", func(t *testing.T) {
		sequences := make([]dupSeq, n)
		for i := range sequences {
			sequences[i] = dupSeq{hash: 1, file: "a.go", startLine: i*10 + 1, endLine: i*10 + 6}
		}
		blocks, duplicated := findDuplicates(sequences, n*10, dupMaxBlocks)
		if len(blocks) != dupMaxBlocks || duplicated.Sum != n*6 {
			t.Errorf("got %d blocks and %d lines, want %d and %d", len(blocks), duplicated.Sum, dupMaxBlocks, n*6)
		}
	})

	// Each sequence lies inside the one before, so none has a partner but the last one,
	// which is in another file and is a partner of all.
	t.Run("nested", func(t *testing.T) {
		sequences := make([]dupSeq, n)
		for i := range sequences {
			sequences[i] = dupSeq{hash: 1, file: "a.go", startLine: i + 1, endLine: 2*n + 10 - i}
		}
		if blocks, duplicated := findDuplicates(sequences, 2*n+10, dupMaxBlocks); len(blocks) != 0 || duplicated.Sum != 0 {
			t.Errorf("got %d blocks and %d lines, want none", len(blocks), duplicated.Sum)
		}

		sequences = append(sequences, dupSeq{hash: 1, file: "b.go", startLine: 1, endLine: 10})
		blocks, duplicated := findDuplicates(sequences, 2*n+20, dupMaxBlocks)
		if len(blocks) != dupMaxBlocks || duplicated.Percent() != 100 {
			t.Errorf("got %d blocks and a rate of %v, want %d and 100", len(blocks), duplicated.Percent(), dupMaxBlocks)
		}
	})
}
