# Changelog

All notable changes to Agent Readiness Score (ARS) are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- The JSON output has an `mmi` object: the Modularity Maturity Index (MMI) by Carola Lilienthal, an architecture score from 0 to 10. It does not count towards the composite score (#94)
  - Eight of the 22 criteria are measured from the code: large classes, long methods, large packages, complex methods, and the share and size of class and package cycles. Each has its raw value, score, count and evidence
  - `value` is `null` until every criterion has a score. Until then `range` gives the lowest and the highest possible value, and `weight_covered` says how much of the weight is known
- `.arsrc.yml` can describe the intended architecture in an `architecture` block. ARS compares the code with it and rates the other 14 criteria of the MMI. Without the block, `mmi` stays as it is (#94)
  - `layers` from top to bottom, `modules` and `patterns` with what they may use (`uses`), and the files that others may use (`interface`). Files are matched by path patterns that start with `/`
  - `review` takes the answers `yes`, `partial` or `no` to the five questions that only people can answer, with names and a date. The JSON output shows both under `review`
  - `ignore_cycles` lists files whose cycles you accept. The JSON output shows the list and the cycles it leaves out under `ignored_cycles`
  - A mistake in the block ends the scan with an error, before the slow analyzers start: an unknown key, a file in two blocks, a block without files, or a name that does not exist. Unknown keys elsewhere in `.arsrc.yml` are still ignored
- The terminal and the HTML report show the MMI if `.arsrc.yml` has an `architecture` block, or with `--verbose`. Without both, their content stays as it is (#94)
  - The section has the value or the range, the criteria that have a score, and what is missing for a single value. `--verbose` adds the evidence in the terminal
  - It says how many accepted cycles are left out, and who answered the questions and when
  - `README.md` explains the index, the `architecture` block and the limits

### Changed
- ARS is built with the newest Go, now 1.27.5. Go 1.21 or later downloads it by itself. With `GOTOOLCHAIN=local` you have to install it. Go 1.25 no longer gets security fixes
- The `version` of the JSON output is `"4"` instead of `"3"`, because of the new `mmi` object. All other fields stay as they are
- C3 scores circular dependencies by the share of modules in cycles. `modules_in_cycles_pct` replaces `circular_deps`, the number of cycles, and keeps its weight of 25%. Scores can move in both directions: a large tangle now costs more, a few small cycles in a large project cost less (#77)
  - A module is a file in Python and TypeScript and a package in Go. The modules of all languages count together. Without any module, or if a Python or TypeScript file could not be read, the metric is not available
  - 0% scores 10, 2.5% scores 9, 10% scores 6, and from 22.5% on it scores 1, with lines between them. These are the limits of criterion 2.2.1 of the MMI by Carola Lilienthal
  - In a small project a cycle weighs a lot: 2 of 8 files are 25%. So the terminal shows the numbers behind the share, and the evidence names the largest groups of modules that depend on each other, each with its size, the number of all modules and its first members. `--verbose` lists all members
  - `.arsrc.yml` with the old name gets a warning with the new one. Such an entry never had an effect, and it has none under the new name either
- A scan warns on stderr if `.arsrc.yml` has entries in a `metrics` block. ARS does not apply this block, so its entries change nothing. No version ever applied it, although the entries for 0.0.2 and 1.0.0 below promise custom thresholds for metrics
- `modules_in_cycles_pct` and `module_fanout_avg` name Python and TypeScript files by their path (`pkg/a.py`, `src/a.ts`) and not by their module name (`pkg.a`, `src/a`)

### Fixed
- `lib.ts` and `lib/index.ts`, or `pkg.py` and `pkg/__init__.py`, were one file in the import graph, which could show a cycle that does not exist (#94)
- Go files written by a program no longer count in the Go metrics. Scores can move in both directions
  - The main package that `go test` generates in the build cache for each tested package is dropped when packages are loaded, and so are the helper files that cgo writes there
  - Files of the scanned repository with the standard header (`// Code generated ... DO NOT EDIT.` before the package clause) are dropped too. File discovery and all Go analyzers now share this one rule; C2 naming no longer goes by file names or by any comment that contains "DO NOT EDIT"
- ARS recognises Python and TypeScript test files that it missed before, and no longer counts them as source code. C6 usually rises for projects that use these names, and the other categories can move
  - Python: `test.py`, `tests.py`, `tests_*.py`. TypeScript: `test.ts`, `*_test.ts`, `*.e2e-spec.ts`, `*.cy.ts`, and the type-definition tests `*.test-d.ts`, `*.spec-d.ts`, `*.tst.ts`, files below `test-d/` and `*.test.ts` in `__typetests__/` or `typetests/`. A file called `test` below a directory `commands` stays source code
  - File discovery and all analyzers share one rule per language, so `conftest.py` and files below `__tests__/` are test files in C2 and C4 too
  - A type-definition test counts in the test-to-code ratio and the test file ratio. It does not count in test isolation and assertion density, because nothing in it runs. These two metrics are not available if a project has no other test files
- The import graph behind `modules_in_cycles_pct` and `module_fanout_avg` was missing many imports. C3 scores can move in both directions (#94)
  - Python: relative imports (`from .b import g`) and `from package import module` are followed
  - Python: a package below `src/` is found under its own name, as in `from pkg.b import g` for `src/pkg/b.py`. This does not apply to a `src` folder that is a package itself
  - TypeScript: `export ... from`, `import("./b")` and `import b = require("./b")` are followed, and so are imports of a `.d.ts` file by its bare name
  - TypeScript: `paths` and `baseUrl` from the nearest `tsconfig.json` are followed, with `extends` and `references`. Aliases that stand only in `tsconfig.app.json` count, as in projects made with Vite
  - Test files are no longer part of the graph
- Two scans of the same files give the same output, byte for byte, in the terminal and in JSON (with `--no-llm`). Before, the order of languages, the choice of evidence among entries of equal rank and the last digit of some scores changed from run to run (#94)
  - Evidence of equal rank comes by file, then by line. `temporal_coupling_pct` names the strongest pairs first
  - The staleness of a repository counts up to the start of the day (UTC), so its C5 score changes once a day and not with every scan
  - With `--no-llm` the first line no longer depends on whether the Claude CLI answers in time
  - One limit stays: if `git log` needs more than 25 seconds, C5 uses the commits read until then
- A scan warns when C5 could not read the whole git history. Before, it used what it had read and did not say so. The warning goes to stderr with `--json`, and the JSON output does not change
  - `git log` needed more than 25 seconds, or failed after some commits: the warning gives the number of commits used, and the reason of a failure. The last commit before the cut no longer counts, because some of its files can be missing
  - The date of the last commit could not be read within 5 seconds, or at all, and today's date was used
- Lock files no longer count in C5, neither in its five metrics nor for the staleness of a repository, because a tool writes them. Scores can move in both directions (#77)
  - Left out in any folder, by exact name: `go.sum`, `go.work.sum`, `package-lock.json`, `npm-shrinkwrap.json`, `yarn.lock`, `pnpm-lock.yaml`, `bun.lock`, `bun.lockb`, `deno.lock`, `poetry.lock`, `uv.lock`, `Pipfile.lock`, `pdm.lock`, `Cargo.lock`, `composer.lock` and `Gemfile.lock`. Files that people edit, such as `go.mod` or `package.json`, still count
  - A commit that changes only lock files does not count for the churn rate. It stays in "Total commits" if it lies in the period that C5 looks at
  - Staleness and that period count from the last commit that changes anything else. Before, a bot that updates `go.sum` in an abandoned project made it look fresh, so C5 drops there. A merge that brings in only lock files is skipped as well, and one that brings in other changes counts with its own date, as before
  - C5 has no score, and a warning gives the reason, if there is no such commit, if `git log` does not get to it within 5 seconds, or if the last commits change only lock files and a shallow clone ends before an older one that does not
- C4 finds the README, the changelog and the contribution guide under all usual names. Before, it missed files such as `README.rst`, `CHANGES.rst`, `NEWS` and `CONTRIBUTING.rst`, and looked for code examples only in `README.md`. C4 rises for projects that use them (#77)
  - Upper and lower case do not matter. The endings are `.md`, `.markdown`, `.rst`, `.adoc`, `.txt` and none, the folders are the root, `.github/` and `docs/`. A changelog can also be called `CHANGES`, `HISTORY`, `NEWS` or `RELEASES`
  - If there are several READMEs, the longest counts. That includes the README of the repository if you scan one of its folders: before, a short README in the folder hid it. Translations such as `README.ru.md` are not read
  - Code examples count in reStructuredText (literal blocks, `code-block`, `code` and doctest lines) and in AsciiDoc (`[source]` blocks) too
  - In `.rst` and `.adoc`, markup does not count as words. Markdown is counted as before
  - Only regular files count, and only the first 1 MiB of each. A folder called `CHANGELOG`, an absolute symlink and a symlink that leads out of the folder no longer count. A symlink to a pipe no longer blocks the scan
- C4 reads the files in `examples/` and `example/` with the same checks as the other documentation files: only regular files below the scanned folder, only the first 1 MiB of each, and no absolute symlinks. A file or folder that fails a check is skipped. This matters only with LLM features, and the examples of most projects stay the same
- C2 no longer rates type safety too low in these cases, so most scores that change rise (#77)
  - TypeScript: strict mode is found in a `tsconfig.json` with comments or trailing commas, as `tsc --init` and Vite write it, and in a file that it `extends`. Packages such as `@tsconfig/strictest` are still not looked up
  - TypeScript: a config with `strict` and `"strictNullChecks": false` no longer counts as null-safe. Here the score drops
  - Go: `any` and `interface{}` no longer count as missing type safety where they are a type constraint, as in `[T any]` or `[K comparable, V any]`. As the type of a parameter, a field or a result they still count
- `naming_consistency` (C2) counts for TypeScript. It was computed but left out of the score, because more than half of the names it reported were fine. C2 mostly rises (#77)
  - Names that the author cannot choose or that have no upper and lower case are not checked: computed and quoted keys such as `[Symbol.iterator]`, and uppercase methods of an object, such as `CallExpression` in a rule for ESLint
  - Private methods (`#run`) and names with `$` or `_` at the start are checked without that prefix
  - An uppercase function is a React component in a `.tsx` file and right. In a `.ts` file it is not checked, because it is mostly a factory or a decorator such as `Injectable`
  - TypeScript or Python code without a name to check is not available and no longer 0. The terminal shows `n/a` for it, and for the null safety of Python
- In a project with several languages, each metric of C2 is the average over the languages that measure it. A metric that one language does not measure counted as 0 for it, so the null safety of Go code dropped as soon as the project had Python. C2 rises for such projects, and projects with one language keep their scores (#77)
  - The terminal no longer shows "Type strictness: off" for some projects in which every language is strict
- The search for duplicated code (C1) no longer compares every pair of equal blocks, which took minutes and more than 10 GB of memory on large repositories such as wazero. The duplication rate and its evidence stay the same
- Coupling, fan-out and directory depth are no longer 0 when the first Go package of a module holds only tests
- `--json` no longer fails with "unsupported value: NaN" in these cases:
  - No commit in the analysed period changes a line, for example because all files are empty or the only commit is a rename or a mode change. `hotspot_concentration` is 0 then. The terminal showed "NaN%" and gave the metric the lowest score, so C5 rises for such a repository
  - A Cobertura report has the line rate `NaN` or `Infinity`, which means that it covers no lines. The coverage is 0 % then, as with the other coverage formats. The terminal gave it the highest score before, so C6 drops
  - A category weight in `.arsrc.yml` is `.nan`, `.inf` or above 1e100. The scan now stops with a message that names the category
- `afferent_coupling_avg` and `efferent_coupling_avg` (C1) and `import_complexity_avg` (C3) are only measured for Go, but Python and TypeScript projects got 10 for them. They are not available there now and do not count, so C1 and C3 drop for these projects, and some change their tier. In the benchmark the composite score drops by 0.22 on average and by 0.44 at most (#77)
  - Projects with only Go keep their scores. In a project with Go and other languages, the three metrics stand for the Go part as before
  - They are not available either if the Go packages could not be loaded, or hold nothing but tests
- The HTML report shows `n/a` as the score of a metric that is not available, and its scoring trace says so. It showed a red 0.0, for example for `coverage_percent` without a coverage file
- A category with only perfect metrics scores 10, not 10.000000000000002
- Names from the scanned repository can no longer clear the screen, move the cursor or start a line of their own. In the terminal output, and in warnings and errors, each character of a name or a quoted text that is not visible is shown as `�`: control characters, line breaks, direction marks, and spaces other than the normal one. Paths are not cut, and the JSON output still has the real names
  - A warning that quotes git or the go command is one line, with a space for each line break in the message
- `duplication_rate` compares what is inside of statements, in all three languages by the same rule. Before, code counted as a copy if it only had the same shape. Scores rise, in the benchmark by up to 0.9 points in C1 and 0.23 in the composite score (#77)
  - Go: three `if` statements in a row counted as a copy of any other three, whatever they did. The same held for `for`, `range`, `switch` and any mix of them in the same order. Now bodies, `else` branches, cases, init statements and function literals have to be the same too
  - Python and TypeScript: only the kinds of the syntax were compared, five levels deep and ten elements wide. So any six imports were a copy of any other six, and two thirds of date-fns counted as duplicated. Now everything in a statement has to be the same
  - Names of variables, functions and types do not matter, and neither do those of keyword arguments, attributes in JSX and keys without quotes. Names after a dot, operators and literals do, and so do the paths of imported modules
  - Python and TypeScript: a comment inside of a statement no longer makes a difference
  - The search in Python and TypeScript is faster. A whole scan of zod needs 1.6 seconds of CPU time instead of 5.3, one of Effect 28 instead of 69. The peak memory stays about the same
- Go source files no longer count as tests. Go loads the source files of a package a second time for the tests in the same package, and `test_to_code_ratio` and `test_file_ratio` (C6) counted them on both sides: one file of 7 lines with one test file of 7 lines had a ratio of 2.0 and now has 1.0. C6 drops for most Go projects, in the benchmark by up to 2.4 points, and the composite score by up to 0.37 (#77)
  - Only files that end in `_test.go` are tests, each once. So `test_isolation` and `assertion_density_avg` no longer count a helper such as `func TestAll(t *testing.T)` in a source file
- In a project with several languages, five averages are the value over all its code together. Scores can move in both directions, and projects with one language keep theirs (#77)
  - `file_size_avg` (C1) stood only for the first language. If that was Go with nothing but tests, it was 0, which is the best value
  - `duplication_rate` (C1) left out a language without duplicates and did not weigh the others. It is all duplicated lines divided by all lines
  - `module_fanout_avg` (C3) stood only for the language with the highest single value. The evidence still names that module
  - `test_to_code_ratio` and `test_isolation` (C6) did not weigh the languages, and left out an isolation of 0% in the first one. The ratio is all lines of tests divided by all lines of code
  - A language with nothing to measure does not count. If that holds for all of them, the metric is not available

## [0.0.8] - 2026-03-12

### Fixed
- `go install github.com/ingo-eichhorst/agent-readyness/cmd/ars@latest` now works (#73)
  - v0.0.7 was tagged before `cmd/ars/main.go` restructuring (commit 274b5f6)
  - This release includes the `cmd/ars` entry point so `go install` resolves correctly

### Added
- Repository metadata metrics in analysis output (#71)
- Release verification CI workflow — runs `go build ./cmd/ars` on every tag push
- `RELEASING.md` — release checklist with `go install` verification steps

### Changed
- Top-5 refactoring for maximum code quality (#72)
- Analyzer language files renamed to match naming convention (#70)
- C5 N/A in benchmark and report generator fixed (#69)
- Average function length reduced from 26.9 to 17.4 lines
- Scorer and terminal split into per-category modules
- Shared helpers extracted to reduce code duplication (15.3% to 14.4%)
- `cmd/` package test coverage added (76.7% coverage)

## [0.0.7] - 2026-02-28

### Added
- Architecture diagrams for C4 documentation score improvement
- Selective category/metric execution ticket
- Unit tests for agent evaluator core logic
- Error path tests for C7 analyzer
- Tests for output rendering, type methods, shared utilities, and pipeline setters

### Changed
- Consolidated LLM control under single `--no-llm` flag (replaces separate C4/C7 flags)
- C7 displays as n/a and excluded from composite when `--no-llm` is set
- Module path corrected in go.mod (#63)
- Internal APIs unexported and agent documentation consolidated
- Duplication detection thresholds consolidated to reduce magic numbers
- Code structure and comment density improved for Agent-Ready tier
- Doc comments added to all exported metric methods and analyzer type aliases
- `map[string]interface{}` replaced with typed `CategoryMetrics` interface

### Removed
- 6 unnecessary shared utility exports from `internal/analyzer`
- 3 unnecessary type exports from `internal/analyzer/c2_semantics`
- `StubAnalyzer` export from `internal/pipeline`
- Unused `DefaultProjectConfig` from `internal/config`
- 2 unnecessary exports from `internal/scoring`
- Unused `ParsedFile` type from `pkg/types`
- 3 unnecessary function exports from `internal/discovery`
- 6 unnecessary type exports from `internal/output`

## [0.0.6] - 2026-02-07

### Added
- **Call Trace Modals** - Interactive transparency for all metric scores
  - "View Trace" button on every metric in HTML reports
  - C7 metrics show full Claude prompt, response, and indicator breakdown
  - C1-C6 metrics show raw values, scoring breakpoints, and top-5 worst offenders
  - Syntax highlighting for JSON and shell commands in trace content
  - Progressive enhancement with `<details>` fallback for non-JS environments
- **Improvement Prompt Modals** - AI-ready prompts for every metric
  - "Improve" button generates copy-paste prompts for AI agents
  - Research-backed 4-section structure: Context, Build/Test Commands, Task, Verification
  - Project-specific interpolation with evidence data (files, functions, scores)
  - Copy-to-clipboard with fallback for file:// protocol
  - All 7 categories (C1-C7) covered with tailored prompt templates
- **Evidence Data Flow** - Top-5 worst offenders for every metric
  - Evidence items with file paths, line numbers, values, and descriptions
  - Flows through entire pipeline from extraction to JSON output
  - Visible in JSON with `sub_scores[].evidence` field
  - Powers both trace modals and improvement prompts
- **Modal UI Infrastructure** - Native dialog component for HTML reports
  - Responsive design with mobile viewport support (375px+)
  - Accessibility support: keyboard navigation, focus trapping, ARIA attributes
  - Three close methods: Escape key, X button, backdrop click
  - Independent scrolling for long content
  - iOS scroll lock and progressive enhancement

### Fixed
- C5 ChurnRate test bound increased from 100k to 500k lines/commit
  - Accommodates legitimate bulk changes (documentation, refactoring)
  - Aligns with scoring config (tops out at 1,000 for score=1)
  - Still catches pathological cases (parser bugs, data corruption)
- CI workflow Go version upgraded from 1.21 to 1.25
  - Matches go.mod requirement (1.25.1)
  - Eliminates "go: no such tool 'covdata'" errors
  - Fixes coverage profiling for packages without test files

### Changed
- HTML report file size with C7 data stays under 500KB budget
- All 38 metrics now map to category-level improvement prompt templates
- JSON backward compatibility maintained with v0.0.5 baseline format

## [0.0.5] - 2026-02-06

### Fixed
- C7 scoring bug where M2/M3/M4/M5 metrics produced near-zero scores due to indicator saturation
  - Implemented grouped indicator logic to properly weight multiple-choice responses
  - All C7 metrics now produce meaningful scores across the 1-10 range

### Added
- Debug infrastructure with `--debug-c7` flag for C7 score transparency
  - Shows full prompts sent to Claude CLI
  - Displays complete responses with matched indicators
  - Reveals score calculation with indicator breakdown
- Response persistence with `--debug-dir` flag
  - Saves C7 responses to disk for replay
  - Enables analysis without re-running expensive Claude CLI calls
  - Supports iterative testing of scoring heuristics
- Verbose debug output in terminal with `--debug-c7` flag
- Fixture-based tests using real Claude responses captured from production runs

## [0.0.4] - 2026-02-05

### Added
- Research citations for all 7 analysis categories (58 citations total)
  - C1 Code Health: 7 citations (McCabe, Fowler, Borg, Parnas, Martin, Gamma, Chowdhury)
  - C2 Semantic Explicitness: 11 citations (Gao, Pierce, Cardelli, Wright, Meta, Hoare, Borg)
  - C3 Architectural Navigability: 13 citations (Parnas, Stevens, Gamma, Chidamber, Lakos, Martin, Borg)
  - C4 Documentation Quality: 14 citations (Knuth, Robillard, Garousi, Sadowski, Prana, Borg)
  - C5 Temporal Dynamics: 10 citations (Graves, Nagappan, Kim, Gall, Bird, Hassan, Tornhill, Borg)
  - C6 Testing Infrastructure: 8 citations (Beck, Mockus, Meszaros, Nagappan, Luo, Borg)
  - C7 Agent Evaluation: 9 citations (Jimenez, Kapoor, Ouyang, Haroon, Havare, Wen, Butler, Borg)
- MECE (Mutually Exclusive, Collectively Exhaustive) C7 metrics framework
  - M1: Task Execution Consistency (instruction following)
  - M2: Code Behavior Comprehension (program understanding)
  - M3: Cross-File Navigation (codebase traversal)
  - M4: Identifier Interpretability (naming clarity)
  - M5: Documentation Accuracy Detection (doc quality assessment)
- Parallel execution framework for C7 metrics with thread-safe coordination
- Real-time progress display for C7 evaluation showing current metric, token count, and cost
- Research-based scoring thresholds with inline documentation
- Citation quality protocols documented in `docs/CITATION-GUIDE.md`
- Expandable "Research Evidence" sections in HTML reports with inline citations

### Changed
- All 38 metric descriptions now include research citations with DOI/ArXiv/publisher links
- C7 metrics split from monolithic task-based approach to 5 focused, measurable dimensions

## [0.0.3] - 2026-02-04

### BREAKING CHANGES
- `--enable-c4-llm` flag removed - LLM features now auto-enabled when Claude CLI detected
  - Migration: Remove flag from scripts, use `--no-llm` to disable if needed
  - No ANTHROPIC_API_KEY environment variable needed - CLI handles authentication
  - LLM features (C4 content evaluation, C7 agent assessment) work out-of-box when `claude` command available

### Added
- Badge generation with `--badge` flag for README visibility
  - Shields.io format: `![ARS](https://img.shields.io/badge/...)`
  - Color-coded by tier: Agent-Ready (green), Agent-Assisted (yellow), Agent-Limited (orange), Agent-Hostile (red)
  - Shows tier name and score (e.g., "Agent-Assisted 6.6/10")
- Enhanced HTML reports with metric descriptions
  - Brief descriptions for quick understanding
  - Detailed descriptions with research context
  - CSS-only expandable sections (no JavaScript required)
  - Auto-expand for low-scoring metrics
- Analyzer reorganization with 7 category subdirectories
  - `internal/analyzer/c1_code_quality/` through `internal/analyzer/c7_agent/`
  - Shared utilities in `internal/analyzer/shared/` package
  - Type aliases in root `analyzer.go` for backward compatibility
- Standard README badges (Go Reference, Go Report Card, License, Release)
- Coverage file detection improvements

### Changed
- C4 and C7 now use `internal/agent/` package with unified `Evaluator` interface
- Switched from Anthropic API SDK to Claude CLI for all LLM features
  - Auto-detection of `claude` command availability
  - No configuration or API keys needed
  - Better handling of authentication and session management
- Improved test coverage documentation with `cover.out` examples

### Removed
- Anthropic SDK dependency (`github.com/anthropics/anthropic-sdk-go`)
- `ANTHROPIC_API_KEY` environment variable requirement
- `--enable-c4-llm` CLI flag (replaced by automatic detection)

## [0.0.2] - 2026-02-03

### Added
- Multi-language support for Python and TypeScript
  - Tree-sitter parsers for AST analysis
  - Language-specific metrics for C1, C2, C3, and C6
  - Mixed-language project support with per-language breakdowns
- C2 Semantic Explicitness category
  - Type annotation coverage
  - Naming consistency patterns
  - Magic number detection
  - Documentation string presence
  - Explicit vs implicit code patterns
- C4 Documentation Quality category with optional LLM analysis
  - README presence, structure, and length
  - Code comment density and quality
  - API documentation coverage
  - Example/tutorial presence
  - LLM-based content quality evaluation with `--enable-c4-llm` flag
- C5 Temporal Dynamics category (git-based analysis)
  - Code churn rate (files changed frequently)
  - Temporal coupling (files changed together)
  - Contributor ownership patterns
  - Commit stability metrics
  - Requires `.git` directory - gracefully degrades if unavailable
- C7 Agent Evaluation category with live Claude CLI interaction
  - Repository comprehension tasks
  - Bug diagnosis scenarios
  - Code generation challenges
  - Documentation usage tests
  - Requires Claude CLI with `--enable-c7` flag
- HTML report output with `--output-html` flag
  - Radar chart visualization of all 7 categories
  - Self-contained single file (no external dependencies)
  - Responsive design for desktop and mobile
  - Research citations and metric explanations
- Baseline comparison with `--baseline` flag
  - Compare current scan against previous JSON output
  - Show score deltas and trend indicators
  - Track improvement over time
- Configurable scoring via `.arsrc.yml`
  - Custom weights per category
  - Custom thresholds per metric
  - Project-specific tuning support

### Changed
- Composite scoring now weights all 7 categories (C1-C7)
- JSON output format expanded to include new categories and metrics
- Terminal output shows all 7 category scores when available

## [0.0.1] - 2026-02-03

### Added
- C7 Agent Evaluation category (initial implementation)
  - Live agent assessment using Claude CLI
  - Task-based evaluation across 4 dimensions
  - Cost estimation and user confirmation
  - Optional feature with `--enable-c7` flag

## [1.0.0] - 2026-02-01

Initial release of Agent Readiness Score (ARS) - a CLI tool that measures codebase readiness for AI agents.

### Added
- Go language support with AST-based analysis using `go/packages`
- C1 Code Health category
  - Cyclomatic complexity (average and maximum per function)
  - Function length (lines per function)
  - File size metrics
  - Afferent coupling (incoming dependencies)
  - Efferent coupling (outgoing dependencies)
  - Code duplication detection via AST hashing
- C3 Architectural Navigability category
  - Directory depth analysis
  - Module fanout (import complexity)
  - Circular dependency detection
  - Import path complexity
  - Dead code detection (unused exports)
- C6 Testing Infrastructure category
  - Test file detection and classification
  - Test-to-code ratio calculation
  - Coverage report parsing (go-cover, LCOV, Cobertura formats)
  - Test isolation metrics (external dependency usage)
  - Assertion density analysis
- Scoring model with piecewise linear interpolation
  - Per-category scores (1-10 scale)
  - Composite score weighted by category importance
  - Tier classification: Agent-Ready (8-10), Agent-Assisted (6-8), Agent-Limited (4-6), Agent-Hostile (1-4)
  - Configurable thresholds and weights
- Terminal output with ANSI colors
  - Composite score and tier rating
  - Per-category breakdown
  - Top 5 improvement recommendations
  - Verbose mode with per-metric details
- JSON output with `--json` flag for CI integration
- Configuration system via `.arsrc.yml`
  - Custom category weights
  - Custom metric thresholds
  - Project-specific overrides
- CLI threshold gating with `--threshold` flag
  - Exit code 0: Success
  - Exit code 1: Error
  - Exit code 2: Score below threshold
- File discovery with smart exclusions
  - Respects `.gitignore` patterns
  - Excludes `vendor/` and generated files
  - Handles symlinks, permissions, and Unicode paths
- Progress indicators with TTY detection
- Recommendation engine with impact ranking
  - Score improvement estimates
  - Effort level classification (Low/Medium/High)
  - Agent-readiness framing

[Unreleased]: https://github.com/ingo-eichhorst/agent-readyness/compare/v0.0.8...HEAD
[0.0.8]: https://github.com/ingo-eichhorst/agent-readyness/compare/v0.0.7...v0.0.8
[0.0.7]: https://github.com/ingo-eichhorst/agent-readyness/compare/v0.0.6...v0.0.7
[0.0.6]: https://github.com/ingo-eichhorst/agent-readyness/compare/v0.0.5...v0.0.6
[0.0.5]: https://github.com/ingo-eichhorst/agent-readyness/compare/v0.0.4...v0.0.5
[0.0.4]: https://github.com/ingo-eichhorst/agent-readyness/compare/v0.0.3...v0.0.4
[0.0.3]: https://github.com/ingo-eichhorst/agent-readyness/compare/v0.0.2...v0.0.3
[0.0.2]: https://github.com/ingo-eichhorst/agent-readyness/compare/v0.0.1...v0.0.2
[0.0.1]: https://github.com/ingo-eichhorst/agent-readyness/compare/v1...v0.0.1
[1.0.0]: https://github.com/ingo-eichhorst/agent-readyness/releases/tag/v1
