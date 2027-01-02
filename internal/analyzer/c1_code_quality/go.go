package c1

import (
	"fmt"
	"go/ast"
	"go/token"
	"os"
	"path/filepath"
	"strings"

	"github.com/fzipp/gocyclo"
	"github.com/ingo-eichhorst/agent-readyness/internal/analyzer/shared"
	"github.com/ingo-eichhorst/agent-readyness/internal/parser"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// Constants for C1 metrics computation.
const (
	modulePathMinParts = 3

	// Duplication detection thresholds shared across Go, Python, and TypeScript analyzers.
	dupMinStatements = 3  // Minimum statement count to detect as duplicate block
	dupMinLines      = 6  // Minimum line span to qualify as substantial duplication
	dupMaxWindowSize = 30 // Maximum window size to cap O(N²) blowup on large blocks
)

// C1Analyzer implements the pipeline.Analyzer interface for C1: Code Health metrics.
// It also implements GoAwareAnalyzer for Go-specific analysis via SetGoPackages.
type C1Analyzer struct {
	pkgs     []*parser.ParsedPackage
	tsParser *parser.TreeSitterParser
}

// NewC1Analyzer creates a C1Analyzer with Tree-sitter parser for multi-language analysis.
func NewC1Analyzer(tsParser *parser.TreeSitterParser) *C1Analyzer {
	return &C1Analyzer{tsParser: tsParser}
}

// Name returns the analyzer display name.
func (a *C1Analyzer) Name() string {
	return "C1: Code Health"
}

// c1MetricsResult is the internal result type stored in AnalysisResult.Metrics["c1"].
type c1MetricsResult = types.C1Metrics

// SetGoPackages stores Go-specific parsed packages for use during Analyze.
func (a *C1Analyzer) SetGoPackages(pkgs []*parser.ParsedPackage) {
	a.pkgs = pkgs
}

// largeFileLOCThreshold is the LOC count above which a file is considered "large"
// for the large_file_pct metric.
const largeFileLOCThreshold = 500

// c1Accumulator collects intermediate results across languages before final metric assembly.
type c1Accumulator struct {
	functions  []types.FunctionMetric
	duplicates []types.DuplicateBlock
	duplicated shared.Average      // duplicated lines among all lines
	fileLOCs   []int               // the lines of each file
	largest    types.MetricSummary // the largest file; has no average
}

// addFiles adds the files of one language.
func (acc *c1Accumulator) addFiles(sizes types.MetricSummary, locs []int, dups []types.DuplicateBlock, duplicated shared.Average) {
	shared.RaiseMax(&acc.largest, sizes)
	acc.fileLOCs = append(acc.fileLOCs, locs...)
	acc.duplicates = append(acc.duplicates, dups...)
	acc.duplicated.Add(duplicated)
}

// Analyze runs all 6 C1 sub-analyses on the given packages and returns
// a combined AnalysisResult with Category "C1".
func (a *C1Analyzer) Analyze(targets []*types.AnalysisTarget) (*types.AnalysisResult, error) {
	metrics := &c1MetricsResult{
		AfferentCoupling: make(map[string]int),
		EfferentCoupling: make(map[string]int),
	}
	acc := &c1Accumulator{}

	if a.pkgs != nil {
		a.accumulateGo(acc, metrics)
	}

	for _, target := range targets {
		a.accumulateTarget(target, acc)
	}

	assembleC1Metrics(metrics, acc)
	// A project with one language keeps the 0 that it always had without source files.
	if len(acc.fileLOCs) == 0 && shared.SeveralLanguages(a.pkgs, targets) {
		metrics.Unavailable = map[string]bool{"file_size_avg": true, "duplication_rate": true}
	}

	return &types.AnalysisResult{
		Name:     "C1: Code Health",
		Category: "C1",
		Metrics:  map[string]types.CategoryMetrics{"c1": metrics},
	}, nil
}

// accumulateGo runs Go-specific C1 analysis and adds results to the accumulator.
func (a *C1Analyzer) accumulateGo(acc *c1Accumulator, metrics *c1MetricsResult) {
	goFunctions, goDuplicates, goDuplicated, goFileSize, goFileLOCs, goCoupling := a.analyzeGoC1()
	acc.functions = append(acc.functions, goFunctions...)
	acc.addFiles(goFileSize, goFileLOCs, goDuplicates, goDuplicated)
	for k, v := range goCoupling.afferent {
		metrics.AfferentCoupling[k] = v
	}
	for k, v := range goCoupling.efferent {
		metrics.EfferentCoupling[k] = v
	}
}

// accumulateTarget dispatches a single analysis target to the appropriate language handler.
func (a *C1Analyzer) accumulateTarget(target *types.AnalysisTarget, acc *c1Accumulator) {
	if a.tsParser == nil {
		return
	}

	switch target.Language {
	case types.LangPython:
		parsed, err := a.tsParser.ParseTargetFiles(target)
		if err != nil {
			return
		}
		defer parser.CloseAll(parsed)
		srcFiles := shared.FilterTreeSitterFiles(parsed, shared.IsTestFileByPath)
		acc.functions = append(acc.functions, pyAnalyzeFunctions(srcFiles)...)
		sizes, locs := treeAnalyzeFileSizes(srcFiles)
		dups, duplicated := treeAnalyzeDuplication(srcFiles, pyDupConfig)
		acc.addFiles(sizes, locs, dups, duplicated)

	case types.LangTypeScript:
		parsed, err := a.tsParser.ParseTargetFiles(target)
		if err != nil {
			return
		}
		defer parser.CloseAll(parsed)
		srcFiles := shared.FilterTreeSitterFiles(parsed, shared.TsIsTestFile)
		acc.functions = append(acc.functions, tsAnalyzeFunctions(srcFiles)...)
		sizes, locs := treeAnalyzeFileSizes(srcFiles)
		dups, duplicated := treeAnalyzeDuplication(srcFiles, tsDupConfig)
		acc.addFiles(sizes, locs, dups, duplicated)
	}
}

// assembleC1Metrics builds the final C1 metrics from accumulated results.
func assembleC1Metrics(metrics *c1MetricsResult, acc *c1Accumulator) {
	metrics.Functions = acc.functions
	metrics.CyclomaticComplexity = computeComplexitySummary(acc.functions)
	metrics.FunctionLength = computeFunctionLengthSummary(acc.functions)
	metrics.DuplicatedBlocks = acc.duplicates
	metrics.DuplicationRate = acc.duplicated.Percent()

	size := shared.Average{Count: len(acc.fileLOCs)}
	large := shared.Average{Count: len(acc.fileLOCs)}
	for _, loc := range acc.fileLOCs {
		size.Sum += loc
		if loc > largeFileLOCThreshold {
			large.Sum++
		}
	}
	metrics.FileSize = acc.largest
	metrics.FileSize.Avg = size.Value()
	metrics.LargeFilePct = large.Percent()
}

// goCouplingResult holds afferent and efferent coupling maps from Go analysis.
type goCouplingResult struct {
	afferent map[string]int
	efferent map[string]int
}

// analyzeGoC1 runs Go-specific C1 analysis and returns its components.
func (a *C1Analyzer) analyzeGoC1() ([]types.FunctionMetric, []types.DuplicateBlock, shared.Average, types.MetricSummary, []int, goCouplingResult) {
	pkgs := a.pkgs
	var srcPkgs []*parser.ParsedPackage
	for _, pkg := range pkgs {
		if pkg.ForTest != "" {
			continue
		}
		srcPkgs = append(srcPkgs, pkg)
	}

	functions := analyzeFunctions(srcPkgs)
	fileSize, fileLOCs := analyzeFileSizes(srcPkgs)
	duplicates, duplicated := analyzeDuplication(srcPkgs)

	return functions, duplicates, duplicated, fileSize, fileLOCs, analyzeCoupling(srcPkgs)
}

// analyzeCoupling counts for each package which packages of the module import it and which
// it imports. Without a source file there is nothing to count and the maps stay empty: a
// directory with nothing but tests is a package too, and its 0 would pass for no coupling.
func analyzeCoupling(srcPkgs []*parser.ParsedPackage) goCouplingResult {
	coupling := goCouplingResult{
		afferent: make(map[string]int),
		efferent: make(map[string]int),
	}
	if shared.FirstGoFile(srcPkgs) == "" {
		return coupling
	}
	graph := shared.BuildImportGraph(srcPkgs, detectModulePath(srcPkgs))
	for _, pkg := range srcPkgs {
		coupling.afferent[pkg.PkgPath] = len(graph.Reverse[pkg.PkgPath])
		coupling.efferent[pkg.PkgPath] = len(graph.Forward[pkg.PkgPath])
	}
	return coupling
}

// analyzeFunctions extracts per-function complexity and line count from all source packages.
// Computes cyclomatic complexity for all functions using gocyclo.
// Matches complexity results to function declarations by position (line number).
// Minimum complexity is 1 (function with no branches has complexity=1).
func analyzeFunctions(pkgs []*parser.ParsedPackage) []types.FunctionMetric {
	var allFunctions []types.FunctionMetric

	for _, pkg := range pkgs {
		complexityMap := buildComplexityMap(pkg)
		extractFunctionMetrics(pkg, complexityMap, &allFunctions)
	}

	return allFunctions
}

// posKey represents a file and line number for complexity lookup.
type posKey struct {
	file string
	line int
}

// buildComplexityMap computes complexity for all functions in a package.
func buildComplexityMap(pkg *parser.ParsedPackage) map[posKey]int {
	var stats gocyclo.Stats
	for _, f := range pkg.Syntax {
		stats = gocyclo.AnalyzeASTFile(f, pkg.Fset, stats)
	}

	complexityByPos := make(map[posKey]int)
	for _, s := range stats {
		complexityByPos[posKey{s.Pos.Filename, s.Pos.Line}] = s.Complexity
	}
	return complexityByPos
}

// extractFunctionMetrics walks the AST extracting function metrics.
func extractFunctionMetrics(pkg *parser.ParsedPackage, complexityMap map[posKey]int, allFunctions *[]types.FunctionMetric) {
	for _, f := range pkg.Syntax {
		ast.Inspect(f, func(n ast.Node) bool {
			fn, ok := n.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				return true
			}

			metric := buildFunctionMetric(pkg, fn, complexityMap)
			*allFunctions = append(*allFunctions, metric)
			return true
		})
	}
}

// buildFunctionMetric creates a FunctionMetric from a function declaration.
func buildFunctionMetric(pkg *parser.ParsedPackage, fn *ast.FuncDecl, complexityMap map[posKey]int) types.FunctionMetric {
	pos := pkg.Fset.Position(fn.Pos())
	end := pkg.Fset.Position(fn.End())
	lineCount := end.Line - pos.Line + 1

	name := fn.Name.Name
	if fn.Recv != nil && len(fn.Recv.List) > 0 {
		// Method: prepend receiver type
		name = fmt.Sprintf("%s.%s", receiverTypeName(fn.Recv.List[0].Type), fn.Name.Name)
	}

	complexity := complexityMap[posKey{pos.Filename, pos.Line}]
	if complexity == 0 {
		complexity = 1 // minimum complexity
	}

	return types.FunctionMetric{
		Package:    pkg.PkgPath,
		Name:       name,
		File:       pos.Filename,
		Line:       pos.Line,
		Complexity: complexity,
		LineCount:  lineCount,
	}
}

// receiverTypeName extracts the type name from a receiver expression.
func receiverTypeName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.StarExpr:
		return receiverTypeName(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.IndexExpr:
		return receiverTypeName(t.X)
	default:
		return "?"
	}
}

// computeMetricSummary is a generic helper that computes avg/max over a slice of items.
// getVal extracts the numeric value; getEntity extracts the label for the max item.
func computeMetricSummary[T any](items []T, getVal func(T) int, getEntity func(T) string) types.MetricSummary {
	if len(items) == 0 {
		return types.MetricSummary{}
	}
	sum, maxVal := 0, 0
	maxEntity := ""
	for _, item := range items {
		v := getVal(item)
		sum += v
		if v > maxVal {
			maxVal = v
			maxEntity = getEntity(item)
		}
	}
	return types.MetricSummary{
		Avg:       float64(sum) / float64(len(items)),
		Max:       maxVal,
		MaxEntity: maxEntity,
	}
}

// computeComplexitySummary calculates avg and max cyclomatic complexity.
func computeComplexitySummary(functions []types.FunctionMetric) types.MetricSummary {
	return computeMetricSummary(functions,
		func(f types.FunctionMetric) int { return f.Complexity },
		func(f types.FunctionMetric) string { return f.Name },
	)
}

// computeFunctionLengthSummary calculates avg and max function length.
func computeFunctionLengthSummary(functions []types.FunctionMetric) types.MetricSummary {
	return computeMetricSummary(functions,
		func(f types.FunctionMetric) int { return f.LineCount },
		func(f types.FunctionMetric) string { return f.Name },
	)
}

// fileEntry is a flat record of a single source file's line count and name,
// used to feed analyzeFileSizes into the generic computeMetricSummary helper.
type fileEntry struct {
	lines int
	name  string
}

// analyzeFileSizes measures lines per file across all source packages.
// Returns the metric summary and the individual file LOC counts.
func analyzeFileSizes(pkgs []*parser.ParsedPackage) (types.MetricSummary, []int) {
	var entries []fileEntry
	for _, pkg := range pkgs {
		for _, f := range pkg.Syntax {
			entries = append(entries, fileEntry{
				lines: pkg.Fset.Position(f.End()).Line,
				name:  pkg.Fset.Position(f.Pos()).Filename,
			})
		}
	}
	locs := make([]int, len(entries))
	for i, e := range entries {
		locs[i] = e.lines
	}
	return computeMetricSummary(entries,
		func(e fileEntry) int { return e.lines },
		func(e fileEntry) string { return e.name },
	), locs
}

// detectModulePath extracts the module path from go.mod in the package directory,
// or infers it from the first package's import path.
func detectModulePath(pkgs []*parser.ParsedPackage) string {
	if len(pkgs) == 0 {
		return ""
	}

	// Try to find go.mod by walking up from the first source file
	if goFile := shared.FirstGoFile(pkgs); goFile != "" {
		dir := filepath.Dir(goFile)
		for {
			modFile := filepath.Join(dir, "go.mod")
			data, err := os.ReadFile(modFile)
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
		if len(parts) >= modulePathMinParts {
			return strings.Join(parts[:modulePathMinParts], "/")
		}
		return path
	}
	return ""
}

// analyzeDuplication detects duplicate code blocks using AST statement-sequence hashing.
//
// Algorithm approach:
// - Sliding window over statement sequences within each block
// - Structural hashing ignores identifiers, except behind a dot, and compares everything else at any depth
// - Groups sequences by hash to find matches across the codebase
//
// Thresholds:
// - dupMinStatements=3: Reduces false positives from trivial assignments/returns
// - dupMinLines=6: Focuses on substantial duplicated logic worth refactoring
//
// Returns the longest duplicate blocks and how many of all lines are duplicated.
func analyzeDuplication(pkgs []*parser.ParsedPackage) ([]types.DuplicateBlock, shared.Average) {
	sequences, totalLines := collectStatementSequences(pkgs)
	return findDuplicates(sequences, totalLines, dupMaxBlocks)
}

// collectStatementSequences extracts all hashed statement windows from packages.
func collectStatementSequences(pkgs []*parser.ParsedPackage) ([]dupSeq, int) {
	var sequences []dupSeq
	totalLines := 0

	for _, pkg := range pkgs {
		for _, f := range pkg.Syntax {
			totalLines += pkg.Fset.Position(f.End()).Line
			hashes := hashFileStatements(f)
			ast.Inspect(f, func(n ast.Node) bool {
				if block, ok := n.(*ast.BlockStmt); ok {
					sequences = appendWindows(sequences, goStatements(pkg.Fset, block.List, hashes))
				}
				return true
			})
		}
	}
	return sequences, totalLines
}

// goStatements returns the statements of a block as the duplicate search needs them.
func goStatements(fset *token.FileSet, stmts []ast.Stmt, hashes map[ast.Stmt]uint64) []dupStmt {
	result := make([]dupStmt, len(stmts))
	for i, stmt := range stmts {
		start := fset.Position(stmt.Pos())
		result[i] = dupStmt{
			hash:      hashes[stmt],
			file:      start.Filename,
			startLine: start.Line,
			endLine:   fset.Position(stmt.End()).Line,
		}
	}
	return result
}
