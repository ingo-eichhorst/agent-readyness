package mmi

import (
	"cmp"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ingo-eichhorst/agent-readyness/internal/analyzer/shared"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// The book leaves these limits open or gives a range. A unit is too large or too
// complex above the limit, not at it.
const (
	maxClassLines       = 1000 // 1.3.1: lines of a file, which stands for a class here
	maxMethodLines      = 50   // 1.3.2: lines of a function, comments and blank lines included
	maxPackageClasses   = 40   // 1.3.3: classes in one folder
	maxMethodComplexity = 20   // 1.3.4: cyclomatic complexity of a function
)

const percent = 100

// Analyze measures the criteria, adds the answers of the reviewers and evaluates the
// index. It reads the functions found by C1 and the code graph built by C3, so it runs
// after the analyzers. Without a model it measures what needs nothing but the code.
// Criteria it cannot measure are reported as missing. Model.Check must know all files of
// the graph. If nobody has called it, Analyze does, and fails if the model does not fit.
func Analyze(rootDir string, results []*types.AnalysisResult, model *Model) (*types.MMIReport, error) {
	if model == nil {
		model = &Model{}
	}
	known := make(map[string]types.MMICriterion)
	var ignored *types.MMIIgnoredCycles
	if c3, ok := findMetrics[*types.C3Metrics](results, "c3"); ok && c3.Graph != nil {
		if model.placed == nil {
			if err := model.Check(slices.Collect(maps.Keys(c3.Graph.Files))); err != nil {
				return nil, err
			}
		}
		measureModel(known, c3.Graph, model.placed)
		measureSizes(known, c3.Graph)
		ignored = measureCycles(known, c3.Graph, model.placed)
		if c1, ok := findMetrics[*types.C1Metrics](results, "c1"); ok {
			measureFunctions(known, relativeFunctions(rootDir, c1.Functions), c3.Graph)
		}
	}
	for id, answer := range model.answers {
		known[id] = types.MMICriterion{Status: types.MMIReviewed, Score: Rating[answer]}
	}

	report := buildReport(known)
	report.Review = model.review
	if ignored != nil && len(model.ignoreCycles) > 0 {
		ignored.Patterns = model.ignoreCycles
		report.IgnoredCycles = ignored
	}
	return report, nil
}

// findMetrics returns the metrics that an analyzer stored under key. They are missing
// if the analyzer failed.
func findMetrics[T types.CategoryMetrics](results []*types.AnalysisResult, key string) (metrics T, ok bool) {
	for _, result := range results {
		if metrics, ok = result.Metrics[key].(T); ok {
			return metrics, true
		}
	}
	return metrics, false
}

// buildReport evaluates the criteria and lists all 22 of them by section.
func buildReport(known map[string]types.MMICriterion) *types.MMIReport {
	results := make(map[string]Result, len(known))
	for id, criterion := range known {
		results[id] = toResult(criterion)
	}
	idx := Evaluate(results)

	report := &types.MMIReport{
		Low:           idx.Low,
		High:          idx.High,
		WeightCovered: idx.WeightCovered,
		Complete:      idx.Complete,
	}
	for i, section := range Sections {
		score := idx.Sections[i]
		out := types.MMISection{
			ID: section.ID, Weight: section.Weight,
			Low: score.Low, High: score.High, Complete: score.Complete,
		}
		for _, id := range section.Criteria {
			criterion, ok := known[id]
			if !ok {
				criterion = types.MMICriterion{Status: types.MMIMissing}
			}
			criterion.ID = id
			out.Criteria = append(out.Criteria, criterion)
		}
		report.Sections = append(report.Sections, out)
	}
	return report
}

// toResult reduces a criterion to what the evaluation needs.
func toResult(criterion types.MMICriterion) Result {
	switch criterion.Status {
	case types.MMIMeasured, types.MMIReviewed:
		return Result{Status: Scored, Score: criterion.Score}
	case types.MMINotApplicable:
		return Result{Status: NotApplicable}
	default:
		return Result{Status: Missing}
	}
}

// measureFunctions rates the functions that C1 found (1.3.2 and 1.3.4).
func measureFunctions(measured map[string]types.MMICriterion, functions []types.FunctionMetric, graph *types.CodeGraph) {
	long := worst(functions, maxMethodLines, func(f types.FunctionMetric) int { return f.LineCount })
	measured["1.3.2"] = share("1.3.2", linesCovered(long), totalLines(graph), functionEvidence(long,
		func(f types.FunctionMetric) (int, string) {
			return f.LineCount, fmt.Sprintf("%s has %d lines", f.Name, f.LineCount)
		}))

	complex := worst(functions, maxMethodComplexity, func(f types.FunctionMetric) int { return f.Complexity })
	measured["1.3.4"] = share("1.3.4", len(complex), len(functions), functionEvidence(complex,
		func(f types.FunctionMetric) (int, string) {
			return f.Complexity, fmt.Sprintf("%s has complexity %d", f.Name, f.Complexity)
		}))
}

// measureSizes rates the sizes of classes and packages (1.3.1 and 1.3.3).
func measureSizes(measured map[string]types.MMICriterion, graph *types.CodeGraph) {
	largeLines, largeFiles := 0, above(graph.Files, maxClassLines)
	for _, file := range largeFiles {
		largeLines += graph.Files[file]
	}
	measured["1.3.1"] = share("1.3.1", largeLines, totalLines(graph), sizeEvidence(largeFiles, graph.Files, "%d lines"))

	classes, _ := classGraph(graph)
	classesPerPackage := make(map[string]int)
	for _, file := range classes {
		classesPerPackage[path.Dir(file)]++
	}
	crowded, largePackages := 0, above(classesPerPackage, maxPackageClasses)
	for _, folder := range largePackages {
		crowded += classesPerPackage[folder]
	}
	measured["1.3.3"] = share("1.3.3", crowded, len(classes), sizeEvidence(largePackages, classesPerPackage, "%d classes"))
}

// measureCycles rates the cycles (2.2) and returns those on the ignore_cycles list.
func measureCycles(measured map[string]types.MMICriterion, graph *types.CodeGraph, placed *placements) *types.MMIIgnoredCycles {
	ignored := &types.MMIIgnoredCycles{}
	classes, classDeps := classGraph(graph)
	classCycles, accepted := placed.splitCycles(shared.Cycles(slices.Collect(maps.Keys(classes)), classDeps),
		func(class string) []string { return []string{classes[class]} })
	measured["2.2.1"] = share("2.2.1", members(classCycles), len(classes), cycleEvidence(classCycles, "classes", classes))
	measured["2.2.3"] = largestCycle("2.2.3", classCycles, len(classes), classes)
	ignored.Classes = len(accepted)
	ignored.Evidence = cycleEvidence(accepted, "classes", classes)

	packages, packageDeps := packageGraph(graph)
	filesIn := make(map[string][]string)
	for file := range graph.Files {
		filesIn[path.Dir(file)] = append(filesIn[path.Dir(file)], file)
	}
	packageCycles, accepted := placed.splitCycles(shared.Cycles(slices.Collect(maps.Keys(packages)), packageDeps),
		func(folder string) []string { return filesIn[folder] })
	measured["2.2.2"] = share("2.2.2", members(packageCycles), len(packages), cycleEvidence(packageCycles, "packages", packages))
	measured["2.2.4"] = largestCycle("2.2.4", packageCycles, len(packages), packages)
	ignored.Packages = len(accepted)
	ignored.Evidence = append(ignored.Evidence, cycleEvidence(accepted, "packages", packages)...)
	return ignored
}

// classGraph returns the classes, each with the file that holds it, and what they use.
// A class is a named type with its methods in Go and a file in Python and TypeScript,
// because their graph is per file.
func classGraph(graph *types.CodeGraph) (fileOf map[string]string, deps map[string][]string) {
	fileOf, deps = maps.Clone(graph.Classes), maps.Clone(graph.ClassDeps)
	for file := range graph.Files {
		if !isGo(file) {
			fileOf[file] = file
			deps[file] = graph.FileDeps[file]
		}
	}
	return fileOf, deps
}

// packageGraph groups the files by folder. It maps each package to its folder, which is
// its name too, and to the packages it uses.
func packageGraph(graph *types.CodeGraph) (folderOf map[string]string, deps map[string][]string) {
	folderOf, deps = make(map[string]string), make(map[string][]string)
	for _, file := range slices.Sorted(maps.Keys(graph.Files)) {
		from := path.Dir(file)
		folderOf[from] = from
		for _, used := range graph.FileDeps[file] {
			if to := path.Dir(used); to != from && !slices.Contains(deps[from], to) {
				deps[from] = append(deps[from], to)
			}
		}
	}
	return folderOf, deps
}

func isGo(file string) bool {
	return strings.HasSuffix(file, ".go")
}

// share rates a part of a whole as a percentage. A share of nothing cannot be rated.
func share(id string, count, of int, evidence []types.EvidenceItem) types.MMICriterion {
	if of == 0 {
		return types.MMICriterion{Status: types.MMINotApplicable}
	}
	// A single division gives the same number as the limit in the table when both are
	// equal. Multiplying last would not, and the limits are strict.
	return rate(id, float64(percent*count)/float64(of), count, of, evidence)
}

// largestCycle rates the size of the largest cycle. Without any nodes there is nothing
// that could form one. Evidence names its members.
func largestCycle(id string, cycles [][]string, nodes int, fileOf map[string]string) types.MMICriterion {
	if nodes == 0 {
		return types.MMICriterion{Status: types.MMINotApplicable}
	}
	if len(cycles) == 0 {
		return rate(id, 0, 0, nodes, nil)
	}
	size := len(cycles[0])
	return rate(id, float64(size), size, nodes, memberEvidence(cycles[0], fileOf))
}

// rate looks the score of a raw value up in the step table.
func rate(id string, raw float64, count, of int, evidence []types.EvidenceItem) types.MMICriterion {
	return types.MMICriterion{
		Status:   types.MMIMeasured,
		Raw:      raw,
		Score:    Table[id].Score(raw),
		Count:    count,
		Of:       of,
		Evidence: evidence,
	}
}

// relativeFunctions returns the functions with paths relative to the root. C1 stores
// absolute paths for Go and relative ones for Python and TypeScript.
func relativeFunctions(rootDir string, functions []types.FunctionMetric) []types.FunctionMetric {
	relative := slices.Clone(functions)
	for i, function := range relative {
		if !filepath.IsAbs(function.File) {
			continue
		}
		if relPath, err := filepath.Rel(rootDir, function.File); err == nil {
			relative[i].File = filepath.ToSlash(relPath)
		}
	}
	return relative
}

// worst returns the functions above a limit, the largest value first.
func worst(functions []types.FunctionMetric, limit int, value func(types.FunctionMetric) int) []types.FunctionMetric {
	var found []types.FunctionMetric
	for _, function := range functions {
		if value(function) > limit {
			found = append(found, function)
		}
	}
	slices.SortStableFunc(found, func(a, b types.FunctionMetric) int {
		return cmp.Or(
			cmp.Compare(value(b), value(a)),
			cmp.Compare(a.File, b.File),
			cmp.Compare(a.Line, b.Line),
		)
	})
	return found
}

// linesCovered counts the lines that the functions cover. A line that belongs to two of
// them counts once: C1 lists a nested Python function next to the one around it.
func linesCovered(functions []types.FunctionMetric) int {
	byFile := make(map[string][]types.FunctionMetric)
	for _, function := range functions {
		byFile[function.File] = append(byFile[function.File], function)
	}
	total := 0
	for _, inFile := range byFile {
		slices.SortFunc(inFile, func(a, b types.FunctionMetric) int { return cmp.Compare(a.Line, b.Line) })
		covered := 0 // last line that is counted already
		for _, function := range inFile {
			last := function.Line + function.LineCount - 1
			if last > covered {
				total += last - max(covered, function.Line-1)
				covered = last
			}
		}
	}
	return total
}

func totalLines(graph *types.CodeGraph) int {
	total := 0
	for _, lines := range graph.Files {
		total += lines
	}
	return total
}

// above returns the names whose size is over a limit, the largest first.
func above(sizes map[string]int, limit int) []string {
	var found []string
	for name, size := range sizes {
		if size > limit {
			found = append(found, name)
		}
	}
	slices.SortFunc(found, func(a, b string) int {
		return cmp.Or(cmp.Compare(sizes[b], sizes[a]), cmp.Compare(a, b))
	})
	return found
}

// members counts the nodes in all cycles.
func members(cycles [][]string) int {
	total := 0
	for _, cycle := range cycles {
		total += len(cycle)
	}
	return total
}
