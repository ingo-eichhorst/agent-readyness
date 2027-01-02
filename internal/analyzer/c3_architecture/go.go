package c3

import (
	"go/types"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ingo-eichhorst/agent-readyness/internal/analyzer/shared"
	"github.com/ingo-eichhorst/agent-readyness/internal/parser"
	arstypes "github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// Constants for C3 metrics computation.
const (
	modulePathMinPartsC3 = 3
)

// C3Analyzer implements the pipeline.Analyzer interface for C3: Architectural Navigability.
// It also implements GoAwareAnalyzer for Go-specific analysis via SetGoPackages.
type C3Analyzer struct {
	pkgs     []*parser.ParsedPackage
	tsParser *parser.TreeSitterParser
}

// NewC3Analyzer creates a C3Analyzer with Tree-sitter parser for multi-language analysis.
func NewC3Analyzer(tsParser *parser.TreeSitterParser) *C3Analyzer {
	return &C3Analyzer{tsParser: tsParser}
}

// Name returns the analyzer display name.
func (a *C3Analyzer) Name() string {
	return "C3: Architecture"
}

// SetGoPackages stores Go-specific parsed packages for use during Analyze.
func (a *C3Analyzer) SetGoPackages(pkgs []*parser.ParsedPackage) {
	a.pkgs = pkgs
}

// Analyze runs all 5 C3 sub-analyses and returns a combined AnalysisResult.
// It also returns the code graph, which the MMI reads (see package mmi).
func (a *C3Analyzer) Analyze(targets []*arstypes.AnalysisTarget) (*arstypes.AnalysisResult, error) {
	metrics := &arstypes.C3Metrics{}
	fanout := &fanoutTotal{}

	if a.pkgs != nil {
		metrics = a.analyzeGoC3(fanout)
	}

	metrics.Graph = arstypes.NewCodeGraph()
	complete, cyclesKnown := true, true
	for _, target := range targets {
		if !a.analyzeTarget(target, metrics, fanout) {
			complete = false
			// Files that could not be read can hide a cycle. Go packages cannot.
			cyclesKnown = cyclesKnown && target.Language == arstypes.LangGo
		}
	}
	if !complete {
		metrics.Graph = nil // a part of the code must not pass for the whole
	}
	if !cyclesKnown {
		metrics.ModuleCount = 0
	}
	metrics.ModuleFanout = fanout.summary()
	// A project with one language keeps the 0 that it always had without source files.
	if !fanout.measured && shared.SeveralLanguages(a.pkgs, targets) {
		metrics.Unavailable = map[string]bool{"module_fanout_avg": true}
	}

	return &arstypes.AnalysisResult{
		Name:     "C3: Architecture",
		Category: "C3",
		Metrics:  map[string]arstypes.CategoryMetrics{"c3": metrics},
	}, nil
}

// analyzeTarget dispatches a single analysis target to the appropriate language handler.
// It returns false if the files of the target could not be read.
func (a *C3Analyzer) analyzeTarget(target *arstypes.AnalysisTarget, metrics *arstypes.C3Metrics, fanout *fanoutTotal) bool {
	if target.Language == arstypes.LangGo {
		if a.pkgs == nil {
			return false
		}
		// The metrics for Go come from analyzeGoC3. Only the code graph needs the target.
		addGoCode(metrics.Graph, filterSourcePackages(a.pkgs), target)
		return true
	}
	if a.tsParser == nil {
		return false
	}

	switch target.Language {
	case arstypes.LangPython:
		parsed, err := a.tsParser.ParseTargetFiles(target)
		if err != nil {
			return false
		}
		defer parser.CloseAll(parsed)
		maxD, avgD := shared.AnalyzeDirectoryDepth(parsed, target.RootDir)
		graph, srcFiles := pyBuildImportGraph(parsed), shared.FilterTreeSitterFiles(parsed, isTestFileByPath)
		mergeTargetMetrics(metrics, graph, pyDetectDeadCode(parsed), maxD, avgD, srcFiles)
		fanout.addFiles(graph, len(srcFiles))

	case arstypes.LangTypeScript:
		parsed, err := a.tsParser.ParseTargetFiles(target)
		if err != nil {
			return false
		}
		defer parser.CloseAll(parsed)
		maxD, avgD := shared.AnalyzeDirectoryDepth(parsed, target.RootDir)
		graph, srcFiles := tsBuildImportGraph(parsed, target.RootDir), shared.FilterTreeSitterFiles(parsed, tsIsTestFile)
		mergeTargetMetrics(metrics, graph, tsDetectDeadCode(parsed), maxD, avgD, srcFiles)
		fanout.addFiles(graph, len(srcFiles))
	}
	return true
}

// mergeTargetMetrics merges language-specific analysis results into the combined metrics.
func mergeTargetMetrics(metrics *arstypes.C3Metrics, graph *shared.ImportGraph, dead []arstypes.DeadExport, maxDepth int, avgDepth float64, srcFiles []*parser.ParsedTreeSitterFile) {
	mergeDepthMetrics(metrics, maxDepth, avgDepth)
	mergeCycleDeps(metrics, graph, len(srcFiles))
	addImportGraph(metrics.Graph, srcFiles, graph)
	metrics.DeadExports = append(metrics.DeadExports, dead...)
}

// mergeDepthMetrics updates directory depth metrics with higher values.
func mergeDepthMetrics(metrics *arstypes.C3Metrics, maxDepth int, avgDepth float64) {
	if maxDepth > metrics.MaxDirectoryDepth {
		metrics.MaxDirectoryDepth = maxDepth
	}
	if avgDepth > metrics.AvgDirectoryDepth {
		metrics.AvgDirectoryDepth = avgDepth
	}
}

// mergeCycleDeps adds the groups of files that depend on each other, largest first across
// all languages, and counts all files. The graph lists only files that import others, so
// it does not know their number.
func mergeCycleDeps(metrics *arstypes.C3Metrics, graph *shared.ImportGraph, srcFileCount int) {
	cycles := detectCircularDeps(graph)
	metrics.CircularDeps = append(metrics.CircularDeps, cycles...)
	slices.SortStableFunc(metrics.CircularDeps, func(a, b []string) int { return len(b) - len(a) })
	metrics.ModuleCount += srcFileCount
}

// analyzeGoC3 runs Go-specific C3 analysis.
func (a *C3Analyzer) analyzeGoC3(fanout *fanoutTotal) *arstypes.C3Metrics {
	srcPkgs := filterSourcePackages(a.pkgs)

	modulePath := detectModulePath(srcPkgs)
	graph := shared.BuildImportGraph(srcPkgs, modulePath)

	maxDepth, avgDepth := analyzeDirectoryDepth(srcPkgs, modulePath)
	fanout.addPackages(srcPkgs, graph)
	cycles := detectCircularDeps(graph)
	importComp := analyzeImportComplexity(srcPkgs, modulePath)
	deadExports := detectDeadCode(srcPkgs)

	return &arstypes.C3Metrics{
		MaxDirectoryDepth: maxDepth,
		AvgDirectoryDepth: avgDepth,
		CircularDeps:      cycles,
		ModuleCount:       countModules(srcPkgs),
		ImportComplexity:  importComp,
		DeadExports:       deadExports,
	}
}

// filterSourcePackages returns only non-test packages.
func filterSourcePackages(pkgs []*parser.ParsedPackage) []*parser.ParsedPackage {
	var result []*parser.ParsedPackage
	for _, pkg := range pkgs {
		if pkg.ForTest == "" {
			result = append(result, pkg)
		}
	}
	return result
}

// countModules counts the packages that have code. A folder with nothing but tests or
// generated files is a package without files.
func countModules(pkgs []*parser.ParsedPackage) int {
	count := 0
	for _, pkg := range pkgs {
		if len(pkg.GoFiles) > 0 {
			count++
		}
	}
	return count
}

// analyzeDirectoryDepth computes the max and average directory depth relative to module root.
// Depth is measured as the number of path segments in the package's relative import path.
// Skips packages outside the module (stdlib, vendor, external deps).
func analyzeDirectoryDepth(pkgs []*parser.ParsedPackage, modulePath string) (int, float64) {
	if len(pkgs) == 0 {
		return 0, 0
	}

	maxDepth := 0
	totalDepth := 0

	for _, pkg := range pkgs {
		depth := packageDepth(pkg.PkgPath, modulePath)
		totalDepth += depth
		if depth > maxDepth {
			maxDepth = depth
		}
	}

	avg := float64(totalDepth) / float64(len(pkgs))
	return maxDepth, avg
}

// packageDepth computes the directory nesting depth of a package relative to its module root.
// Example: "github.com/foo/bar/internal/deep" with module "github.com/foo/bar" -> depth 2
// Depth measures relative path segment count (internal/deep = 2 segments).
func packageDepth(pkgPath, modulePath string) int {
	if pkgPath == modulePath {
		return 0
	}
	rel := strings.TrimPrefix(pkgPath, modulePath+"/")
	if rel == pkgPath {
		return 0
	}
	return len(strings.Split(rel, "/"))
}

// analyzeImportComplexity computes the maximum import path depth across all packages.
// Depth is measured by segment count (slashes) relative to module root.
// Example: mymodule/internal/analyzer/c1_code_quality has depth=3 (internal, analyzer, c1_code_quality).
// It returns nil if there is no source file to measure. Code without imports from its own
// module is measured, with the average 0.
func analyzeImportComplexity(pkgs []*parser.ParsedPackage, modulePath string) *arstypes.MetricSummary {
	if shared.FirstGoFile(pkgs) == "" || modulePath == "" {
		return nil
	}

	var totalSegments int
	var count int
	maxSegments := 0
	maxEntity := ""

	prefix := modulePath + "/"

	for _, pkg := range pkgs {
		for _, importPath := range slices.Sorted(maps.Keys(pkg.Imports)) {
			if !strings.HasPrefix(importPath, prefix) {
				continue
			}
			rel := strings.TrimPrefix(importPath, prefix)
			segments := len(strings.Split(rel, "/"))
			totalSegments += segments
			count++
			if segments > maxSegments {
				maxSegments = segments
				maxEntity = importPath
			}
		}
	}

	if count == 0 {
		return &arstypes.MetricSummary{}
	}

	return &arstypes.MetricSummary{
		Avg:       float64(totalSegments) / float64(count),
		Max:       maxSegments,
		MaxEntity: maxEntity,
	}
}

// detectDeadCode finds exported functions and types that are never referenced
// by any other package in the module.
//
// Conservative approach:
// - Only flags functions and types (not vars/consts which may be config/constants)
// - Skips main/init (special runtime functions)
// - Skips test packages (test-only exports are valid)
// - Requires multi-package module (single-package projects have no cross-package refs)
//
// Uses go/types TypesInfo.Uses to track cross-package references via type-checker.
// An exported object with no uses from other packages is considered dead.
// exportedSymbol represents a single exported symbol from a Go package.
type exportedSymbol struct {
	pkg  string
	name string
	file string
	line int
	kind string
	obj  types.Object
}

func detectDeadCode(pkgs []*parser.ParsedPackage) []arstypes.DeadExport {
	exports := collectExportedSymbols(pkgs)
	crossPkgRef := buildCrossPackageRefs(pkgs)
	return filterDeadExports(exports, crossPkgRef, len(pkgs))
}

// collectExportedSymbols gathers all exported funcs and types from packages.
func collectExportedSymbols(pkgs []*parser.ParsedPackage) []exportedSymbol {
	var exports []exportedSymbol
	for _, pkg := range pkgs {
		if pkg.Types == nil || pkg.TypesInfo == nil {
			continue
		}
		exports = append(exports, collectPackageExports(pkg)...)
	}
	return exports
}

// collectPackageExports extracts exported funcs and types from a single package scope.
// The scope also knows what generated files declare; those exports are left out.
func collectPackageExports(pkg *parser.ParsedPackage) []exportedSymbol {
	var exports []exportedSymbol
	scope := pkg.Types.Scope()
	for _, name := range scope.Names() {
		obj := scope.Lookup(name)
		if !obj.Exported() || !pkg.Declares(obj) {
			continue
		}
		kind, skip := classifyExportedObject(obj, name)
		if skip {
			continue
		}
		file, line := objectPosition(obj, pkg)
		exports = append(exports, exportedSymbol{
			pkg: pkg.PkgPath, name: name, file: file, line: line, kind: kind, obj: obj,
		})
	}
	return exports
}

// classifyExportedObject returns the kind string for an exported object.
// Returns skip=true if the object should be excluded from dead code detection.
func classifyExportedObject(obj types.Object, name string) (kind string, skip bool) {
	switch obj.(type) {
	case *types.Func:
		if name == "main" || name == "init" {
			return "", true
		}
		return "func", false
	case *types.TypeName:
		return "type", false
	default:
		return "", true
	}
}

// objectPosition extracts file and line from a types.Object position.
func objectPosition(obj types.Object, pkg *parser.ParsedPackage) (string, int) {
	pos := obj.Pos()
	if pos.IsValid() && pkg.Fset != nil {
		position := pkg.Fset.Position(pos)
		return position.Filename, position.Line
	}
	return "", 0
}

// buildCrossPackageRefs builds a set of objects referenced from a different package.
func buildCrossPackageRefs(pkgs []*parser.ParsedPackage) map[types.Object]bool {
	crossPkgRef := make(map[types.Object]bool)
	for _, pkg := range pkgs {
		maps.Copy(crossPkgRef, pkg.UsedByGenerated)
		if pkg.TypesInfo == nil {
			continue
		}
		for _, obj := range pkg.TypesInfo.Uses {
			if obj.Pkg() != nil && obj.Pkg().Path() != pkg.PkgPath {
				crossPkgRef[obj] = true
			}
		}
	}
	return crossPkgRef
}

// filterDeadExports returns exports that have no cross-package references.
func filterDeadExports(exports []exportedSymbol, crossPkgRef map[types.Object]bool, pkgCount int) []arstypes.DeadExport {
	if pkgCount <= 1 {
		return nil
	}
	var dead []arstypes.DeadExport
	for _, exp := range exports {
		if crossPkgRef[exp.obj] {
			continue
		}
		dead = append(dead, arstypes.DeadExport{
			Package: exp.pkg,
			Name:    exp.name,
			File:    filepath.Base(exp.file),
			Line:    exp.line,
			Kind:    exp.kind,
		})
	}
	return dead
}

// detectModulePath walks up the directory tree to find go.mod and extracts module path.
// Falls back to common prefix heuristic if go.mod not found or malformed.
// This is used to compute relative package paths for depth and fanout calculations.
func detectModulePath(pkgs []*parser.ParsedPackage) string {
	if len(pkgs) == 0 {
		return ""
	}

	// Try to find go.mod by walking up from the first source file
	if goFile := shared.FirstGoFile(pkgs); goFile != "" {
		dir := filepath.Dir(goFile)
		for {
			modFile := filepath.Join(dir, "go.mod")
			data, err := readFile(modFile)
			if err == nil {
				for _, line := range strings.Split(string(data), "\n") {
					line = strings.TrimSpace(line)
					if strings.HasPrefix(line, "module ") {
						return strings.TrimSpace(strings.TrimPrefix(line, "module"))
					}
				}
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}

	// Fallback: use common prefix of package paths
	if len(pkgs) > 0 {
		path := pkgs[0].PkgPath
		// Use everything up to the first package component
		parts := strings.Split(path, "/")
		if len(parts) >= modulePathMinPartsC3 {
			return strings.Join(parts[:modulePathMinPartsC3], "/")
		}
		return path
	}
	return ""
}

// readFile reads a file and returns its content.
var readFile = os.ReadFile
