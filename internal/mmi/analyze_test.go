package mmi

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// analyzeGraph runs Analyze the way the pipeline does and returns the criteria by ID.
func analyzeGraph(t *testing.T, graph *types.CodeGraph, functions ...types.FunctionMetric) map[string]types.MMICriterion {
	t.Helper()
	return criteria(t, analyzeModel(t, nil, analyzed(graph, functions...)))
}

// analyzeModel runs Analyze with a model and fails if the model does not fit the files.
func analyzeModel(t *testing.T, model *Model, results []*types.AnalysisResult) *types.MMIReport {
	t.Helper()
	report, err := Analyze("/repo", results, model)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	return report
}

// analyzed returns the results of C1 and C3.
func analyzed(graph *types.CodeGraph, functions ...types.FunctionMetric) []*types.AnalysisResult {
	return []*types.AnalysisResult{
		{Category: "C1", Metrics: map[string]types.CategoryMetrics{"c1": &types.C1Metrics{Functions: functions}}},
		{Category: "C3", Metrics: map[string]types.CategoryMetrics{"c3": &types.C3Metrics{Graph: graph}}},
	}
}

// criteria lists the criteria of a report by ID and checks that it has all 22.
func criteria(t *testing.T, report *types.MMIReport) map[string]types.MMICriterion {
	t.Helper()
	byID := make(map[string]types.MMICriterion)
	for i, section := range report.Sections {
		if section.ID != Sections[i].ID || section.Weight != Sections[i].Weight {
			t.Errorf("section %d is %s with weight %v", i, section.ID, section.Weight)
		}
		for _, criterion := range section.Criteria {
			byID[criterion.ID] = criterion
		}
	}
	if len(byID) != 22 {
		t.Errorf("got %d criteria, want 22", len(byID))
	}
	return byID
}

// assertMeasured checks the numbers of a criterion.
func assertMeasured(t *testing.T, got types.MMICriterion, raw, score float64, count, of int) {
	t.Helper()
	if got.Status != types.MMIMeasured || got.Raw != raw || got.Score != score || got.Count != count || got.Of != of {
		t.Errorf("%s = %s, raw %v, score %v, %d of %d; want measured, raw %v, score %v, %d of %d",
			got.ID, got.Status, got.Raw, got.Score, got.Count, got.Of, raw, score, count, of)
	}
}

func describe(evidence []types.EvidenceItem) []string {
	var lines []string
	for _, item := range evidence {
		lines = append(lines, fmt.Sprintf("%s:%d %v %s", item.FilePath, item.Line, item.Value, item.Description))
	}
	return lines
}

func assertEvidence(t *testing.T, got types.MMICriterion, want ...string) {
	t.Helper()
	if lines := describe(got.Evidence); !slices.Equal(lines, want) {
		t.Errorf("evidence of %s:\n got %q\nwant %q", got.ID, lines, want)
	}
}

// TestAnalyze_Sizes puts one unit exactly at each limit, which is fine, and one above it.
func TestAnalyze_Sizes(t *testing.T) {
	graph := types.NewCodeGraph()
	graph.Files = map[string]int{"at.go": 1000, "over.go": 1001, "small/a.go": 999, "small/b.go": 1000}
	for i := range 40 {
		graph.Classes[fmt.Sprintf("example.com/app/fine.T%d", i)] = "fine/a.go"
	}
	for i := range 41 {
		graph.Classes[fmt.Sprintf("example.com/app/full.T%d", i)] = "full/a.go"
	}
	got := analyzeGraph(t, graph,
		types.FunctionMetric{Name: "fine", File: "/repo/at.go", Line: 1, LineCount: 50, Complexity: 20},
		types.FunctionMetric{Name: "bad", File: "/repo/small/a.go", Line: 100, LineCount: 51, Complexity: 21},
		types.FunctionMetric{Name: "tiny", File: "/repo/at.go", Line: 90, LineCount: 1, Complexity: 1},
		types.FunctionMetric{Name: "worst", File: "/repo/over.go", Line: 7, LineCount: 149, Complexity: 30},
	)

	assertMeasured(t, got["1.3.1"], 25.025, 0, 1001, 4000)
	assertEvidence(t, got["1.3.1"], "over.go:0 1001 1001 lines")
	assertMeasured(t, got["1.3.2"], 5, 6, 200, 4000)
	assertEvidence(t, got["1.3.2"], "over.go:7 149 worst has 149 lines", "small/a.go:100 51 bad has 51 lines")
	assertMeasured(t, got["1.3.3"], 100*41.0/81, 0, 41, 81)
	assertEvidence(t, got["1.3.3"], "full:0 41 41 classes")
	assertMeasured(t, got["1.3.4"], 50, 0, 2, 4)
	assertEvidence(t, got["1.3.4"], "over.go:7 30 worst has complexity 30", "small/a.go:100 21 bad has complexity 21")
}

// TestAnalyze_StrictLimits checks that a share equal to a limit of the table does not
// pass it. 9 of 250 are 3.6%, but 9/250*100 is a little less in floating point.
func TestAnalyze_StrictLimits(t *testing.T) {
	graph := types.NewCodeGraph()
	graph.Files["a.go"] = 1
	for _, tt := range []struct {
		functions  int
		raw, score float64
	}{{250, 3.6, 0}, {251, 900.0 / 251, 1}} {
		functions := make([]types.FunctionMetric, tt.functions)
		for i := range 9 {
			functions[i].Complexity = maxMethodComplexity + 1
		}
		assertMeasured(t, analyzeGraph(t, graph, functions...)["1.3.4"], tt.raw, tt.score, 9, tt.functions)
	}
}

// TestAnalyze_NestedFunctions checks that lines count once if long functions overlap.
func TestAnalyze_NestedFunctions(t *testing.T) {
	graph := types.NewCodeGraph()
	graph.Files = map[string]int{"a.py": 400, "b.py": 600}
	got := analyzeGraph(t, graph,
		types.FunctionMetric{Name: "inner", File: "a.py", Line: 20, LineCount: 60},
		types.FunctionMetric{Name: "outer", File: "a.py", Line: 1, LineCount: 100},
		types.FunctionMetric{Name: "touches", File: "a.py", Line: 100, LineCount: 51},
		types.FunctionMetric{Name: "other", File: "b.py", Line: 1, LineCount: 100},
	)
	assertMeasured(t, got["1.3.2"], 25, 0, 250, 1000)
}

// TestAnalyze_Ties checks that functions of the same length come in the order of their
// files and lines, whatever the order of the input is.
func TestAnalyze_Ties(t *testing.T) {
	graph := types.NewCodeGraph()
	graph.Files = map[string]int{"a.py": 500, "b.py": 500}
	functions := []types.FunctionMetric{
		{Name: "one", File: "a.py", Line: 1, LineCount: 60},
		{Name: "two", File: "a.py", Line: 200, LineCount: 60},
		{Name: "three", File: "b.py", Line: 100, LineCount: 60},
	}
	for range 2 {
		assertEvidence(t, analyzeGraph(t, graph, functions...)["1.3.2"],
			"a.py:1 60 one has 60 lines", "a.py:200 60 two has 60 lines", "b.py:100 60 three has 60 lines")
		slices.Reverse(functions)
	}
}

// TestAnalyze_Cycles checks a system in three languages. A class is a named type in Go
// and a file elsewhere, so the files of a Go package that use each other are no cycle.
func TestAnalyze_Cycles(t *testing.T) {
	graph := types.NewCodeGraph()
	graph.Files = map[string]int{
		"go/a.go": 1, "go/b.go": 1,
		"py/one/a.py": 1, "py/two/b.py": 1, "py/three/c.py": 1,
		"ts/x.ts": 1, "ts/y.ts": 1, "ts/z.ts": 1,
	}
	graph.FileDeps = map[string][]string{
		"go/a.go":     {"go/b.go"},
		"go/b.go":     {"go/a.go"},
		"py/one/a.py": {"py/two/b.py"}, "py/two/b.py": {"py/three/c.py"}, "py/three/c.py": {"py/one/a.py"},
		"ts/x.ts": {"ts/y.ts"}, "ts/y.ts": {"ts/x.ts"},
	}
	const pkg = "example.com/app/go."
	graph.Classes = map[string]string{pkg + "A": "go/a.go", pkg + "B": "go/b.go", pkg + "C": "go/b.go", pkg + "D": "go/b.go"}
	graph.ClassDeps = map[string][]string{pkg + "A": {pkg + "B"}, pkg + "B": {pkg + "A"}, pkg + "C": {pkg + "A"}}
	got := analyzeGraph(t, graph)

	assertMeasured(t, got["2.2.1"], 70, 0, 7, 10)
	assertEvidence(t, got["2.2.1"],
		"py/one/a.py:0 3 3 classes depend on each other: py/one/a.py, py/three/c.py, py/two/b.py",
		"go/a.go:0 2 2 classes depend on each other: go.A, go.B",
		"ts/x.ts:0 2 2 classes depend on each other: ts/x.ts, ts/y.ts")
	assertMeasured(t, got["2.2.2"], 60, 0, 3, 5)
	assertEvidence(t, got["2.2.2"], "py/one:0 3 3 packages depend on each other: py/one, py/three, py/two")
	assertMeasured(t, got["2.2.3"], 3, 10, 3, 10)
	assertEvidence(t, got["2.2.3"],
		"py/one/a.py:0 3 py/one/a.py is in the largest cycle",
		"py/three/c.py:0 3 py/three/c.py is in the largest cycle",
		"py/two/b.py:0 3 py/two/b.py is in the largest cycle")
	assertMeasured(t, got["2.2.4"], 3, 10, 3, 5)
}

// TestAnalyze_EvidenceIsLimited checks that large numbers do not make the output large.
func TestAnalyze_EvidenceIsLimited(t *testing.T) {
	graph := types.NewCodeGraph()
	for i := range 12 {
		file, next := fmt.Sprintf("m/%02d.py", i), fmt.Sprintf("m/%02d.py", (i+1)%12)
		graph.Files[file] = 1001 + i
		graph.FileDeps[file] = []string{next}
	}
	got := analyzeGraph(t, graph)
	if first := describe(got["1.3.1"].Evidence)[0]; len(got["1.3.1"].Evidence) != evidenceItems || first != "m/11.py:0 1012 1012 lines" {
		t.Errorf("1.3.1: %d items, first %q", len(got["1.3.1"].Evidence), first)
	}
	assertEvidence(t, got["2.2.1"], "m/00.py:0 12 12 classes depend on each other: m/00.py, m/01.py, m/02.py, "+
		"m/03.py, m/04.py, m/05.py, m/06.py, m/07.py, m/08.py, m/09.py and 2 more")
	if items := len(got["2.2.3"].Evidence); items != cycleMembersListed {
		t.Errorf("2.2.3: %d items, want %d", items, cycleMembersListed)
	}
	assertMeasured(t, got["2.2.3"], 12, 9, 12, 12)
}

// TestAnalyze_ShareOfNothing checks that 0 of 0 is not applicable. It is not a number
// and would score 0.
func TestAnalyze_ShareOfNothing(t *testing.T) {
	notApplicable := func(graph *types.CodeGraph) []string {
		var ids []string
		for id, criterion := range analyzeGraph(t, graph) {
			if criterion.Status != types.MMINotApplicable {
				continue
			}
			ids = append(ids, id)
			if criterion.Raw != 0 || criterion.Score != 0 || criterion.Of != 0 {
				t.Errorf("%s is not applicable but has numbers: %+v", id, criterion)
			}
		}
		slices.Sort(ids)
		return ids
	}

	noTypes := types.NewCodeGraph()
	noTypes.Files["main.go"] = 10
	if got, want := notApplicable(noTypes), []string{"1.3.3", "1.3.4", "2.2.1", "2.2.3"}; !slices.Equal(got, want) {
		t.Errorf("one file without types and functions: %v, want %v", got, want)
	}
	// Nothing is left of sections 1.3 and 2.2, so they count as missing.
	want := []string{"1.3.1", "1.3.2", "1.3.3", "1.3.4", "2.2.1", "2.2.2", "2.2.3", "2.2.4"}
	if got := notApplicable(types.NewCodeGraph()); !slices.Equal(got, want) {
		t.Errorf("no files: %v, want %v", got, want)
	}
	if report := analyzeModel(t, nil, analyzed(types.NewCodeGraph())); report.WeightCovered != 0 || report.Low != 0 || report.High != maxScore {
		t.Errorf("no files: %v to %v with %v covered, want 0 to 10 with 0", report.Low, report.High, report.WeightCovered)
	}
}

// TestAnalyze_Missing checks that an analyzer that failed leaves gaps and no zeros.
func TestAnalyze_Missing(t *testing.T) {
	graph := types.NewCodeGraph()
	graph.Files["a.py"] = 10
	complete := analyzed(graph, types.FunctionMetric{File: "a.py", Line: 1, LineCount: 1, Complexity: 1})
	functionsOnly, graphOnly := complete[:1], complete[1:]

	tests := []struct {
		name     string
		results  []*types.AnalysisResult
		measured []string
		covered  float64
	}{
		{"both", complete, []string{"1.3.1", "1.3.2", "1.3.3", "1.3.4", "2.2.1", "2.2.2", "2.2.3", "2.2.4"}, 0.25},
		{"C3 only", graphOnly, []string{"1.3.1", "1.3.3", "2.2.1", "2.2.2", "2.2.3", "2.2.4"}, 0.15},
		{"C1 only", functionsOnly, nil, 0},
		{"C3 without a graph", analyzed(nil), nil, 0},
		{"none", nil, nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report := analyzeModel(t, nil, tt.results)
			var measured []string
			for id, criterion := range criteria(t, report) {
				if criterion.Status == types.MMIMeasured {
					measured = append(measured, id)
				} else if criterion.Status != types.MMIMissing {
					t.Errorf("%s is %s, want missing", id, criterion.Status)
				}
			}
			slices.Sort(measured)
			if !slices.Equal(measured, tt.measured) {
				t.Errorf("measured %v, want %v", measured, tt.measured)
			}
			if report.Complete || report.WeightCovered != tt.covered {
				t.Errorf("complete %v with %v covered, want a range with %v", report.Complete, report.WeightCovered, tt.covered)
			}
		})
	}
}

// TestAnalyze_LeavesInputAlone checks that the graph can be read again, as C3 shares it.
func TestAnalyze_LeavesInputAlone(t *testing.T) {
	build := func() *types.CodeGraph {
		graph := types.NewCodeGraph()
		graph.Files["a.py"], graph.Files["b.py"] = 1, 1
		graph.FileDeps["a.py"] = []string{"b.py"}
		return graph
	}
	graph := build()
	functions := []types.FunctionMetric{{Name: "b", File: "/repo/b.py", LineCount: 60}, {Name: "a", File: "/repo/a.py", LineCount: 70}}
	before := slices.Clone(functions)
	analyzeGraph(t, graph, functions...)
	if !reflect.DeepEqual(graph, build()) || !slices.Equal(functions, before) {
		t.Errorf("Analyze changed its input: %+v, %+v", graph, functions)
	}
}
