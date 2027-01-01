package pipeline

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/ingo-eichhorst/agent-readyness/internal/agent"
	"github.com/ingo-eichhorst/agent-readyness/internal/analyzer"
	"github.com/ingo-eichhorst/agent-readyness/internal/discovery"
	"github.com/ingo-eichhorst/agent-readyness/internal/metadata"
	"github.com/ingo-eichhorst/agent-readyness/internal/mmi"
	"github.com/ingo-eichhorst/agent-readyness/internal/output"
	"github.com/ingo-eichhorst/agent-readyness/internal/parser"
	"github.com/ingo-eichhorst/agent-readyness/internal/recommend"
	"github.com/ingo-eichhorst/agent-readyness/internal/scoring"
	"github.com/ingo-eichhorst/agent-readyness/internal/termtext"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// Pipeline configuration constants.
const (
	evaluatorTimeout = 60 * time.Second // Timeout for CLI-based evaluator
	bytesPerKB       = 1024             // Bytes per kilobyte for file size display
)

// pipeline orchestrates the scan workflow: discover -> parse -> analyze -> score -> output.
type pipeline struct {
	verbose      bool
	writer       io.Writer
	statusWriter io.Writer // warnings and notices; kept off writer when that carries JSON
	parser       parseProvider
	analyzers    []analyzerIface
	c7Analyzer   *analyzer.C7Analyzer // separate for debug features
	scorer       *scoring.Scorer
	results      []*types.AnalysisResult
	scored       *types.ScoredResult
	threshold    float64
	jsonOutput   bool
	onProgress   progressFunc
	evaluator    *agent.Evaluator    // CLI-based evaluator for LLM analysis
	cliStatus    agent.CLIStatus     // cached CLI availability status
	htmlOutput   string              // optional path for HTML report output
	baselinePath string              // optional path to previous JSON for trend comparison
	badgeOutput  bool                // generate shields.io badge markdown
	debugC7      bool                // C7 debug mode enabled
	debugWriter  io.Writer           // io.Discard (normal) or os.Stderr (debug)
	debugDir     string              // directory for C7 response persistence and replay
	langs        []types.Language    // detected project languages
	repoMeta     *types.RepoMetadata // collected repository metadata
	mmiReport    *types.MMIReport    // architecture score, separate from scored
	model        *mmi.Model          // intended architecture; nil if .arsrc.yml has none
	goUnread     bool                // the Go packages could not be loaded
}

// New creates a Pipeline with GoPackagesParser, all analyzers, and a scorer.
// If cfg is nil, DefaultConfig is used. If onProgress is nil, a no-op is used.
// The pipeline auto-creates a Tree-sitter parser for Python/TypeScript analysis.
// CLI availability is detected at startup; if available, LLM features are auto-enabled.
func New(w io.Writer, verbose bool, cfg *scoring.ScoringConfig, threshold float64, jsonOutput bool, onProgress progressFunc) *pipeline {
	if cfg == nil {
		cfg = scoring.DefaultConfig()
	}
	if onProgress == nil {
		onProgress = func(string, string) {}
	}

	// Create Tree-sitter parser for Python/TypeScript.
	// If CGO is not enabled or Tree-sitter fails, we continue without it.
	var tsParser *parser.TreeSitterParser
	var tsParserErr error
	tsParser, tsParserErr = parser.NewTreeSitterParser()
	if tsParserErr != nil {
		// Tree-sitter not available; Python/TypeScript analysis will be skipped
		tsParser = nil
	}

	c2Analyzer := analyzer.NewC2Analyzer(tsParser)
	c4Analyzer := analyzer.NewC4Analyzer(tsParser)
	c7Analyzer := analyzer.NewC7Analyzer()

	// Detect CLI availability and auto-enable LLM features
	cliStatus := agent.GetCLIStatus()
	var evaluator *agent.Evaluator
	if cliStatus.Available {
		evaluator = agent.NewEvaluator(evaluatorTimeout)
		c4Analyzer.SetEvaluator(evaluator)
		c7Analyzer.SetEvaluator(evaluator) // Auto-enable C7 when CLI available
	}

	statusWriter := w
	if jsonOutput {
		statusWriter = os.Stderr
	}

	return &pipeline{
		verbose:      verbose,
		writer:       w,
		statusWriter: statusWriter,
		threshold:    threshold,
		jsonOutput:   jsonOutput,
		onProgress:   onProgress,
		debugWriter:  io.Discard,
		parser:       &parser.GoPackagesParser{},
		analyzers: []analyzerIface{
			analyzer.NewC1Analyzer(tsParser),
			c2Analyzer,
			analyzer.NewC3Analyzer(tsParser),
			c4Analyzer,
			analyzer.NewC5Analyzer(), // No tsParser needed - git-based analysis
			analyzer.NewC6Analyzer(tsParser),
			c7Analyzer, // C7 runs but returns Available:false if LLM disabled
		},
		c7Analyzer: c7Analyzer,
		scorer:     &scoring.Scorer{Config: cfg},
		evaluator:  evaluator,
		cliStatus:  cliStatus,
	}
}

// DisableLLM disables LLM features even when CLI is available.
// This is called when --no-llm flag is set.
func (p *pipeline) DisableLLM() {
	p.evaluator = nil
	// Find and disable C4 analyzer's LLM evaluation
	for _, a := range p.analyzers {
		if c4, ok := a.(*analyzer.C4Analyzer); ok {
			c4.SetEvaluator(nil)
		}
	}
	// Also disable C7
	if p.c7Analyzer != nil {
		p.c7Analyzer.SetEvaluator(nil)
	}
}

// SetReferenceDate makes C5 measure staleness up to date instead of today.
// The benchmark uses it to keep the scores of pinned commits stable.
func (p *pipeline) SetReferenceDate(date time.Time) {
	for _, a := range p.analyzers {
		if c5, ok := a.(*analyzer.C5Analyzer); ok {
			c5.SetReferenceDate(date)
		}
	}
}

// SetGitLimit replaces the limits of C5 for git. The benchmark and the tests use it, so
// that a busy machine does not change the result.
func (p *pipeline) SetGitLimit(limit time.Duration) {
	for _, a := range p.analyzers {
		if c5, ok := a.(*analyzer.C5Analyzer); ok {
			c5.SetGitLimit(limit)
		}
	}
}

// SetStatusWriter sets where warnings and notices go. By default they share the
// report's writer, except with JSON output, where they go to stderr.
func (p *pipeline) SetStatusWriter(w io.Writer) {
	p.statusWriter = w
}

// GetCLIStatus returns the cached CLI availability status.
func (p *pipeline) GetCLIStatus() agent.CLIStatus {
	return p.cliStatus
}

// SetHTMLOutput configures HTML report generation.
// If htmlPath is non-empty, an HTML report will be generated at that path.
// If baselinePath is non-empty, the report will include trend comparison.
func (p *pipeline) SetHTMLOutput(htmlPath, baselinePath string) {
	p.htmlOutput = htmlPath
	p.baselinePath = baselinePath
}

// SetArchitecture hands over the intended architecture that the MMI compares the code
// with. A nil model means that there is none.
func (p *pipeline) SetArchitecture(model *mmi.Model) {
	p.model = model
}

// SetBadgeOutput enables shields.io badge markdown generation in output.
func (p *pipeline) SetBadgeOutput(enabled bool) {
	p.badgeOutput = enabled
}

// SetC7Debug enables C7 debug mode. Debug output goes to stderr via debugWriter.
// This also enables C7 evaluation if not already enabled.
func (p *pipeline) SetC7Debug(enabled bool) {
	p.debugC7 = enabled
	if enabled {
		p.debugWriter = os.Stderr
	}
	if p.c7Analyzer != nil {
		p.c7Analyzer.SetDebug(enabled, p.debugWriter)
	}
}

// SetDebugDir configures the directory for C7 response persistence and replay.
func (p *pipeline) SetDebugDir(dir string) {
	p.debugDir = dir
	if p.c7Analyzer != nil {
		p.c7Analyzer.SetDebugDir(dir)
	}
}

// Run executes the full pipeline on the given directory.
func (p *pipeline) Run(dir string) error {
	result, targets, pkgs, err := p.discoverAndParse(dir)
	if err != nil {
		return err
	}
	if err := p.checkArchitecture(result, targets); err != nil {
		return err
	}

	p.onProgress("metadata", "Collecting repository metadata...")
	p.repoMeta = metadata.Collect(dir, result)

	p.injectGoPackages(pkgs)
	p.runAnalyzers(targets)
	if p.mmiReport, err = p.measureMMI(dir); err != nil {
		return err
	}
	recs := p.scoreAndRecommend(dir)

	if err := p.renderOutput(result, recs); err != nil {
		return err
	}

	if p.htmlOutput != "" && p.scored != nil {
		if err := p.generateHTMLReport(recs); err != nil {
			return fmt.Errorf("generate HTML report: %s", termtext.Name(err.Error()))
		}
	}

	if p.threshold > 0 && p.scored != nil && p.scored.Composite < p.threshold {
		return &types.ExitError{
			Code:    2,
			Message: fmt.Sprintf("Score %.1f is below threshold %.1f", p.scored.Composite, p.threshold),
		}
	}

	return nil
}

func (p *pipeline) discoverAndParse(dir string) (*types.ScanResult, []*types.AnalysisTarget, []*parser.ParsedPackage, error) {
	p.onProgress("discover", "Scanning files...")
	walker := discovery.NewWalker()
	result, err := walker.Discover(dir)
	if err != nil {
		return nil, nil, nil, err
	}

	langs := discovery.DetectProjectLanguages(dir)
	p.langs = langs
	if len(langs) == 0 {
		return nil, nil, nil, fmt.Errorf("no recognized source files found in %s\nSupported languages: Go, Python, TypeScript", termtext.Name(dir))
	}

	hasGo := false
	for _, l := range langs {
		if l == types.LangGo {
			hasGo = true
			break
		}
	}

	var pkgs []*parser.ParsedPackage
	if hasGo {
		p.onProgress("parse", "Parsing Go packages...")
		pkgs, err = p.parser.Parse(dir)
		p.goUnread = err != nil
		if err != nil {
			fmt.Fprintf(p.statusWriter, "Warning: Go parsing error: %s\n", termtext.Message(err.Error()))
		}
	}

	var targets []*types.AnalysisTarget
	if len(pkgs) > 0 {
		targets = append(targets, buildGoTargets(dir, pkgs)...)
	}
	targets = append(targets, buildNonGoTargets(dir, result)...)

	if len(targets) == 0 {
		return nil, nil, nil, fmt.Errorf("no analyzable source files found in %s", termtext.Name(dir))
	}

	return result, targets, pkgs, nil
}

func (p *pipeline) injectGoPackages(pkgs []*parser.ParsedPackage) {
	if len(pkgs) == 0 {
		return
	}
	for _, a := range p.analyzers {
		if ga, ok := a.(goAwareAnalyzer); ok {
			ga.SetGoPackages(pkgs)
		}
	}
}

func (p *pipeline) runAnalyzers(targets []*types.AnalysisTarget) {
	p.onProgress("analyze", "Analyzing code...")
	p.results = nil
	// Each analyzer has its own place, so that neither the results nor the warnings
	// depend on which analyzer is done first.
	results := make([]*types.AnalysisResult, len(p.analyzers))
	errs := make([]error, len(p.analyzers))
	g := new(errgroup.Group)
	for i, a := range p.analyzers {
		g.Go(func() error {
			results[i], errs[i] = a.Analyze(targets)
			return nil
		})
	}
	_ = g.Wait()

	var analysisResults []*types.AnalysisResult
	for i, a := range p.analyzers {
		if errs[i] != nil {
			fmt.Fprintf(p.statusWriter, "Warning: %s analyzer error: %s\n", a.Name(), termtext.Message(errs[i].Error()))
			continue
		}
		for _, warning := range results[i].Warnings {
			fmt.Fprintf(p.statusWriter, "Warning: %s: %s\n", a.Name(), termtext.Message(warning))
		}
		analysisResults = append(analysisResults, results[i])
	}

	sort.SliceStable(analysisResults, func(i, j int) bool {
		return analysisResults[i].Category < analysisResults[j].Category
	})
	p.results = analysisResults
}

// checkArchitecture compares the model with the source files. It runs before the analyzers,
// because C4 and C7 can take minutes. Files that discovery found count too: the go command
// leaves out those for other platforms and in nested modules. If the Go packages could not
// be loaded, there is nothing to measure and so nothing to check.
func (p *pipeline) checkArchitecture(found *types.ScanResult, targets []*types.AnalysisTarget) error {
	if p.goUnread {
		return nil
	}
	var files []string
	for _, file := range found.Files {
		if file.Class == types.ClassSource {
			files = append(files, filepath.ToSlash(file.RelPath))
		}
	}
	for _, target := range targets {
		for _, file := range target.Files {
			if file.Class == types.ClassSource {
				files = append(files, filepath.ToSlash(file.RelPath))
			}
		}
	}
	return p.model.Check(files)
}

// measureMMI rates the architecture. If the Go packages could not be loaded, every
// measured criterion is missing: the other languages must not pass for the whole code.
func (p *pipeline) measureMMI(dir string) (*types.MMIReport, error) {
	if p.goUnread {
		return mmi.Analyze(dir, nil, p.model)
	}
	return mmi.Analyze(dir, p.results, p.model)
}

// shownMMI returns the MMI for the terminal and the HTML report, or nil if it is not shown.
// Without a model it is a wide range that says little, so only --verbose shows it then. The
// JSON output always has it.
func (p *pipeline) shownMMI() *types.MMIReport {
	if p.model == nil && !p.verbose {
		return nil
	}
	return p.mmiReport
}

func (p *pipeline) scoreAndRecommend(dir string) []recommend.Recommendation {
	p.onProgress("score", "Computing scores...")
	scored, err := p.scorer.Score(p.results)
	if err != nil {
		fmt.Fprintf(p.statusWriter, "Warning: scoring error: %v\n", err)
	} else {
		scored.ProjectName = filepath.Base(dir)
		p.scored = scored
	}

	var recs []recommend.Recommendation
	if p.scored != nil {
		recs = recommend.Generate(p.scored, p.scorer.Config)
	}

	if p.debugC7 && p.results != nil {
		output.RenderC7Debug(p.debugWriter, p.results)
	}

	return recs
}

func (p *pipeline) renderOutput(result *types.ScanResult, recs []recommend.Recommendation) error {
	p.onProgress("render", "Generating output...")
	if p.jsonOutput {
		if p.scored != nil {
			report := output.BuildJSONReport(p.scored, recs, p.verbose, p.badgeOutput, p.repoMeta, p.mmiReport)
			if err := output.RenderJSON(p.writer, report); err != nil {
				return fmt.Errorf("render JSON: %w", err)
			}
		}
		return nil
	}

	output.RenderSummary(p.writer, result, p.results, p.verbose)
	if p.repoMeta != nil {
		output.RenderRepoMetadata(p.writer, p.repoMeta)
	}
	if p.scored != nil {
		output.RenderScores(p.writer, p.scored, p.verbose)
	}
	output.RenderMMI(p.writer, p.shownMMI(), p.verbose)
	if len(recs) > 0 {
		output.RenderRecommendations(p.writer, recs)
	}
	if p.badgeOutput && p.scored != nil {
		output.RenderBadge(p.writer, p.scored)
	}
	return nil
}

// generateHTMLReport creates an HTML report file at the configured path.
func (p *pipeline) generateHTMLReport(recs []recommend.Recommendation) error {
	// Load baseline if provided
	var baseline *types.ScoredResult
	if p.baselinePath != "" {
		var err error
		baseline, err = loadBaseline(p.baselinePath)
		if err != nil {
			// Warn but continue without baseline
			fmt.Fprintf(p.statusWriter, "Warning: could not load baseline: %s\n", termtext.Message(err.Error()))
		}
	}

	// Create HTML generator
	gen, err := output.NewHTMLGenerator()
	if err != nil {
		return fmt.Errorf("create HTML generator: %w", err)
	}

	// Create output file
	f, err := os.Create(p.htmlOutput)
	if err != nil {
		return fmt.Errorf("create output file: %w", err)
	}
	defer f.Close()

	// Build trace data for modal rendering
	langStrings := make([]string, len(p.langs))
	for i, l := range p.langs {
		langStrings[i] = string(l)
	}
	traceData := output.NewTraceData(p.scorer.Config, p.results, langStrings)

	gen.SetMMI(p.shownMMI())

	// Generate report
	if err := gen.GenerateReport(f, p.scored, recs, baseline, traceData); err != nil {
		return fmt.Errorf("generate report: %w", err)
	}

	// Report file size
	if err := f.Sync(); err == nil {
		if fi, err := f.Stat(); err == nil {
			sizeKB := fi.Size() / bytesPerKB
			fmt.Fprintf(p.statusWriter, "HTML report: %s (%d KB)\n", termtext.Name(p.htmlOutput), sizeKB)
		}
	}

	return nil
}

// loadBaseline reads a previous JSON output file for trend comparison.
func loadBaseline(path string) (*types.ScoredResult, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	// Parse the JSON report format and convert to ScoredResult
	result, err := output.ParseJSONBaseline(data)
	if err != nil {
		return nil, fmt.Errorf("parse JSON: %w", err)
	}

	return result, nil
}

// buildGoTargets creates an []*types.AnalysisTarget from parsed Go packages.
// This bridges the Go-specific parser output to the language-agnostic interface.
func buildGoTargets(rootDir string, pkgs []*parser.ParsedPackage) []*types.AnalysisTarget {
	seen := make(map[string]bool)
	var files []types.SourceFile

	for _, pkg := range pkgs {
		isTest := pkg.ForTest != ""
		for _, goFile := range pkg.GoFiles {
			if seen[goFile] {
				continue
			}
			seen[goFile] = true

			relPath := goFile
			if rel, err := filepath.Rel(rootDir, goFile); err == nil {
				relPath = rel
			}

			class := types.ClassSource
			if isTest {
				class = types.ClassTest
			}

			sf := types.SourceFile{
				Path:     goFile,
				RelPath:  relPath,
				Language: types.LangGo,
				Class:    class,
			}

			// Read file content and count lines (needed for C7 sample selection)
			content, err := os.ReadFile(goFile)
			if err == nil {
				sf.Content = content
				sf.Lines = countFileLines(content)
			}

			files = append(files, sf)
		}
	}

	if len(files) == 0 {
		return nil
	}

	return []*types.AnalysisTarget{
		{
			Language: types.LangGo,
			RootDir:  rootDir,
			Files:    files,
		},
	}
}

// buildNonGoTargets creates AnalysisTargets for Python and TypeScript from discovered files.
func buildNonGoTargets(rootDir string, scanResult *types.ScanResult) []*types.AnalysisTarget {
	// Group files by language
	langFiles := make(map[types.Language][]types.SourceFile)

	for _, df := range scanResult.Files {
		if df.Language == types.LangGo {
			continue // Go targets built separately from go/packages
		}
		if df.Class == types.ClassExcluded || df.Class == types.ClassGenerated {
			continue
		}

		sf := types.SourceFile{
			Path:     df.Path,
			RelPath:  df.RelPath,
			Language: df.Language,
			Class:    df.Class,
		}

		// Read file content for Tree-sitter (needed during analysis)
		content, err := os.ReadFile(df.Path)
		if err == nil {
			sf.Content = content
			sf.Lines = countFileLines(content)
		}

		langFiles[df.Language] = append(langFiles[df.Language], sf)
	}

	var targets []*types.AnalysisTarget
	for lang, files := range langFiles {
		targets = append(targets, &types.AnalysisTarget{
			Language: lang,
			RootDir:  rootDir,
			Files:    files,
		})
	}

	// langFiles is a map, so its order changes from run to run. Analyzers merge
	// languages in the order given here, and some keep the first value they see.
	sort.Slice(targets, func(i, j int) bool {
		return targets[i].Language < targets[j].Language
	})

	return targets
}

// countFileLines counts the number of lines in content.
func countFileLines(content []byte) int {
	if len(content) == 0 {
		return 0
	}
	count := 1
	for _, b := range content {
		if b == '\n' {
			count++
		}
	}
	return count
}
