//go:build benchmark

package benchmark

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/ingo-eichhorst/agent-readyness/internal/pipeline"
	"github.com/ingo-eichhorst/agent-readyness/internal/scoring"
)

var update = flag.Bool("update", false, "regenerate golden files")

// BenchmarkRepo represents a single repo entry in benchmark.yaml.
type BenchmarkRepo struct {
	Name               string     `yaml:"name"`
	Language           string     `yaml:"language"`
	URL                string     `yaml:"url"`
	Commit             string     `yaml:"commit"`
	Size               string     `yaml:"size"`
	ExpectedQuality    string     `yaml:"expected_quality"`
	ExpectedScoreRange [2]float64 `yaml:"expected_score_range"`
	ReferenceDate      time.Time  `yaml:"reference_date"` // today's date for C5; without it, the one of BenchmarkConfig
}

// BenchmarkConfig is the top-level structure of benchmark.yaml.
type BenchmarkConfig struct {
	ReferenceDate time.Time       `yaml:"reference_date"` // for the repos without their own
	Repos         []BenchmarkRepo `yaml:"repos"`
}

// GoldenFile is the minimal, stable structure stored in golden files.
type GoldenFile struct {
	CompositeScore float64          `json:"composite_score"`
	Tier           string           `json:"tier"`
	Categories     []GoldenCategory `json:"categories"`
}

// GoldenCategory holds category name and score for golden comparison.
type GoldenCategory struct {
	Name  string  `json:"name"`
	Score float64 `json:"score"`
}

const scoreTolerance = 0.01

// gitLimit replaces the limits of C5 for git. All repos are scanned at the same time, and
// a scan that reaches a limit scores only a part of the history.
const gitLimit = 5 * time.Minute

func TestBenchmarkRepos(t *testing.T) {
	flag.Parse()

	// Load benchmark config
	cfg, err := loadConfig(filepath.Join("benchmark.yaml"))
	if err != nil {
		t.Fatalf("load benchmark.yaml: %v", err)
	}

	reposDir := filepath.Join("repos")
	goldenDir := filepath.Join("golden")

	// Clone all repos in parallel
	fmt.Fprintf(os.Stderr, "Cloning %d repos...\n", len(cfg.Repos))
	if err := cloneRepos(cfg.Repos, reposDir); err != nil {
		t.Fatal(err)
	}

	// Results table for summary
	type result struct {
		name   string
		lang   string
		score  float64
		tier   string
		pass   bool
		errMsg string
	}
	total := len(cfg.Repos)
	results := make([]result, total)

	var mu sync.Mutex
	var wg sync.WaitGroup
	var startCount int
	var completedCount int

	fmt.Fprintf(os.Stderr, "\nAnalyzing %d repos...\n", total)

	for i, repo := range cfg.Repos {
		i, repo := i, repo
		wg.Add(1)
		go func() {
			defer wg.Done()

			mu.Lock()
			startCount++
			startIdx := startCount
			mu.Unlock()
			fmt.Fprintf(os.Stderr, "[%d/%d] analyzing %s (%s, %s)...\n", startIdx, total, repo.Name, repo.Language, repo.Size)

			start := time.Now()
			scored, scanErr := scanCheckout(repo, reposDir)

			r := result{name: repo.Name, lang: repo.Language}

			if scanErr != nil {
				r.errMsg = scanErr.Error()
			} else {
				golden := scored
				r.score = golden.CompositeScore
				r.tier = golden.Tier

				goldenPath := filepath.Join(goldenDir, repo.Language, repo.Name+".json")

				if *update {
					if writeErr := writeGolden(goldenPath, golden); writeErr != nil {
						r.errMsg = fmt.Sprintf("write golden: %v", writeErr)
					} else {
						r.pass = true
					}
				} else {
					if cmpErr := compareGolden(goldenPath, golden); cmpErr != nil {
						r.errMsg = cmpErr.Error()
					} else {
						r.pass = true
					}
				}
				// With -update too: new golden files must not hide that a score left its range.
				if rangeErr := checkRange(repo, golden.CompositeScore); rangeErr != nil && r.errMsg == "" {
					r.errMsg, r.pass = rangeErr.Error(), false
				}
			}

			elapsed := time.Since(start)

			mu.Lock()
			completedCount++
			idx := completedCount
			results[i] = r
			mu.Unlock()

			if r.errMsg != "" {
				fmt.Fprintf(os.Stderr, "[%d/%d] %s: %.2f FAIL (expected %g–%g) [%s]\n",
					idx, total, repo.Name, r.score,
					repo.ExpectedScoreRange[0], repo.ExpectedScoreRange[1],
					elapsed.Round(time.Millisecond))
			} else {
				fmt.Fprintf(os.Stderr, "[%d/%d] %s: %.2f %s ✓ [%s]\n",
					idx, total, repo.Name, r.score, r.tier,
					elapsed.Round(time.Millisecond))
			}
		}()
	}

	wg.Wait()

	// Print summary table
	fmt.Fprintln(os.Stderr)
	fmt.Fprintf(os.Stderr, "%-20s %-12s %8s %-16s %s\n", "REPO", "LANGUAGE", "SCORE", "TIER", "STATUS")
	fmt.Fprintln(os.Stderr, strings.Repeat("-", 75))
	anyFail := false
	for _, r := range results {
		status := "PASS"
		if r.errMsg != "" {
			status = "FAIL: " + r.errMsg
			anyFail = true
		}
		fmt.Fprintf(os.Stderr, "%-20s %-12s %8.2f %-16s %s\n", r.name, r.lang, r.score, r.tier, status)
	}
	fmt.Fprintln(os.Stderr)

	if anyFail {
		t.Fail()
	}

	// Generate HTML report from golden files.
	fmt.Fprintln(os.Stderr, "Generating report...")
	cmd := exec.Command("go", "run", "./report")
	cmd.Dir = filepath.Dir(goldenDir) // benchmark/
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Logf("report generation failed: %v\n%s", err, out)
	} else {
		fmt.Fprintf(os.Stderr, "%s", out)
	}
}

// loadConfig reads and parses benchmark.yaml. It rejects a config that would let
// the scores change by themselves: no reference date, or a repo without a commit.
func loadConfig(path string) (*BenchmarkConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg BenchmarkConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	if cfg.ReferenceDate.IsZero() {
		return nil, fmt.Errorf("reference_date is missing")
	}
	for i, repo := range cfg.Repos {
		if repo.Commit == "" {
			return nil, fmt.Errorf("%s: commit is missing", repo.Name)
		}
		if repo.ReferenceDate.IsZero() {
			cfg.Repos[i].ReferenceDate = cfg.ReferenceDate
		}
	}
	return &cfg, nil
}

// checkRange returns an error if a score is outside of the expected range of its repo.
func checkRange(repo BenchmarkRepo, score float64) error {
	low, high := repo.ExpectedScoreRange[0], repo.ExpectedScoreRange[1]
	if score < low || score > high {
		return fmt.Errorf("composite_score %.2f is outside of expected_score_range [%g, %g]", score, low, high)
	}
	return nil
}

// cloneRepos clones repos in parallel, skipping if already at the correct commit.
// The error names every repo that could not be checked out.
func cloneRepos(repos []BenchmarkRepo, reposDir string) error {
	var wg sync.WaitGroup
	var mu sync.Mutex
	var errs []string
	var completedCount int
	total := len(repos)

	for _, repo := range repos {
		repo := repo
		wg.Add(1)
		go func() {
			defer wg.Done()
			start := time.Now()
			dir := filepath.Join(reposDir, repo.Language, repo.Name)
			err := ensureRepo(dir, repo.URL, repo.Commit)
			elapsed := time.Since(start)

			mu.Lock()
			completedCount++
			idx := completedCount
			if err != nil {
				errs = append(errs, fmt.Sprintf("%s: %v", repo.Name, err))
			}
			mu.Unlock()

			status := "ok"
			if err != nil {
				status = "FAIL"
			}
			fmt.Fprintf(os.Stderr, "[%d/%d] cloned  %-20s  %8s  %s\n", idx, total, repo.Name, elapsed.Round(time.Millisecond), status)
		}()
	}

	wg.Wait()
	if len(errs) > 0 {
		return fmt.Errorf("clone errors:\n%s", strings.Join(errs, "\n"))
	}
	return nil
}

var fullSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)

// pinnedRef returns the ref to fetch for a commit in benchmark.yaml, which is a
// full SHA or a tag. A branch is no pin, so its name does not resolve.
func pinnedRef(commit string) string {
	if fullSHA.MatchString(commit) {
		return commit
	}
	return "refs/tags/" + commit
}

// ensureRepo clones or verifies a repo at the given commit using shallow fetch.
func ensureRepo(dir, url, commit string) error {
	// Keep the checkout if its HEAD is the pinned commit
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		head, headErr := runGit(dir, "rev-parse", "HEAD")
		pinned, pinErr := runGit(dir, "rev-parse", pinnedRef(commit)+"^{commit}")
		if headErr == nil && pinErr == nil && head == pinned {
			return nil
		}
	}

	// Create directory
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("mkdir %s: %w", dir, err)
	}

	// Remove any partial clone
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		_ = os.RemoveAll(filepath.Join(dir, e.Name()))
	}

	// Init, fetch the specific ref
	if _, err := runGit(dir, "init"); err != nil {
		return fmt.Errorf("git init: %w", err)
	}

	// Fetch the pinned ref or fail. Any other commit would be scored under the
	// name of the pin. A tag is stored under its name too, and only this one, so
	// that the next run finds it and keeps the checkout.
	refspec := pinnedRef(commit)
	if !fullSHA.MatchString(commit) {
		refspec += ":" + refspec
	}
	if _, err := runGit(dir, "fetch", "--depth=500", "--no-tags", url, refspec); err != nil {
		return fmt.Errorf("git fetch %s at %s: %w", url, commit, err)
	}

	if _, err := runGit(dir, "checkout", "FETCH_HEAD"); err != nil {
		return fmt.Errorf("git checkout FETCH_HEAD: %w", err)
	}

	return nil
}

// runGit runs a git command in the given directory and returns stdout.
func runGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// scanCheckout scans the checkout of a repo below reposDir. A Go repo without a go.mod, such
// as gg, loads only as a part of another module. So ARS scans a copy of it in a module with
// the go.mod of ARS, wherever reposDir is. The path of the copy in that module is fixed,
// because the directory depth counts from the root of the module.
func scanCheckout(repo BenchmarkRepo, reposDir string) (*GoldenFile, error) {
	dir := filepath.Join(reposDir, repo.Language, repo.Name)
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); repo.Language != "go" || err == nil {
		return scanRepo(dir, repo.ReferenceDate)
	}

	module, err := os.MkdirTemp("", "ars-benchmark-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(module)
	for _, name := range []string{"go.mod", "go.sum"} {
		data, err := os.ReadFile(filepath.Join("..", name))
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(module, name), data, 0644); err != nil {
			return nil, err
		}
	}
	copied := filepath.Join(module, "benchmark", "repos", repo.Language, repo.Name)
	if err := os.CopyFS(copied, os.DirFS(dir)); err != nil {
		return nil, fmt.Errorf("copy %s: %w", dir, err)
	}
	return scanRepo(copied, repo.ReferenceDate)
}

// scanRepo runs the ARS pipeline on a directory with LLM disabled and with
// referenceDate in place of today's date.
func scanRepo(dir string, referenceDate time.Time) (*GoldenFile, error) {
	cfg, err := scoring.LoadConfig("")
	if err != nil {
		return nil, fmt.Errorf("load scoring config: %w", err)
	}

	var buf bytes.Buffer
	p := pipeline.New(&buf, false, cfg, 0, true, nil)
	p.DisableLLM()
	p.SetReferenceDate(referenceDate)
	p.SetGitLimit(gitLimit)

	if err := p.Run(dir); err != nil {
		return nil, fmt.Errorf("pipeline run: %w", err)
	}

	// Parse JSON output
	var report jsonReport
	if err := json.Unmarshal(buf.Bytes(), &report); err != nil {
		return nil, fmt.Errorf("parse pipeline JSON output: %w", err)
	}

	return &GoldenFile{
		CompositeScore: report.CompositeScore,
		Tier:           report.Tier,
		Categories:     extractCategories(report),
	}, nil
}

// jsonReport mirrors the pipeline's JSON output for unmarshalling.
type jsonReport struct {
	CompositeScore float64        `json:"composite_score"`
	Tier           string         `json:"tier"`
	Categories     []jsonCategory `json:"categories"`
}

type jsonCategory struct {
	Name  string  `json:"name"`
	Score float64 `json:"score"`
}

func extractCategories(r jsonReport) []GoldenCategory {
	cats := make([]GoldenCategory, 0, len(r.Categories))
	for _, c := range r.Categories {
		cats = append(cats, GoldenCategory{Name: c.Name, Score: c.Score})
	}
	return cats
}

// writeGolden writes a GoldenFile to disk, creating parent dirs as needed.
func writeGolden(path string, g *GoldenFile) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(g, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0644)
}

// compareGolden loads the golden file and compares it to the current scan.
func compareGolden(path string, current *GoldenFile) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("golden file missing (run with -update to generate): %w", err)
	}

	var golden GoldenFile
	if err := json.Unmarshal(data, &golden); err != nil {
		return fmt.Errorf("parse golden file: %w", err)
	}

	var errs []string

	// Compare composite score
	if math.Abs(current.CompositeScore-golden.CompositeScore) > scoreTolerance {
		errs = append(errs, fmt.Sprintf(
			"composite_score: got %.4f, want %.4f (diff %.4f > tolerance %.4f)",
			current.CompositeScore, golden.CompositeScore,
			math.Abs(current.CompositeScore-golden.CompositeScore), scoreTolerance,
		))
	}

	// Compare tier (exact)
	if current.Tier != golden.Tier {
		errs = append(errs, fmt.Sprintf("tier: got %q, want %q", current.Tier, golden.Tier))
	}

	// Compare category scores (bidirectional)
	goldenMap := make(map[string]float64, len(golden.Categories))
	for _, c := range golden.Categories {
		goldenMap[c.Name] = c.Score
	}
	currentMap := make(map[string]float64, len(current.Categories))
	for _, c := range current.Categories {
		currentMap[c.Name] = c.Score
	}
	for _, c := range current.Categories {
		want, ok := goldenMap[c.Name]
		if !ok {
			errs = append(errs, fmt.Sprintf("category %q: present in current but not in golden", c.Name))
			continue
		}
		if math.Abs(c.Score-want) > scoreTolerance {
			errs = append(errs, fmt.Sprintf(
				"category %s score: got %.4f, want %.4f (diff %.4f > tolerance %.4f)",
				c.Name, c.Score, want, math.Abs(c.Score-want), scoreTolerance,
			))
		}
	}
	for _, c := range golden.Categories {
		if _, ok := currentMap[c.Name]; !ok {
			errs = append(errs, fmt.Sprintf("category %q: present in golden but not in current", c.Name))
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("golden mismatch:\n  %s", strings.Join(errs, "\n  "))
	}
	return nil
}
