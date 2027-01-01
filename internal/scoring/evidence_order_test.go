package scoring

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// Evidence of equal rank comes by file, then by line, whatever order the analyzers give.
func TestEvidence_TiesComeByFileThenLine(t *testing.T) {
	const files, lines = 4, 5
	var functions []types.FunctionMetric
	var tests []types.TestFunctionMetric
	var blocks []types.DuplicateBlock
	coupling := make(map[string]int)
	for file := range files {
		name := fmt.Sprintf("f%d", file)
		coupling[name] = 1
		coupling[name+"/sub"] = 1
		for line := 1; line <= lines; line++ {
			functions = append(functions, types.FunctionMetric{Name: "fn", File: name, Line: line, Complexity: 3, LineCount: 9})
			tests = append(tests, types.TestFunctionMetric{Name: "test", File: name, Line: line})
			blocks = append(blocks, types.DuplicateBlock{FileA: name, StartA: line, LineCount: 6})
		}
	}
	hotspots := []types.FileChurn{
		{Path: "c", AuthorCount: 1}, {Path: "a", AuthorCount: 1}, {Path: "b", AuthorCount: 2},
		{Path: "z", AuthorCount: 1, TotalChanges: 9},
	}

	byLine := []string{"f0:1", "f0:2", "f0:3", "f0:4", "f0:5"}
	byName := []string{"f0:0", "f0/sub:0", "f1:0", "f1/sub:0", "f2:0"}
	want := map[string][]string{
		"complexity_avg":        byLine,
		"func_length_avg":       byLine,
		"duplication_rate":      byLine,
		"afferent_coupling_avg": byName,
		"efferent_coupling_avg": byName,
		"assertion_density_avg": byLine,
		"author_fragmentation":  {"b:0", "z:0", "a:0", "c:0"},
	}

	for range 20 {
		rand.Shuffle(len(functions), func(i, j int) { functions[i], functions[j] = functions[j], functions[i] })
		rand.Shuffle(len(tests), func(i, j int) { tests[i], tests[j] = tests[j], tests[i] })
		rand.Shuffle(len(blocks), func(i, j int) { blocks[i], blocks[j] = blocks[j], blocks[i] })

		got := make(map[string][]types.EvidenceItem)
		c1 := &types.C1Metrics{Functions: functions, DuplicatedBlocks: blocks, AfferentCoupling: coupling, EfferentCoupling: coupling}
		c1ComplexityEvidence(c1, got)
		c1FuncLengthEvidence(c1, got)
		c1DuplicationEvidence(c1, got)
		c1CouplingEvidence(c1, got)
		c6AssertionDensityEvidence(got, &types.C6Metrics{TestFunctions: tests})
		c5AuthorFragmentationEvidence(got, &types.C5Metrics{TopHotspots: hotspots})

		for metric, places := range want {
			if found := placesOf(got[metric]); !slices.Equal(found, places) {
				t.Fatalf("%s: got %v, want %v", metric, found, places)
			}
		}
	}
}

// placesOf returns "file:line" of every evidence item.
func placesOf(items []types.EvidenceItem) []string {
	var places []string
	for _, item := range items {
		places = append(places, fmt.Sprintf("%s:%d", item.FilePath, item.Line))
	}
	return places
}
