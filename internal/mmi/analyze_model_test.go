package mmi

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// graphOf builds a code graph from rows such as "10 a/x.py b/y.py": lines, file and the
// files it uses.
func graphOf(rows ...string) *types.CodeGraph {
	graph := types.NewCodeGraph()
	for _, row := range rows {
		fields := strings.Fields(row)
		graph.Files[fields[1]], _ = strconv.Atoi(fields[0])
		graph.FileDeps[fields[1]] = fields[2:]
	}
	return graph
}

// analyzeWith runs Analyze with the content of an `architecture` block.
func analyzeWith(t *testing.T, block string, graph *types.CodeGraph, functions ...types.FunctionMetric) map[string]types.MMICriterion {
	t.Helper()
	return criteria(t, analyzeModel(t, readModel(t, block), analyzed(graph, functions...)))
}

func assertStatus(t *testing.T, got types.MMICriterion, want types.MMIStatus) {
	t.Helper()
	if got.Status != want || got.Raw != 0 || got.Score != 0 || got.Count != 0 || got.Of != 0 {
		t.Errorf("%s = %+v, want %s without numbers", got.ID, got, want)
	}
}

// TestAnalyze_WorkedExample checks the rows of issue #94, section 9, that need the model.
// The graph is a snapshot of this repository at 41f0368. 1.1.4 is 3.5032 and not 3.5018,
// because ARS counts the last line of a file that the issue leaves out.
func TestAnalyze_WorkedExample(t *testing.T) {
	folder := filepath.Join("..", "..", "testdata", "architecture")
	config, err := os.ReadFile(filepath.Join(folder, "agent-readyness.yml"))
	if err != nil {
		t.Fatal(err)
	}
	model, err := ReadModel(config)
	if err != nil {
		t.Fatal(err)
	}
	// The snapshot has no types and functions. These stand for the 154 types and 709
	// functions, 2 of them complex, and for the 1,665 lines of long functions.
	graph := readSnapshot(t, filepath.Join(folder, "agent-readyness-graph.txt"))
	for i := range 154 {
		graph.Classes[fmt.Sprintf("app/p%d.T", i)] = fmt.Sprintf("p%d/a.go", i)
	}
	functions := make([]types.FunctionMetric, 709)
	functions[0].LineCount = 1665
	functions[1].Complexity, functions[2].Complexity = 22, 22

	report := analyzeModel(t, model, analyzed(graph, functions...))
	assertNear(t, "low", report.Low, 3.90, 0.005)
	assertNear(t, "high", report.High, 8.23, 0.005)
	assertNear(t, "weight covered", report.WeightCovered, 0.40, tolerance)
	got := criteria(t, report)

	assertMeasured(t, got["1.1.1"], 100*11633.0/20125, 1, 11633, 20125)
	assertMeasured(t, got["1.1.2"], 100, 10, 20125, 20125)
	assertMeasured(t, got["1.1.3"], 3563.0/(839*7), 9, 3563, 11633)
	assertMeasured(t, got["1.1.4"], 10471.0/(427*7), 4, 10471, 20125)
	assertEvidence(t, got["1.1.4"],
		`:0 10471 layer "analysis" is the largest with 10471 lines`,
		`:0 427 layer "foundation" is the smallest with 427 lines`)
	assertMeasured(t, got["2.1.1"], 0, 10, 0, 129)
	assertMeasured(t, got["2.1.2"], 100, 0, 4, 4)
	assertEvidence(t, got["2.1.2"],
		`internal/analyzer/c4_documentation/documentation.go:0 1 uses internal/agent/evaluator.go: module "c4" does not list "c7" under uses`,
		`internal/analyzer/c4_documentation/documentation.go:0 1 uses internal/agent/prompts.go: module "c4" does not list "c7" under uses`,
		`internal/scoring/extract_c3.go:0 1 uses internal/scoring/extract_c5.go: module "c3" does not list "c5" under uses`,
		`internal/scoring/extract_c6.go:0 1 uses internal/scoring/extract_c5.go: module "c6" does not list "c5" under uses`)
	for _, id := range []string{"1.1.5", "1.1.6", "1.2.1", "1.2.2", "3.1", "3.2", "3.3", "3.4"} {
		assertStatus(t, got[id], types.MMIMissing)
	}
}

// readSnapshot reads a graph whose rows refer to other rows by number.
func readSnapshot(t *testing.T, file string) *types.CodeGraph {
	t.Helper()
	content, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var rows [][]string
	for line := range strings.Lines(string(content)) {
		if !strings.HasPrefix(line, "#") {
			rows = append(rows, strings.Fields(line))
		}
	}
	graph := types.NewCodeGraph()
	for _, row := range rows {
		lines, err := strconv.Atoi(row[0])
		if err != nil {
			t.Fatal(err)
		}
		graph.Files[row[1]] = lines
		for _, number := range row[2:] {
			index, err := strconv.Atoi(number)
			if err != nil {
				t.Fatal(err)
			}
			graph.FileDeps[row[1]] = append(graph.FileDeps[row[1]], rows[index-1][1])
		}
	}
	return graph
}

// shop has a top, a middle and a bottom folder and one file outside.
func shop() *types.CodeGraph {
	return graphOf(
		"300 top/a.py middle/b.py bottom/c.py top/a2.py main.py",
		"100 top/a2.py top/a.py",
		"200 middle/b.py bottom/c.py top/a.py",
		"100 bottom/c.py middle/b.py",
		"0 bottom/empty.py top/a.py",
		"300 main.py top/a.py middle/b.py",
	)
}

func TestAnalyze_Layers(t *testing.T) {
	got := analyzeWith(t, `
  layers:
  - {name: top, match: [/top/**]}
  - {name: middle, match: [/middle/**]}
  - {name: bottom, match: [/bottom/**]}
`, shop())

	assertMeasured(t, got["1.1.2"], 70, 0, 700, 1000)
	assertEvidence(t, got["1.1.2"], "main.py:0 300 300 lines in no layer")
	assertMeasured(t, got["1.1.4"], 400.0/300, 8, 400, 700)
	// Files of one layer and main.py, which is in no layer, have no relations.
	assertMeasured(t, got["2.1.1"], 50, 0, 3, 6)
	assertEvidence(t, got["2.1.1"],
		`bottom/c.py:0 1 uses middle/b.py: layer "middle" is above "bottom"`,
		`bottom/empty.py:0 1 uses top/a.py: layer "top" is above "bottom"`,
		`middle/b.py:0 1 uses top/a.py: layer "top" is above "middle"`)
	for _, id := range []string{"1.1.1", "1.1.3", "1.2.1", "2.1.2", "3.1", "3.2"} {
		assertStatus(t, got[id], types.MMIMissing)
	}
}

func TestAnalyze_Modules(t *testing.T) {
	got := analyzeWith(t, `
  modules:
  - {name: top, match: [/top/**], uses: [middle]}
  - {name: middle, match: [/middle/**], uses: [top, bottom]}
  - {name: bottom, match: [/bottom/**]}
`, shop())
	assertMeasured(t, got["1.1.1"], 70, 4, 700, 1000) // 70 is a limit and does not pass it
	assertMeasured(t, got["1.1.3"], 400.0/300, 6, 400, 700)
	assertMeasured(t, got["2.1.2"], 50, 0, 3, 6)
	assertEvidence(t, got["2.1.2"],
		`bottom/c.py:0 1 uses middle/b.py: module "bottom" does not list "middle" under uses`,
		`bottom/empty.py:0 1 uses top/a.py: module "bottom" does not list "top" under uses`,
		`top/a.py:0 1 uses bottom/c.py: module "top" does not list "bottom" under uses`)
	for _, id := range []string{"1.1.2", "1.1.4", "1.2.1", "2.1.1", "3.1", "3.2"} {
		assertStatus(t, got[id], types.MMIMissing)
	}
}

// TestAnalyze_Patterns also checks that the interface of a pattern is one of its rules.
func TestAnalyze_Patterns(t *testing.T) {
	got := analyzeWith(t, `
  patterns:
  - {name: top, match: [/top/**], uses: [middle, bottom]}
  - {name: middle, match: [/middle/**], uses: [top, bottom], interface: [/middle/**]}
  - {name: bottom, match: [/bottom/**], uses: [middle], interface: [/bottom/empty.py]}
`, shop())
	assertMeasured(t, got["3.1"], 70, 4, 700, 1000)
	assertEvidence(t, got["3.1"], "main.py:0 300 300 lines in no pattern")
	assertMeasured(t, got["3.2"], 50, 0, 3, 6)
	assertEvidence(t, got["3.2"],
		`bottom/empty.py:0 1 uses top/a.py: pattern "bottom" does not list "top" under uses`,
		`middle/b.py:0 1 uses bottom/c.py: the file is not in the interface of pattern "bottom"`,
		`top/a.py:0 1 uses bottom/c.py: the file is not in the interface of pattern "bottom"`)
	for _, id := range []string{"1.1.1", "1.1.2", "1.1.3", "1.1.4", "1.2.1", "2.1.1", "2.1.2"} {
		assertStatus(t, got[id], types.MMIMissing)
		assertEvidence(t, got[id]) // 1.2.1 is about modules and layers, not about patterns
	}
}

// TestAnalyze_Balance checks the cases in which the formula needs care.
func TestAnalyze_Balance(t *testing.T) {
	// A single block would get 7 or 9 points.
	got := analyzeWith(t, "  layers: [{name: a, match: [/**]}]\n  modules: [{name: a, match: [/**]}]\n", shop())
	for _, id := range []string{"1.1.3", "1.1.4", "2.1.1", "2.1.2"} {
		assertStatus(t, got[id], types.MMINotApplicable)
	}
	// A module of empty files must not give a division by zero, which JSON cannot hold.
	got = analyzeWith(t, `
  modules:
  - {name: a, match: [/top/**]}
  - {name: b, match: [/bottom/empty.py]}
`, shop())
	assertMeasured(t, got["1.1.3"], 200, 0, 400, 400)
	// Nothing but empty files is nothing to rate. 0 would score 10.
	got = analyzeWith(t, "  modules:\n  - {name: a, match: [/a.py]}\n  - {name: b, match: [/b.py]}\n", graphOf("0 a.py", "0 b.py", "1 c.py"))
	assertStatus(t, got["1.1.3"], types.MMINotApplicable)
	// 3.5 is a limit of 1.1.3 and does not pass it.
	got = analyzeWith(t, "  modules:\n  - {name: a, match: [/a.py]}\n  - {name: b, match: [/b.py]}\n", graphOf("700 a.py", "100 b.py"))
	assertMeasured(t, got["1.1.3"], 3.5, 2, 700, 800)
}

func TestAnalyze_Interfaces(t *testing.T) {
	graph := graphOf("10 a/x.py b/api.py b/inner.py a/y.py", "10 a/y.py c/z.py", "10 b/api.py b/inner.py",
		"10 b/inner.py c/z.py", "10 c/z.py", "10 main.py b/inner.py")
	const modules = "  modules:\n  - {name: a, match: [/a/**], uses: [b, c]}\n  - {name: b, match: [/b/**], interface: [/b/api.py]}\n"

	got := analyzeWith(t, modules+"  - {name: c, match: [/c/**], interface: [/c/**]}\n", graph)
	assertMeasured(t, got["1.2.1"], 25, 0, 1, 4) // nobody uses a, so it needs no interface
	assertEvidence(t, got["1.2.1"], `a/x.py:0 1 uses b/inner.py: the file is not in the interface of module "b"`)
	// 2.1.2 is about uses alone, or the same relation would count against both criteria.
	assertMeasured(t, got["2.1.2"], 25, 0, 1, 4)
	assertEvidence(t, got["2.1.2"], `b/inner.py:0 1 uses c/z.py: module "b" does not list "c" under uses`)

	// c is used and has no interface: the rest must not pass for the whole.
	got = analyzeWith(t, modules+"  - {name: c, match: [/c/**]}\n", graph)
	assertStatus(t, got["1.2.1"], types.MMIMissing)
	assertEvidence(t, got["1.2.1"], `a/y.py:0 1 uses c/z.py: module "c" has no interface`)

	// Layers count too. The pair a/x.py and b/inner.py is in both views and counts once.
	got = analyzeWith(t, modules+`
  - {name: c, match: [/c/**], interface: [/c/**]}
  layers:
  - {name: upper, match: [/a/**, /main.py]}
  - {name: lower, match: [/b/**, /c/**], interface: [/b/api.py, /c/**]}
`, graph)
	assertMeasured(t, got["1.2.1"], 40, 0, 2, 5)
	assertEvidence(t, got["1.2.1"],
		`a/x.py:0 1 uses b/inner.py: the file is not in the interface of module "b"`,
		`main.py:0 1 uses b/inner.py: the file is not in the interface of layer "lower"`)

	// An interface that nobody uses leaves nothing to rate.
	got = analyzeWith(t, "  modules: [{name: a, match: [/a/**], interface: [/a/x.py]}]\n", graph)
	assertStatus(t, got["1.2.1"], types.MMINotApplicable)
}

// TestAnalyze_IgnoreCycles has a class cycle of two files, which is a package cycle too,
// and a larger one inside a folder.
func TestAnalyze_IgnoreCycles(t *testing.T) {
	graph := func() *types.CodeGraph {
		return graphOf("1 a/x.py b/y.py", "1 b/y.py a/x.py", "1 b/other.py",
			"1 db/m.py db/n.py", "1 db/n.py db/o.py", "1 db/o.py db/m.py")
	}
	report := func(block string) *types.MMIReport {
		return analyzeModel(t, readModel(t, block), analyzed(graph()))
	}

	all := report("  ignore_cycles: []\n")
	if all.IgnoredCycles != nil {
		t.Errorf("an empty list: %+v, want nothing", all.IgnoredCycles)
	}
	got := criteria(t, all)
	assertMeasured(t, got["2.2.1"], 100*5.0/6, 0, 5, 6)
	assertMeasured(t, got["2.2.2"], 100*2.0/3, 0, 2, 3)

	some := report("  ignore_cycles: [/db/**]\n")
	got = criteria(t, some)
	assertMeasured(t, got["2.2.1"], 100*2.0/6, 0, 2, 6)
	assertEvidence(t, got["2.2.1"], "a/x.py:0 2 2 classes depend on each other: a/x.py, b/y.py")
	assertMeasured(t, got["2.2.3"], 2, 10, 2, 6)
	assertMeasured(t, got["2.2.2"], 100*2.0/3, 0, 2, 3)
	assertIgnored(t, some, 1, 0, "db/m.py:0 3 3 classes depend on each other: db/m.py, db/n.py, db/o.py")

	// The package cycle goes only with all files of both packages.
	files := report("  ignore_cycles: [/a/x.py, /b/y.py]\n")
	got = criteria(t, files)
	assertMeasured(t, got["2.2.1"], 50, 0, 3, 6)
	assertMeasured(t, got["2.2.2"], 100*2.0/3, 0, 2, 3)
	assertIgnored(t, files, 1, 0, "a/x.py:0 2 2 classes depend on each other: a/x.py, b/y.py")
	folders := report("  ignore_cycles: [/a/**, /b/**]\n")
	assertMeasured(t, criteria(t, folders)["2.2.2"], 0, 10, 0, 3)
	assertMeasured(t, criteria(t, folders)["2.2.4"], 0, 10, 0, 3)
	assertIgnored(t, folders, 1, 1, "a/x.py:0 2 2 classes depend on each other: a/x.py, b/y.py",
		"a:0 2 2 packages depend on each other: a, b")

	// A cycle that reaches further than the list counts in full, and the list is still shown.
	partly := report("  ignore_cycles: [/a/**, /db/m.py]\n")
	assertMeasured(t, criteria(t, partly)["2.2.1"], 100*5.0/6, 0, 5, 6)
	assertIgnored(t, partly, 0, 0)
}

// TestAnalyze_IgnoreCyclesInGo checks that a type is ignored by the file that declares it.
func TestAnalyze_IgnoreCyclesInGo(t *testing.T) {
	graph := graphOf("1 model/a.go", "1 model/b.go")
	graph.Classes = map[string]string{"app/model.A": "model/a.go", "app/model.B": "model/b.go"}
	graph.ClassDeps = map[string][]string{"app/model.A": {"app/model.B"}, "app/model.B": {"app/model.A"}}
	report := analyzeModel(t, readModel(t, "  ignore_cycles: [/model/*.go]\n"), analyzed(graph))
	assertMeasured(t, criteria(t, report)["2.2.1"], 0, 10, 0, 2)
	assertIgnored(t, report, 1, 0, "model/a.go:0 2 2 classes depend on each other: model.A, model.B")
}

func assertIgnored(t *testing.T, report *types.MMIReport, classes, packages int, evidence ...string) {
	t.Helper()
	got := report.IgnoredCycles
	if got == nil || len(got.Patterns) == 0 || got.Classes != classes || got.Packages != packages {
		t.Fatalf("ignored = %+v, want %d and %d cycles and the list", got, classes, packages)
	}
	assertEvidence(t, types.MMICriterion{ID: "ignored_cycles", Evidence: got.Evidence}, evidence...)
}

// completeModel answers all 22 criteria for the graph of shop.
const completeModel = `
  layers:
  - {name: top, match: [/top/**, /main.py], interface: [/top/**]}
  - {name: rest, match: [/middle/**, /bottom/**], interface: [/middle/**, /bottom/c.py]}
  modules:
  - {name: top, match: [/top/**], uses: [middle], interface: [/top/a.py]}
  - {name: middle, match: [/middle/**], interface: [/middle/**]}
  - {name: bottom, match: [/bottom/**], interface: [/bottom/**]}
  patterns:
  - {name: page, match: [/top/**], uses: [service]}
  - {name: service, match: [/middle/**, /bottom/**]}
  review:
    clear_responsibilities: partial
    folders_mirror_architecture: yes
    interfaces_visible: no
    patterns_visible: yes
    domain_and_technical_separate: partial
    reviewed_by: [Ada]
    reviewed_at: 2026-12-30
`

// TestAnalyze_Complete checks that 22 answers give one value and no range, and that one
// open question is enough to turn it back into a range.
func TestAnalyze_Complete(t *testing.T) {
	functions := types.FunctionMetric{File: "top/a.py", Line: 1, LineCount: 10, Complexity: 1}
	report := analyzeModel(t, readModel(t, completeModel), analyzed(shop(), functions))
	got := criteria(t, report)
	for id, criterion := range got {
		want := types.MMIMeasured
		if _, measurable := Table[id]; !measurable {
			want = types.MMIReviewed
		}
		if criterion.Status != want {
			t.Errorf("%s is %s, want %s", id, criterion.Status, want)
		}
	}
	for id, score := range map[string]float64{"1.1.5": 5, "1.1.6": 10, "1.2.2": 0, "3.3": 10, "3.4": 5} {
		if got[id].Score != score {
			t.Errorf("%s scores %v, want %v", id, got[id].Score, score)
		}
	}
	if !report.Complete || report.Low != report.High || math.Abs(report.WeightCovered-1) > tolerance {
		t.Errorf("complete %v, %v to %v with %v covered, want one value", report.Complete, report.Low, report.High, report.WeightCovered)
	}
	if report.Review == nil || report.Review.At != "2026-12-30" {
		t.Errorf("review = %+v", report.Review)
	}

	open := strings.Replace(completeModel, "    patterns_visible: yes\n", "", 1)
	report = analyzeModel(t, readModel(t, open), analyzed(shop(), functions))
	if report.Complete || report.Low >= report.High {
		t.Errorf("one question is open: complete %v, %v to %v, want a range", report.Complete, report.Low, report.High)
	}
	assertStatus(t, criteria(t, report)["3.3"], types.MMIMissing)
}

// TestAnalyze_ModelWithoutCode checks that the answers of the reviewers stay if the code
// could not be read, and that the model is not blamed for files that nobody saw.
func TestAnalyze_ModelWithoutCode(t *testing.T) {
	report := analyzeModel(t, readModel(t, completeModel+"  ignore_cycles: [/gone/**]\n"), nil)
	if report.IgnoredCycles != nil {
		t.Errorf("ignored = %+v, but nobody looked for cycles", report.IgnoredCycles)
	}
	for id, criterion := range criteria(t, report) {
		want := types.MMIMissing
		if _, measurable := Table[id]; !measurable {
			want = types.MMIReviewed
		}
		if criterion.Status != want {
			t.Errorf("%s is %s, want %s", id, criterion.Status, want)
		}
	}
}

// TestAnalyze_FilesNotRead has a layer whose only file is for another platform. Check knows
// it and the graph does not. The layer has no size, so it stays out of the balance.
func TestAnalyze_FilesNotRead(t *testing.T) {
	model := readModel(t, `
  layers:
  - {name: windows, match: [/win/**]}
  - {name: a, match: [/a.py]}
  - {name: b, match: [/b.py]}
`)
	if err := model.Check([]string{"a.py", "b.py", "win/win_windows.go"}); err != nil {
		t.Fatalf("Check: %v", err)
	}
	got := criteria(t, analyzeModel(t, model, analyzed(graphOf("300 a.py b.py", "100 b.py"))))
	assertMeasured(t, got["1.1.2"], 100, 10, 400, 400)
	assertMeasured(t, got["1.1.4"], 1.5, 7, 300, 400)
	assertEvidence(t, got["1.1.4"], `:0 300 layer "a" is the largest with 300 lines`, `:0 100 layer "b" is the smallest with 100 lines`)
}

func TestAnalyze_ModelDoesNotFit(t *testing.T) {
	model := readModel(t, "  layers: [{name: a, match: [/gone/**]}]\n")
	if report, err := Analyze("/repo", analyzed(shop()), model); err == nil || report != nil {
		t.Errorf("got %v, %v, want an error and no report", report, err)
	}
}
