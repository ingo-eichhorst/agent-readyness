// Package analyzer provides code analysis implementations for the ARS pipeline.
package c6

import (
	"bufio"
	"bytes"
	"encoding/xml"
	"fmt"
	"go/ast"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/ingo-eichhorst/agent-readyness/internal/analyzer/shared"
	"github.com/ingo-eichhorst/agent-readyness/internal/parser"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
	"golang.org/x/tools/cover"
)

// countLOCByTestFunc counts test LOC and source LOC using the given test file predicate.
func countLOCByTestFunc(files []*parser.ParsedTreeSitterFile, isTestFile func(string) bool) (testLOC, srcLOC int) {
	for _, f := range files {
		lines := bytes.Count(f.Content, []byte("\n")) + 1
		if isTestFile(f.RelPath) {
			testLOC += lines
		} else {
			srcLOC += lines
		}
	}
	return
}

// countIsolated counts the test functions in files without external dependencies.
func countIsolated(testFuncs []types.TestFunctionMetric, testFileHasExtDep map[string]bool) shared.Average {
	isolated := shared.Average{Count: len(testFuncs)}
	for _, tf := range testFuncs {
		if !testFileHasExtDep[tf.File] {
			isolated.Sum++
		}
	}
	return isolated
}

// updateAssertionDensity recomputes assertion density from all test functions in metrics.
func updateAssertionDensity(metrics *types.C6Metrics) {
	if len(metrics.TestFunctions) == 0 {
		return
	}

	totalAssertions := 0
	maxAssertions := 0
	maxEntity := ""

	for _, tf := range metrics.TestFunctions {
		totalAssertions += tf.AssertionCount
		if tf.AssertionCount > maxAssertions {
			maxAssertions = tf.AssertionCount
			maxEntity = tf.Name
		}
	}

	metrics.AssertionDensity = types.MetricSummary{
		Avg:       float64(totalAssertions) / float64(len(metrics.TestFunctions)),
		Max:       maxAssertions,
		MaxEntity: maxEntity,
	}
}

// Constants for C6 metrics computation.
const (
	toPercentC6        = 100.0
	lcovDAPrefix       = "DA:"
	lcovDASkipChars    = 3
	lcovFieldCount     = 2
	coberturaToPercent = 100.0
)

// C6Analyzer implements the pipeline.Analyzer interface for C6: Testing Infrastructure.
// It measures test detection, test-to-code ratio, coverage parsing,
// test isolation, and assertion density.
// It also implements GoAwareAnalyzer for Go-specific analysis via SetGoPackages.
type C6Analyzer struct {
	pkgs     []*parser.ParsedPackage
	tsParser *parser.TreeSitterParser
}

// NewC6Analyzer creates a C6Analyzer with Tree-sitter parser for multi-language analysis.
func NewC6Analyzer(tsParser *parser.TreeSitterParser) *C6Analyzer {
	return &C6Analyzer{tsParser: tsParser}
}

// Name returns the analyzer display name.
func (a *C6Analyzer) Name() string {
	return "C6: Testing"
}

// SetGoPackages stores Go-specific parsed packages for use during Analyze.
func (a *C6Analyzer) SetGoPackages(pkgs []*parser.ParsedPackage) {
	a.pkgs = pkgs
}

// Analyze runs all 5 C6 sub-metrics over the parsed packages.
func (a *C6Analyzer) Analyze(targets []*types.AnalysisTarget) (*types.AnalysisResult, error) {
	metrics := &types.C6Metrics{}
	totals := &testTotals{}

	if a.pkgs != nil {
		goMetrics, err := a.analyzeGoC6(totals)
		if err != nil {
			return nil, err
		}
		metrics = goMetrics
	}

	for _, target := range targets {
		a.analyzeTarget(target, metrics, totals)
	}

	metrics.TestToCodeRatio = totals.linesPerLine.Value()
	metrics.TestIsolation = totals.isolated.Percent()
	// A project with one language keeps the 0 that it always had if there is nothing to measure.
	if shared.SeveralLanguages(a.pkgs, targets) {
		metrics.Unavailable = totals.notMeasured()
	}

	if metrics.CoverageSource == "" {
		metrics.CoveragePercent = -1
		metrics.CoverageSource = "none"
	}

	return &types.AnalysisResult{
		Name:     "C6: Testing",
		Category: "C6",
		Metrics:  map[string]types.CategoryMetrics{"c6": metrics},
	}, nil
}

// testTotals adds up what the ratio and the isolation are computed from, over all languages.
type testTotals struct {
	linesPerLine shared.Average // lines of tests per line of source code
	isolated     shared.Average // isolated test functions among all
}

// notMeasured returns the names of the metrics that no language measures.
func (t *testTotals) notMeasured() map[string]bool {
	names := make(map[string]bool)
	if t.linesPerLine.Count == 0 {
		names["test_to_code_ratio"] = true
	}
	if t.isolated.Count == 0 {
		names["test_isolation"] = true
	}
	return names
}

// langTestResult holds intermediate test analysis results for a single language target.
type langTestResult struct {
	testFuncs     []types.TestFunctionMetric
	testFileCount int
	srcFileCount  int
}

// analyzeTarget dispatches a single analysis target to the appropriate language handler.
func (a *C6Analyzer) analyzeTarget(target *types.AnalysisTarget, metrics *types.C6Metrics, totals *testTotals) {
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
		testFuncs, testFileCount, srcFileCount := pyDetectTests(parsed)
		testLOC, srcLOC := pyCountLOC(parsed)
		mergeTestResults(metrics, langTestResult{testFuncs, testFileCount, srcFileCount})
		totals.linesPerLine.Add(shared.Average{Sum: testLOC, Count: srcLOC})
		totals.isolated.Add(pyAnalyzeIsolation(parsed, testFuncs))

	case types.LangTypeScript:
		parsed, err := a.tsParser.ParseTargetFiles(target)
		if err != nil {
			return
		}
		defer parser.CloseAll(parsed)
		testFuncs, testFileCount, srcFileCount := tsDetectTests(parsed)
		testLOC, srcLOC := tsCountLOC(parsed)
		mergeTestResults(metrics, langTestResult{testFuncs, testFileCount, srcFileCount})
		totals.linesPerLine.Add(shared.Average{Sum: testLOC, Count: srcLOC})
		totals.isolated.Add(tsAnalyzeIsolation(parsed, testFuncs))
		metrics.TypeDefinitionTestFileCount += tsCountTypeDefinitionTests(parsed)
	}

	a.mergeCoverage(target, metrics)
	updateAssertionDensity(metrics)
}

// mergeTestResults adds a language target's tests to the combined metrics.
func mergeTestResults(metrics *types.C6Metrics, r langTestResult) {
	metrics.TestFileCount += r.testFileCount
	metrics.SourceFileCount += r.srcFileCount
	metrics.TestFunctions = append(metrics.TestFunctions, r.testFuncs...)
}

// mergeCoverage attempts to parse coverage files for a target and merge into metrics.
func (a *C6Analyzer) mergeCoverage(target *types.AnalysisTarget, metrics *types.C6Metrics) {
	if target.RootDir == "" || metrics.CoveragePercent > 0 {
		return
	}
	pct, src, err := a.parseCoverage(target.RootDir)
	if err == nil {
		metrics.CoveragePercent = pct
		metrics.CoverageSource = src
	}
}

// analyzeGoC6 runs Go-specific C6 analysis and adds the numbers of Go to the totals.
func (a *C6Analyzer) analyzeGoC6(totals *testTotals) (*types.C6Metrics, error) {
	pkgs := a.pkgs
	var srcPkgs, testPkgs []*parser.ParsedPackage
	for _, pkg := range pkgs {
		if pkg.ForTest != "" {
			testPkgs = append(testPkgs, pkg)
		} else {
			srcPkgs = append(srcPkgs, pkg)
		}
	}

	metrics := &types.C6Metrics{}
	testFiles := goTestFiles(testPkgs)

	metrics.TestFileCount = len(testFiles)
	metrics.SourceFileCount = countFiles(srcPkgs)
	totals.linesPerLine.Add(countTestLines(srcPkgs, testFiles))

	rootDir := deriveRootDir(pkgs)
	if rootDir != "" {
		pct, src, err := a.parseCoverage(rootDir)
		if err != nil {
			return nil, fmt.Errorf("coverage parsing: %w", err)
		}
		metrics.CoveragePercent = pct
		metrics.CoverageSource = src
	} else {
		metrics.CoveragePercent = -1
		metrics.CoverageSource = "none"
	}

	totals.isolated.Add(analyzeIsolation(testFiles))
	analyzeAssertions(testFiles, metrics)

	return metrics, nil
}

// goTestFile is the syntax tree of a _test.go file and the package it was loaded with.
type goTestFile struct {
	pkg    *parser.ParsedPackage
	syntax *ast.File
}

// endLine is the number of the last line with code.
func (f goTestFile) endLine() int {
	return f.pkg.Fset.Position(f.syntax.End()).Line
}

// goTestFiles returns the _test.go files of packages that were loaded for a test, each once.
// Such a package is more than its tests: if they are in the package that they test, it holds
// the source files of that package too.
func goTestFiles(testPkgs []*parser.ParsedPackage) []goTestFile {
	seen := make(map[string]bool)
	var files []goTestFile
	for _, pkg := range testPkgs {
		for _, syntax := range pkg.Syntax {
			name := pkg.Fset.File(syntax.FileStart).Name()
			if !strings.HasSuffix(name, "_test.go") || seen[name] {
				continue
			}
			seen[name] = true
			files = append(files, goTestFile{pkg, syntax})
		}
	}
	return files
}

// countFiles counts the total number of .go files across packages.
func countFiles(pkgs []*parser.ParsedPackage) int {
	count := 0
	for _, pkg := range pkgs {
		for _, f := range pkg.GoFiles {
			if strings.HasSuffix(f, ".go") {
				count++
			}
		}
	}
	return count
}

// countTestLines counts the lines of tests per line of source code.
func countTestLines(srcPkgs []*parser.ParsedPackage, testFiles []goTestFile) shared.Average {
	lines := shared.Average{Count: countLOC(srcPkgs)}
	for _, f := range testFiles {
		lines.Sum += f.endLine()
	}
	return lines
}

// countLOC counts total lines of code across packages using fset positions.
func countLOC(pkgs []*parser.ParsedPackage) int {
	total := 0
	for _, pkg := range pkgs {
		for _, f := range pkg.Syntax {
			if pkg.Fset != nil {
				endPos := pkg.Fset.Position(f.End())
				total += endPos.Line
			}
		}
	}
	return total
}

// deriveRootDir derives the project root directory from the first package's files.
func deriveRootDir(pkgs []*parser.ParsedPackage) string {
	for _, pkg := range pkgs {
		if len(pkg.GoFiles) > 0 {
			// Walk up from the file to find go.mod
			dir := filepath.Dir(pkg.GoFiles[0])
			for dir != "/" && dir != "." {
				if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
					return dir
				}
				dir = filepath.Dir(dir)
			}
			// Fallback: return the first file's directory
			return filepath.Dir(pkg.GoFiles[0])
		}
	}
	return ""
}

// parseCoverage tries to parse coverage files in the given directory.
// Search order: cover.out (Go native), lcov.info/coverage.lcov (LCOV), cobertura.xml/coverage.xml (Cobertura).
// Returns coverage percentage, source identifier, and any error.
func (a *C6Analyzer) parseCoverage(dir string) (float64, string, error) {
	// Try Go cover profile
	for _, name := range []string{"cover.out"} {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			pct, err := parseGoCoverage(path)
			if err != nil {
				return -1, "none", fmt.Errorf("go coverage: %w", err)
			}
			return pct, "go-cover", nil
		}
	}

	// Try LCOV
	for _, name := range []string{"lcov.info", "coverage.lcov"} {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			pct, err := parseLCOV(path)
			if err != nil {
				return -1, "none", fmt.Errorf("lcov: %w", err)
			}
			return pct, "lcov", nil
		}
	}

	// Try Cobertura
	for _, name := range []string{"cobertura.xml", "coverage.xml"} {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			pct, err := parseCobertura(path)
			if err != nil {
				return -1, "none", fmt.Errorf("cobertura: %w", err)
			}
			return pct, "cobertura", nil
		}
	}

	return -1, "none", nil
}

// parseGoCoverage parses a Go coverage profile using x/tools/cover.
func parseGoCoverage(path string) (float64, error) {
	profiles, err := cover.ParseProfiles(path)
	if err != nil {
		return 0, err
	}

	var totalStatements, coveredStatements int
	for _, p := range profiles {
		for _, block := range p.Blocks {
			totalStatements += block.NumStmt
			if block.Count > 0 {
				coveredStatements += block.NumStmt
			}
		}
	}

	if totalStatements == 0 {
		return 0, nil
	}
	return float64(coveredStatements) / float64(totalStatements) * toPercentC6, nil
}

// parseLCOV parses an LCOV format coverage file.
func parseLCOV(path string) (float64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	var totalLines, hitLines int
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, lcovDAPrefix) {
			parts := strings.SplitN(line[lcovDASkipChars:], ",", lcovFieldCount)
			if len(parts) == lcovFieldCount {
				totalLines++
				if parts[1] != "0" {
					hitLines++
				}
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return 0, err
	}

	if totalLines == 0 {
		return 0, nil
	}
	return float64(hitLines) / float64(totalLines) * toPercentC6, nil
}

// coberturaXML represents the top-level coverage element in a Cobertura report.
type coberturaXML struct {
	XMLName  xml.Name `xml:"coverage"`
	LineRate float64  `xml:"line-rate,attr"`
}

// parseCobertura parses a Cobertura XML coverage file.
func parseCobertura(path string) (float64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}

	var report coberturaXML
	if err := xml.Unmarshal(data, &report); err != nil {
		return 0, err
	}

	// A rate that was divided by 0 lines is "NaN" or "Infinity" in the file. Without lines
	// the coverage is 0, as in the other formats.
	percent := report.LineRate * coberturaToPercent
	if math.IsNaN(percent) || math.IsInf(percent, 0) {
		return 0, nil
	}
	return percent, nil
}

// externalDepPackages are packages that indicate a test has external dependencies.
var externalDepPackages = map[string]bool{
	"net/http":     true,
	"net":          true,
	"database/sql": true,
	"os/exec":      true,
	"net/rpc":      true,
	"net/smtp":     true,
}

// analyzeIsolation checks the files of tests for external dependency imports.
// Returns how many of the test functions are isolated.
func analyzeIsolation(testFiles []goTestFile) shared.Average {
	var tests shared.Average

	for _, f := range testFiles {
		imports := make(map[string]bool)
		for _, imp := range f.syntax.Imports {
			imports[strings.Trim(imp.Path.Value, `"`)] = true
		}
		isolated := !hasExternalDep(imports)

		for _, decl := range f.syntax.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !isTestFunction(fn) {
				continue
			}
			tests.Count++
			if isolated {
				tests.Sum++
			}
		}
	}
	return tests
}

// isTestFunction checks if a function declaration is a test function.
// Test functions start with "Test" and have a single *testing.T parameter.
func isTestFunction(fn *ast.FuncDecl) bool {
	if !strings.HasPrefix(fn.Name.Name, "Test") {
		return false
	}
	// Check for *testing.T parameter
	if fn.Type.Params == nil || len(fn.Type.Params.List) != 1 {
		return false
	}
	param := fn.Type.Params.List[0]
	starExpr, ok := param.Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	selExpr, ok := starExpr.X.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	ident, ok := selExpr.X.(*ast.Ident)
	if !ok {
		return false
	}
	return ident.Name == "testing" && selExpr.Sel.Name == "T"
}

// hasExternalDep checks if any import is in the external dependency list.
func hasExternalDep(imports map[string]bool) bool {
	for imp := range imports {
		if externalDepPackages[imp] {
			return true
		}
		// Also flag common third-party HTTP/DB packages
		if strings.Contains(imp, "github.com") && (strings.Contains(imp, "http") || strings.Contains(imp, "sql") || strings.Contains(imp, "redis") || strings.Contains(imp, "mongo")) {
			return true
		}
	}
	return false
}

// Standard testing assertion methods
var stdAssertionMethods = map[string]bool{
	"Error":   true,
	"Errorf":  true,
	"Fatal":   true,
	"Fatalf":  true,
	"Fail":    true,
	"FailNow": true,
}

// Testify-style assertion methods
var testifyAssertionMethods = map[string]bool{
	"Equal":    true,
	"NotEqual": true,
	"True":     true,
	"False":    true,
	"Nil":      true,
	"NotNil":   true,
	"Contains": true,
	"NoError":  true,
	"Len":      true,
	"Empty":    true,
	"Greater":  true,
	"Less":     true,
	"ErrorIs":  true,
	"ErrorAs":  true,
}

// analyzeAssertions counts assertions per test function and populates metrics.
func analyzeAssertions(testFiles []goTestFile, metrics *types.C6Metrics) {
	var totalAssertions int
	maxAssertions := 0
	maxEntity := ""

	for _, f := range testFiles {
		fset := f.pkg.Fset
		for _, decl := range f.syntax.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !isTestFunction(fn) {
				continue
			}

			count := countAssertions(fn)
			totalAssertions += count

			metrics.TestFunctions = append(metrics.TestFunctions, types.TestFunctionMetric{
				Package:        f.pkg.PkgPath,
				Name:           fn.Name.Name,
				File:           fset.Position(f.syntax.Pos()).Filename,
				Line:           fset.Position(fn.Pos()).Line,
				AssertionCount: count,
			})

			if count > maxAssertions {
				maxAssertions = count
				maxEntity = fn.Name.Name
			}
		}
	}

	numFuncs := len(metrics.TestFunctions)
	if numFuncs > 0 {
		metrics.AssertionDensity = types.MetricSummary{
			Avg:       float64(totalAssertions) / float64(numFuncs),
			Max:       maxAssertions,
			MaxEntity: maxEntity,
		}
	}
}

// countAssertions counts assertion method calls within a test function body.
func countAssertions(fn *ast.FuncDecl) int {
	if fn.Body == nil {
		return 0
	}

	count := 0
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}

		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}

		methodName := sel.Sel.Name

		// Check standard testing methods (t.Error, t.Fatal, etc.)
		if stdAssertionMethods[methodName] {
			count++
			return true
		}

		// Check testify-style assertion methods (assert.Equal, require.NoError, etc.)
		if testifyAssertionMethods[methodName] {
			count++
			return true
		}

		return true
	})

	return count
}
