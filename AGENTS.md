# AGENTS.md

**AI Coding Agent Instructions for Agent Readiness Score (ARS)**

This file provides precise, executable instructions for AI coding agents working on this repository. For human contributors, see [CONTRIBUTING.md](CONTRIBUTING.md).

---

## Project Identity

**Name:** Agent Readiness Score (ARS)
**Type:** CLI tool for measuring codebase AI-readiness
**Language:** Go, always the newest version. It stands only in `go.mod`, and the workflows read it from there
**Stack:** Go stdlib, Tree-sitter (Python/TypeScript parsing), go-charts (HTML reports)

---

## Quick Reference Commands

### Build & Test
```bash
# Build binary
go build -o ars ./cmd/ars

# Run all tests
go test ./... -v

# Run tests with coverage
go test ./... -coverprofile=cover.out

# Run specific package tests
go test ./internal/analyzer/c1_code_quality/... -v

# Run specific test
go test ./internal/analyzer/c1_code_quality -run TestComplexity -v

# Build all packages (check compilation)
go build ./...

# Tidy dependencies
go mod tidy

# Format code
gofmt -w .

# Run linter (if installed)
golangci-lint run ./...
```

### Running the Tool
```bash
# Scan current directory
go run ./cmd/ars scan .

# Scan with JSON output (pipe normal output)
go run ./cmd/ars scan . --json 2>/dev/null

# Generate HTML report
go run ./cmd/ars scan . --output-html /tmp/test-report.html

# Debug output, C7 included
go run ./cmd/ars scan . --debug

# Save C7 responses for replay (implies --debug)
go run ./cmd/ars scan . --debug-dir ./debug-out

# Disable LLM features, C7 included (auto-enabled when Claude CLI is detected)
go run ./cmd/ars scan . --no-llm
```

### Git Workflow
```bash
# Create feature branch
git checkout -b feat/your-feature-name

# Stage changes
git add <files>

# Commit with conventional format
git commit -m "feat(c1): add duplication detection"

# Push branch
git push origin feat/your-feature-name
```

---

## Code Style: The ARS Way

### Commit Message Format
**Always use Conventional Commits:**

```
<type>(<scope>): <subject>

Types: feat, fix, docs, test, refactor, perf, chore
Scopes: c1-c7 (categories), or phase numbers (26-01, 27-02)
```

**Examples:**
```
feat(c1): add cyclomatic complexity for Python
fix(scoring): correct piecewise interpolation edge case
docs(readme): add installation instructions
test(c6): add coverage metric fixtures
refactor(c3): extract common AST utilities
```

### Go Code Patterns

#### Pattern: Category Analyzer Structure
```go
// Each category has analyzer files: {language}.go
// Example: internal/analyzer/c1_code_quality/python.go

package c1_code_quality

import (
    "github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// analyzeComplexityPython computes cyclomatic complexity for Python
func analyzeComplexityPython(target *types.AnalysisTarget) (float64, []types.EvidenceItem) {
    total := 0.0
    evidence := make([]types.EvidenceItem, 0)

    for _, file := range target.SourceFiles {
        complexity := extractComplexityFromPython(file)
        total += complexity

        evidence = append(evidence, types.EvidenceItem{
            File:        file.Path,
            Line:        0,
            Value:       complexity,
            Description: fmt.Sprintf("Complexity: %.1f", complexity),
        })
    }

    avg := total / float64(len(target.SourceFiles))
    return avg, evidence
}
```

#### Pattern: Metric Extractor Signature (3-return)
```go
// ALL extractCx functions return (raw, score, evidence)
// Example from internal/scoring/scorer.go

func extractC1(results *types.AnalyzedResult) (float64, float64, []types.EvidenceItem) {
    // 1. Extract raw metric value
    raw := results.C1.Complexity

    // 2. Compute score using config breakpoints
    score := cfg.ScoreMetric("c1", "complexity", raw)

    // 3. Return evidence from analyzer
    evidence := results.C1.ComplexityEvidence

    return raw, score, evidence
}
```

#### Pattern: Table-Driven Tests
```go
func TestC1_Complexity(t *testing.T) {
    tests := []struct {
        name     string
        code     string
        expected float64
    }{
        {
            name:     "simple function",
            code:     "func Add(a, b int) int { return a + b }",
            expected: 1.0,
        },
        {
            name:     "conditional branch",
            code:     "func Max(a, b int) int { if a > b { return a } return b }",
            expected: 2.0,
        },
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            result := analyzeComplexity(tt.code)
            if result != tt.expected {
                t.Errorf("got %v, want %v", result, tt.expected)
            }
        })
    }
}
```

---

## Architecture Map

### Pipeline Flow (internal/pipeline/pipeline.go)
```
1. Discovery  → internal/discovery/        (walk files, classify, respect .gitignore)
2. Parse      → internal/parser/           (go/packages or Tree-sitter)
3. Analyze    → internal/analyzer/         (parallel C1-C7 execution)
4. MMI        → internal/mmi/              (architecture score, not part of the composite)
5. Score      → internal/scoring/          (piecewise linear interpolation)
6. Recommend  → internal/recommend/        (generate improvement suggestions)
7. Output     → internal/output/           (terminal/JSON/HTML rendering)
```

### Category Structure
```
internal/analyzer/
├── c1_code_quality/          # Code health (complexity, length, coupling)
│   ├── go.go
│   ├── python.go
│   └── typescript.go
├── c2_semantics/             # Type annotations, naming
├── c3_architecture/          # Module structure, dependencies
├── c4_documentation/         # READMEs, comments, API docs
├── c5_temporal/              # Git history (churn, coupling)
├── c6_testing/               # Test ratio, coverage, isolation
└── c7_agent/                 # Live agent evaluation (Claude CLI)
```

### Key Types (pkg/types/types.go)
```go
type AnalysisTarget struct {
    Language    string
    SourceFiles []SourceFile
    TestFiles   []SourceFile
}

type SourceFile struct {
    Path     string
    Language string
    Content  string
}

type AnalyzedResult struct {
    C1 C1Metrics
    C2 C2Metrics
    // ... C3-C7
}

type EvidenceItem struct {
    File        string
    Line        int
    Value       float64
    Description string
}
```

---

## Always Do

### ✅ Before Committing
- Run `go test ./...` (all tests must pass)
- Run `go build ./...` (compilation must succeed)
- Run `gofmt -w .` (format all Go files)
- Verify commit message follows `type(scope): subject` format
- Check that evidence arrays are `[]` not `nil` in JSON output

### ✅ When Adding Metrics
- Update `internal/scoring/config.go` with breakpoints
- Add metric to `extractCx()` function in `internal/scoring/scorer.go`
- Return 3 values: `(raw float64, score float64, evidence []EvidenceItem)`
- Add evidence collection in analyzer
- Update `internal/output/descriptions.go` with metric description
- Add research citations to `internal/output/citations.go` if relevant

### ✅ When Adding Language Support
- Create `{language}.go` in each `internal/analyzer/c*/` package
- Implement Tree-sitter parsing in `internal/parser/treesitter.go`
- Add language detection in `internal/discovery/discovery.go`
- Update `types.Language` enum in `pkg/types/types.go`
- Add test fixtures in `testdata/` directories

### ✅ For Test Coverage
- Colocate tests with implementation (`*_test.go`)
- Use `testdata/` for fixtures
- Name test files clearly: `TestCategoryAnalyzer_MetricName`
- Document expected values in test comments
- Validate both structure AND array behavior (`[]` vs `null`)

---

## Ask First

### ⚠️ Before Making These Changes
- Changing scoring algorithm weights or thresholds
- Adding new required CLI flags or changing defaults
- Modifying JSON output schema (requires version bump)
- Adding external dependencies (discuss tradeoffs)
- Changing HTML report template structure significantly
- Removing or renaming public API functions
- Adding new LLM-based features (cost implications)

### ⚠️ Architectural Decisions
- New category beyond C1-C7
- Alternative scoring models
- Different output formats
- Integration with external tools
- Changes to Git-based analysis approach (C5)

---

## Never Touch

### 🚫 Forbidden Changes
- **`.planning/` directory** — Historical project planning artifacts
- **`.git/` directory** — Git internals
- **`vendor/` directory** — Vendored dependencies (if present)
- **Production credentials** — Never commit API keys, tokens, or secrets
- **Scoring config weights** without discussion — Changes affect all users
- **Citation URLs** without verification — All citations must be stable (DOI/ArXiv/publisher)
- **Test fixtures in testdata/c7_responses/** — Real Claude responses, do not modify

### 🚫 Anti-Patterns to Avoid
- Single-letter variable names (except loop counters `i`, `j`)
- Magic numbers without constants or comments
- Functions longer than 100 lines
- Nested conditionals deeper than 3 levels
- Global mutable state
- Panics in library code (return errors)
- `fmt.Print` statements (use `debugWriter` or proper logging)
- Modifying `go.mod` without `go mod tidy`

---

## Common Tasks: Step-by-Step

### Add a New Metric to C1 (Code Quality)

1. **Add scoring config** (`internal/scoring/config.go`):
   ```go
   "duplication_ratio": {
       {Raw: 0.0, Score: 10.0},
       {Raw: 0.05, Score: 8.0},
       {Raw: 0.15, Score: 5.0},
       {Raw: 0.30, Score: 1.0},
   },
   ```

2. **Update C1Metrics struct** (`pkg/types/types.go`):
   ```go
   type C1Metrics struct {
       // ... existing fields
       DuplicationRatio    float64          `json:"duplication_ratio"`
       DuplicationEvidence []EvidenceItem   `json:"duplication_evidence,omitempty"`
   }
   ```

3. **Implement analyzer** (`internal/analyzer/c1_code_quality/go.go`):
   ```go
   func (a *Analyzer) analyzeDuplication(target *types.AnalysisTarget) (float64, []types.EvidenceItem) {
       // Implementation here
       ratio := computeDuplicationRatio(target.SourceFiles)
       evidence := collectDuplicationEvidence(target.SourceFiles)
       return ratio, evidence
   }
   ```

4. **Wire into Analyze()** (`internal/analyzer/c1_code_quality/go.go`):
   ```go
   func (a *Analyzer) Analyze(target *types.AnalysisTarget) types.C1Metrics {
       metrics := types.C1Metrics{}
       // ... existing metrics
       metrics.DuplicationRatio, metrics.DuplicationEvidence = a.analyzeDuplication(target)
       return metrics
   }
   ```

5. **Update extractC1** (`internal/scoring/scorer.go`):
   ```go
   func extractC1(results *types.AnalyzedResult) (float64, float64, []types.EvidenceItem) {
       // Add new metric extraction
       dupRaw := results.C1.DuplicationRatio
       dupScore := cfg.ScoreMetric("c1", "duplication_ratio", dupRaw)
       evidence = append(evidence, results.C1.DuplicationEvidence...)
       // Update composite calculation
   }
   ```

6. **Add description** (`internal/output/descriptions.go`):
   ```go
   "duplication_ratio": {
       Brief: "Code duplication percentage",
       Detailed: "Measures token-level duplication...",
   },
   ```

7. **Add tests** (`internal/analyzer/c1_code_quality/go_test.go`):
   ```go
   func TestAnalyzeDuplication(t *testing.T) {
       // Test with fixtures
   }
   ```

### Fix a Bug in HTML Rendering

1. **Reproduce** — Create minimal test case:
   ```bash
   go run ./cmd/ars scan . --output-html /tmp/bug-test.html
   # Open in browser, identify issue
   ```

2. **Locate** — HTML rendering in `internal/output/html.go`

3. **Fix** — Modify template or helper functions

4. **Test** — Add test in `internal/output/html_test.go`:
   ```go
   func TestRenderHTML_YourBugFix(t *testing.T) {
       // Test case
   }
   ```

5. **Verify** — Run tests and regenerate HTML:
   ```bash
   go test ./internal/output/... -v
   go run ./cmd/ars scan . --output-html /tmp/fixed.html
   ```

---

## File Paths Quick Reference

```
Key files to know:
  cmd/scan.go                           — CLI entry point
  internal/pipeline/pipeline.go         — Orchestration
  internal/analyzer/{c1-c7}/            — Category analyzers
  internal/scoring/scorer.go            — Metric extraction
  internal/scoring/config.go            — Scoring thresholds
  internal/mmi/                         — Modularity Maturity Index and the architecture block of .arsrc.yml
  internal/output/terminal.go           — Terminal rendering
  internal/output/html.go               — HTML generation
  internal/output/json.go               — JSON output
  internal/output/descriptions.go       — Metric descriptions
  internal/output/citations.go          — Research citations
  internal/output/mmi_view.go           — What the terminal and the HTML report show of the MMI
  pkg/types/types.go                    — Core data structures
  testdata/                             — Test fixtures
```

---

## Output Behavior

**Terminal (default):**
- Colored output with ANSI codes
- Category scores with sub-metrics
- Recommendations ranked by impact
- MMI only with an `architecture` block in `.arsrc.yml` or with `--verbose` (the same in HTML)

**JSON (`--json`):**
- Machine-readable structured output
- Schema version field for compatibility
- Zero-weight metrics filtered out (e.g., deprecated `overall_score`)
- `mmi` object in every report

**HTML (`--output-html`):**
- Self-contained single file
- Embedded CSS and JavaScript
- Radar chart visualization
- Expandable metric descriptions with research citations

---

## Special Notes

### Evidence Arrays
- **Must be `[]` not `nil`** for JSON compatibility
- Convert: `evidence := make([]types.EvidenceItem, 0)` before returning
- Empty arrays serialize as `[]`, nil serializes as `null`

### Zero-Weight Metrics
- Some metrics have `Weight: 0.0` in scoring config (backward compatibility)
- Renderers must filter: `if ss.Weight == 0.0 { continue }`
- Example: C7's `overall_score` deprecated in favor of M1-M5

### Projects with Several Languages
- An average over files, lines, modules or tests is the one over all languages together. Add up sums and counts with `shared.Average` and divide once at the end: then the order of the languages does not change the last digit
- A language with nothing to measure does not count. If no language measures a metric, name it in `Unavailable` of the metrics, and the scorer and the terminal show `n/a`. A project with one language keeps its 0

### Code Duplication (C1)
- All languages have one rule for what a copy is: names of identifiers do not count, and names after a dot, operators and literals do. It is in `appendNodeProperties` (`go_hash.go`) for Go and in `describeTreeKind` (`tree_hash.go`) for Python and TypeScript. Change both together

### Modules in Cycles (C3)
- `modules_in_cycles_pct` is the share of modules in import cycles, in percent. A module is a file in Python and TypeScript and a package in Go. All languages count together, and without any module the metric is not available. Neither is it if a Python or TypeScript file could not be read, because that file could hide a cycle
- It replaced `circular_deps`, the number of groups. `.arsrc.yml` with the old name gets a warning. `scoring.LoadConfig` returns an error for it, but no command loads such a file today (`RenamedMetric` in `internal/scoring/config.go`)
- Its breakpoints are the limits of criterion 2.2.1 in `internal/mmi/score.go`, with lines between them. A test compares the two

### Modularity Maturity Index (MMI)
The MMI is an architecture score from 0 to 10 from 22 criteria. Carola Lilienthal is the author of its criteria, weights and limits (see `internal/output/citations.go`). Users find the configuration and the criteria in `README.md`.
- **Not part of the composite.** The scorer, the recommendations and the golden files must not see it
- **Never change the table, the weights or the sections** in `internal/mmi/score.go`: they are the published ones. It is a step table, so do not interpolate
- **Most projects get a range.** There is a single value only if every criterion that applies has a score. A criterion that cannot be measured is `missing` and never 0
- **Limits for large, long and complex units** (constants in `internal/mmi/analyze.go`) are the choice of ARS, where the book gives a range
- **Limits of the index:** it was built for people and for systems in Java, C#, C++ and PHP. That it predicts how well agents work is not shown. Do not claim it in texts
- **The model is not trusted.** The `architecture` block, file paths and names come from the scanned repository. Text for the terminal or HTML goes through `printableText` in `mmi_view.go`, and the template escapes it. Never use `template.HTML` for it
- **Accepted cycles stay visible.** A score that leaves cycles out (`ignore_cycles`) says so next to the score
- **One view for both reports.** Add content to `mmiView`, then to `terminal_mmi.go` and `templates/mmi.html`
- Rules of the block that are easy to miss:
  - A path pattern starts with `/`. `[a-z]` and `**` inside a name are errors
  - 1.2.1 needs an `interface`. As soon as one module has one, it stays missing until every module that others use has one. The same goes for layers
  - `ignore_cycles` leaves a cycle out only if it covers all files of all its members
- `testdata/architecture/agent-readyness.yml` is a model of this repository at `41f0368`. It gives 3.90 to 8.23

### HTML Report Testing
- Full repo scans are slow (>30s)
- For quick HTML testing: `go run ./cmd/ars scan internal/analyzer --output-html /tmp/test.html`
- Test with small, focused directory

### C7 Debug Mode
- `--debug` writes to stderr (stdout unchanged)
- `--debug-dir ./debug-out` saves responses to JSON
- Replay avoids Claude CLI on subsequent runs (fast iteration)
- Response fixtures in `testdata/c7_responses/` are READ-ONLY

---

## Where to Get Help

1. **Architecture details:** Read `CLAUDE.md`
2. **Project roadmap:** See `.planning/PROJECT.md` and `.planning/ROADMAP.md`
3. **Phase plans:** Check `.planning/phases/{number}/` for context
4. **Research citations:** See `docs/CITATION-GUIDE.md`
5. **Human contributors:** Ask in GitHub Issues or reference `CONTRIBUTING.md`

## Benchmark

The benchmark suite scores 37 pinned open-source repos (12 Go, 13 Python, 12 TypeScript) and detects scoring regressions via golden files.

**Run (read-only regression check):**
```bash
go test -tags benchmark -run TestBenchmarkRepos -timeout 45m ./benchmark/ -v
```

**Regenerate golden files** (after intentional scoring changes):
```bash
rm -rf benchmark/repos/
go test -tags benchmark -run TestBenchmarkRepos -timeout 45m ./benchmark/ -v -update
```

**Generate HTML report** from existing golden files:
```bash
go run ./benchmark/report   # writes benchmark/report.html
```

**Key files:**
- `benchmark/benchmark.yaml` — repo list with pinned commits, reference dates and expected ranges
- `benchmark/golden/` — checked-in golden files (one JSON per repo)
- `benchmark/report/main.go` — report generator
- `benchmark/repos/` — cloned at runtime, gitignored

**Notes:**
- Build tag `benchmark` keeps this out of `go test ./...`
- Repos are shallow-cloned (`--depth=500`) for C5 temporal analysis
- A checkout at the pinned commit is kept for the next run. `benchmark/repos` can be a symlink to a folder outside this repository
- `gg` has no `go.mod`, so the harness scans a copy of it in a temporary module with the `go.mod` of ARS (`scanCheckout`)
- Every `commit` in `benchmark.yaml` is a tag or a full SHA, never a branch. A ref that cannot be fetched fails the run with the name of the repo
- C5 looks at the history before the last commit that changes more than lock files, which is mostly HEAD, but it measures staleness up to today, so the score of a repo sinks with time. The benchmark uses `reference_date` from `benchmark.yaml` in place of today: the day of the pinned commit, or the date at the top for projects without a push in two years. Changing a date changes the golden files
- A score outside of `expected_score_range` fails the run, with `-update` too. `uuid` and `pdfminer` guard the two ends of the scale. Leave pdfminer out when you compare languages, because it was picked for its low score
- `expected_quality` follows how popular a project is. Do not use it to judge the scores
- C7 requires LLM and always scores -1 in the benchmark

---

**Last Updated:** 2026-02-22
**For:** AI Coding Agents (Claude, Copilot, Cursor, Windsurf, etc.)
**Companion File:** [CONTRIBUTING.md](CONTRIBUTING.md) (for humans)
