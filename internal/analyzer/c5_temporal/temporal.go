// Package analyzer provides code analysis implementations for the ARS pipeline.
package c5

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// Temporal analysis constants.
const (
	defaultAnalysisMonths     = 6
	gitLogTimeout             = 25 * time.Second
	gitHeadTimeout            = 5 * time.Second
	gitPipeDelay              = time.Second
	gitSHAMinLength           = 40
	defaultChurnWindowDays    = 90
	minCommitsForCoupling     = 5
	maxFilesPerCommitCoupling = 50
	topHotspotsLimit          = 10
	approxDaysPerMonth        = 30
	couplingStrengthThreshold = 70.0
	toPercentC5               = 100.0
	secondsPerDay             = 86400.0
	defaultStabilityDays      = 30.0
	hotspotTopPercentDivisor  = 10
	numstatFieldCount         = 3
)

// C5Analyzer implements the pipeline.Analyzer interface for C5: Temporal Dynamics.
// It parses git log output and computes churn rate, temporal coupling,
// author fragmentation, commit stability, and hotspot concentration.
type C5Analyzer struct {
	now           func() time.Time // wall clock, replaced in tests
	referenceDate time.Time        // stands in for today's date when set
	logTimeout    time.Duration    // limit for reading the history, replaced in tests
	headTimeout   time.Duration    // limit for reading the date of HEAD, replaced in tests
}

// NewC5Analyzer creates a C5Analyzer. No dependencies needed -- git-based analysis.
func NewC5Analyzer() *C5Analyzer {
	return &C5Analyzer{now: time.Now, logTimeout: gitLogTimeout, headTimeout: gitHeadTimeout}
}

// SetReferenceDate makes staleness count up to date instead of today, so that a
// pinned commit scores the same on every day. The zero time means today.
func (a *C5Analyzer) SetReferenceDate(date time.Time) {
	a.referenceDate = date
}

// SetGitLimit replaces both limits for git. The benchmark and the tests that compare results
// raise them, because a busy machine that reaches a limit gives another result.
func (a *C5Analyzer) SetGitLimit(limit time.Duration) {
	a.logTimeout, a.headTimeout = limit, limit
}

// today returns the reference date if there is one, and the wall clock if not.
func (a *C5Analyzer) today() time.Time {
	if !a.referenceDate.IsZero() {
		return a.referenceDate
	}
	return a.now()
}

// Name returns the analyzer display name.
func (a *C5Analyzer) Name() string {
	return "C5: Temporal Dynamics"
}

// Analyze runs the C5 temporal dynamics analysis on the repository.
func (a *C5Analyzer) Analyze(targets []*types.AnalysisTarget) (*types.AnalysisResult, error) {
	if len(targets) == 0 {
		return nil, fmt.Errorf("no targets provided")
	}
	rootDir := targets[0].RootDir

	// Check for .git directory -- return unavailable if missing (not an error)
	if _, err := os.Stat(filepath.Join(rootDir, ".git")); os.IsNotExist(err) {
		return &types.AnalysisResult{
			Name:     "C5: Temporal Dynamics",
			Category: "C5",
			Metrics:  map[string]types.CategoryMetrics{"c5": &types.C5Metrics{Available: false}},
		}, nil
	}

	metrics, warnings, err := a.analyzeGitHistory(rootDir, defaultAnalysisMonths)
	if err != nil {
		return nil, err
	}

	return &types.AnalysisResult{
		Name:     "C5: Temporal Dynamics",
		Category: "C5",
		Metrics:  map[string]types.CategoryMetrics{"c5": metrics},
		Warnings: warnings,
	}, nil
}

// commitInfo holds parsed data for a single git commit.
type commitInfo struct {
	Hash      string
	Author    string
	Timestamp int64
	Files     []fileChange // without binary files and lock files

	hasLockFile  bool
	hasOtherFile bool // also true for a binary file, which is not in Files
}

// addFile adds a file of the commit. All metrics read Files, so a lock file counts in none.
// The commit itself stays: staleness and the time windows go by the date of HEAD.
func (c *commitInfo) addFile(file fileChange) {
	if isLockFile(file.Path) {
		c.hasLockFile = true
		return
	}
	c.hasOtherFile = true
	if !file.Binary {
		c.Files = append(c.Files, file)
	}
}

// onlyLockFiles tells whether the commit changes lock files and nothing else.
func (c *commitInfo) onlyLockFiles() bool {
	return c.hasLockFile && !c.hasOtherFile
}

// fileChange holds per-file change data from git numstat.
type fileChange struct {
	Added   int
	Deleted int
	Path    string
	Binary  bool // git counts no lines
}

// headCommitTime returns the timestamp of the HEAD commit in rootDir.
// Falls back to today if git log fails (e.g., empty repo) or needs longer than
// limit. The second value is the warning about that, empty if all went well.
func headCommitTime(rootDir string, today time.Time, limit time.Duration) (time.Time, string) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "log", "-1", "--format=%at")
	cmd.Dir = rootDir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err == nil {
		var ts int64
		if ts, err = strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64); err == nil {
			return time.Unix(ts, 0), ""
		}
	}

	cause := fmt.Sprintf("could not be read (%v)", withStderr(err, stderr.String()))
	if ctx.Err() != nil {
		cause = fmt.Sprintf("was not read within %g seconds", limit.Seconds())
	}
	return today, fmt.Sprintf("the date of the last commit %s. Today's date was used, so a repository "+
		"without commits in the last %d months gets no C5 score instead of a lower one. %s",
		cause, defaultAnalysisMonths, scoreCanDiffer)
}

// runGitLog executes git log and parses the output into commit structs.
//
// Git output format:
// - --pretty=format:%H|%ae|%at : hash|author_email|unix_timestamp
// - --numstat: added\tdeleted\tpath for each file in commit
// - --no-merges: excludes merge commits to focus on authored changes
//
// Rename handling: Converts git's "{old => new}" notation to final path via resolveRenamePath.
// Incomplete history: if git log needs longer than limit, or fails after some commits, the
// commits read until then are returned with a warning. The warning is empty otherwise.
// Binary files and lock files: Skipped (see commitInfo.addFile).
// Time reference: uses the HEAD commit date rather than wall-clock time so that analysis of
// pinned/historical commits is stable regardless of when the benchmark runs.
func runGitLog(rootDir string, months int, ref time.Time, limit time.Duration) ([]commitInfo, string, error) {
	sinceTime := ref.AddDate(0, -months, 0)
	since := fmt.Sprintf("--since=%d", sinceTime.Unix())
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", "log",
		"--pretty=format:%H|%ae|%at",
		"--numstat",
		since,
		"--no-merges",
	)
	cmd.Dir = rootDir

	commits, err := readCommits(cmd, cancel)
	switch {
	case err == nil:
		return commits, "", nil
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return commits, cutOffWarning(limit, len(commits)), nil
	case len(commits) == 0:
		return nil, "", fmt.Errorf("git log: %w", err)
	}
	return commits, fmt.Sprintf("the git history was not read completely (git log: %v). "+
		"Commits used: %d. The C5 score, and so the composite score, covers only these commits.",
		err, len(commits)), nil
}

// readCommits runs the git log command and parses its output. With an error come the
// commits read until then, without the last one if that may be incomplete.
// stop ends the command early.
func readCommits(cmd *exec.Cmd, stop context.CancelFunc) ([]commitInfo, error) {
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	// A process that git started can hold the pipes open after git is gone: a fetch in
	// a partial clone, or a shared ssh connection. Do not wait for it.
	cmd.WaitDelay = gitPipeDelay

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	scanner := bufio.NewScanner(stdout)
	commits, lastIsOpen := parseGitLogOutput(scanner)
	err = scanner.Err()
	if err != nil {
		stop() // nobody reads on, so git would block until the limit
	}
	// ErrWaitDelay means that git succeeded and only stderr stayed open.
	waitErr := cmd.Wait()
	if err == nil && waitErr != nil && !errors.Is(waitErr, exec.ErrWaitDelay) {
		err = withStderr(waitErr, stderr.String())
	}
	if err != nil && lastIsOpen {
		commits = commits[:len(commits)-1]
	}
	return commits, err
}

// scoreCanDiffer ends the warnings about a limit: a busy machine reads less.
const scoreCanDiffer = "The C5 score, and so the composite score, can differ between runs."

// cutOffWarning says that git log was stopped at the limit after the given number of commits.
func cutOffWarning(limit time.Duration, commits int) string {
	text := fmt.Sprintf("the git history was not read completely within %g seconds. Commits used: %d. ",
		limit.Seconds(), commits)
	if commits == 0 {
		text += "C5 has no score in this run. "
	}
	return text + scoreCanDiffer
}

// withStderr adds the last line that git wrote to stderr, which names the reason.
func withStderr(err error, stderr string) error {
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	if last := lines[len(lines)-1]; last != "" {
		return fmt.Errorf("%w: %s", err, last)
	}
	return err
}

// parseGitLogOutput reads commits until the output ends. lastIsOpen tells that no blank
// line and no other commit came after the last one. If git log was stopped, that commit
// can lack some of its files, and its last path can be cut short: git writes a large
// commit in several parts.
func parseGitLogOutput(scanner *bufio.Scanner) (commits []commitInfo, lastIsOpen bool) {
	var current *commitInfo

	for scanner.Scan() {
		line := scanner.Text()

		if line == "" {
			if current != nil {
				commits = append(commits, *current)
				current = nil
			}
			continue
		}

		if ci := parseCommitHeader(line); ci != nil {
			if current != nil {
				commits = append(commits, *current)
			}
			current = ci
			continue
		}

		if current != nil {
			if fc, ok := parseNumstatLine(line); ok {
				current.addFile(fc)
			}
		}
	}

	if current != nil {
		commits = append(commits, *current)
	}
	return commits, current != nil
}

func parseCommitHeader(line string) *commitInfo {
	parts := strings.SplitN(line, "|", numstatFieldCount)
	if len(parts) != numstatFieldCount || len(parts[0]) < gitSHAMinLength {
		return nil
	}
	ts, _ := strconv.ParseInt(parts[2], 10, 64)
	return &commitInfo{
		Hash:      parts[0],
		Author:    parts[1],
		Timestamp: ts,
	}
}

func parseNumstatLine(line string) (fileChange, bool) {
	if !strings.Contains(line, "\t") {
		return fileChange{}, false
	}
	parts := strings.SplitN(line, "\t", numstatFieldCount)
	if len(parts) != numstatFieldCount {
		return fileChange{}, false
	}
	path := filepath.ToSlash(resolveRenamePath(parts[2]))
	if parts[0] == "-" || parts[1] == "-" {
		return fileChange{Path: path, Binary: true}, true
	}
	added, err1 := strconv.Atoi(parts[0])
	deleted, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return fileChange{}, false
	}
	return fileChange{Added: added, Deleted: deleted, Path: path}, true
}

// resolveRenamePath handles git rename notation: prefix{old => new}suffix -> prefix + new + suffix
func resolveRenamePath(path string) string {
	braceStart := strings.Index(path, "{")
	braceEnd := strings.Index(path, "}")
	arrowIdx := strings.Index(path, " => ")

	if braceStart < 0 || braceEnd < 0 || arrowIdx < 0 || arrowIdx < braceStart || arrowIdx > braceEnd {
		// No rename notation -- check for simple "old => new" without braces
		if arrowIdx >= 0 {
			parts := strings.SplitN(path, " => ", 2)
			if len(parts) == 2 {
				return parts[1]
			}
		}
		return path
	}

	prefix := path[:braceStart]
	suffix := path[braceEnd+1:]
	// Extract new name from between => and }
	inside := path[braceStart+1 : braceEnd]
	arrowInside := strings.Index(inside, " => ")
	if arrowInside < 0 {
		return path
	}
	newPart := inside[arrowInside+4:]
	return prefix + newPart + suffix
}

// analyzeGitHistory parses git log and computes all C5 metrics.
// today only affects staleness; every other metric is relative to the HEAD commit.
// The warnings say what could not be read, if the metrics rest on incomplete data.
func (a *C5Analyzer) analyzeGitHistory(rootDir string, months int) (*types.C5Metrics, []string, error) {
	today := a.today()
	ref, headWarning := headCommitTime(rootDir, today, a.headTimeout)
	commits, logWarning, err := runGitLog(rootDir, months, ref, a.logTimeout)
	if err != nil {
		return nil, nil, err
	}

	var warnings []string
	for _, warning := range []string{headWarning, logWarning} {
		if warning != "" {
			warnings = append(warnings, warning)
		}
	}

	if len(commits) == 0 {
		return &types.C5Metrics{Available: false}, warnings, nil
	}

	churnRate := calcChurnRate(commits, defaultChurnWindowDays, ref)
	couplingPct, coupledPairs := calcTemporalCoupling(commits, minCommitsForCoupling, maxFilesPerCommitCoupling)
	authorFrag := calcAuthorFragmentation(commits, defaultChurnWindowDays, ref)
	stability := calcCommitStability(commits)
	hotspotPct, _ := calcHotspotConcentration(commits)

	// Build TopHotspots (up to 10) with full detail
	topHotspots := buildTopHotspots(commits, topHotspotsLimit)

	// Compute staleness from today's date vs HEAD commit time.
	// This detects abandoned repos whose HEAD-relative window looks active.
	// Today starts at midnight UTC: with the time of day in it, the C5 score of a
	// stale repo would differ between two scans on the same day.
	stalenessMonths := today.UTC().Truncate(24*time.Hour).Sub(ref).Hours() / (24 * float64(approxDaysPerMonth))
	if stalenessMonths < 0 {
		stalenessMonths = 0
	}

	return &types.C5Metrics{
		Available:            true,
		ChurnRate:            churnRate,
		TemporalCouplingPct:  couplingPct,
		AuthorFragmentation:  authorFrag,
		CommitStability:      stability,
		HotspotConcentration: hotspotPct,
		TopHotspots:          topHotspots,
		CoupledPairs:         coupledPairs,
		TotalCommits:         len(commits),
		TimeWindowDays:       months * approxDaysPerMonth,
		RepoStalenessMonths:  stalenessMonths,
	}, warnings, nil
}

// calcChurnRate computes average lines changed per commit within a time window.
// Lines changed = added + deleted (measures total change activity).
// 90-day window focuses on recent development patterns, ignoring historical churn.
// A commit that changes only lock files is left out. As a commit with 0 lines it would
// lower the average, so a bot that updates dependencies would make the churn look better.
func calcChurnRate(commits []commitInfo, windowDays int, ref time.Time) float64 {
	cutoff := ref.Add(-time.Duration(windowDays) * 24 * time.Hour).Unix()
	totalLines := 0
	commitCount := 0

	for _, c := range commits {
		if c.Timestamp < cutoff || c.onlyLockFiles() {
			continue
		}
		commitCount++
		for _, f := range c.Files {
			totalLines += f.Added + f.Deleted
		}
	}

	if commitCount == 0 {
		return 0
	}
	return float64(totalLines) / float64(commitCount)
}

// calcTemporalCoupling computes the percentage of file pairs with >70% co-change rate.
//
// Algorithm:
// - Counts how often each file pair appears together in commits
// - Coupling strength = (shared commits / min(commits_A, commits_B)) * 100
// - Reports pairs with strength > 70% as "temporally coupled"
//
// Thresholds:
// - 70% coupling: Indicates files frequently change together (strong dependency signal)
// - minCommits=5: Filters out rarely-changed files (statistical significance)
// - maxFilesPerCommit=50: Excludes mass refactors/renames that skew co-change data
//
// High temporal coupling suggests hidden architectural dependencies or missing abstractions.
func calcTemporalCoupling(commits []commitInfo, minCommits int, maxFilesPerCommit int) (float64, []types.CoupledPair) {
	fileCommitCount, pairCount := buildCouplingCounts(commits, maxFilesPerCommit)
	coupled, totalPairs, coupledPairs := analyzeCouplingStrength(fileCommitCount, pairCount, minCommits)
	return calculateCouplingPercentage(totalPairs, coupledPairs), coupled
}

func buildCouplingCounts(commits []commitInfo, maxFilesPerCommit int) (map[string]int, map[[2]string]int) {
	fileCommitCount := make(map[string]int)
	pairCount := make(map[[2]string]int)

	for _, c := range commits {
		if len(c.Files) > maxFilesPerCommit {
			continue
		}
		paths := uniquePaths(c.Files)
		for _, p := range paths {
			fileCommitCount[p]++
		}
		countPairOccurrences(paths, pairCount)
	}

	return fileCommitCount, pairCount
}

func countPairOccurrences(paths []string, pairCount map[[2]string]int) {
	for i := 0; i < len(paths); i++ {
		for j := i + 1; j < len(paths); j++ {
			key := sortedPair(paths[i], paths[j])
			pairCount[key]++
		}
	}
}

func analyzeCouplingStrength(fileCommitCount map[string]int, pairCount map[[2]string]int, minCommits int) ([]types.CoupledPair, int, int) {
	var coupled []types.CoupledPair
	totalPairs := 0
	coupledPairs := 0

	for pair, shared := range pairCount {
		countA := fileCommitCount[pair[0]]
		countB := fileCommitCount[pair[1]]
		if countA < minCommits || countB < minCommits {
			continue
		}

		totalPairs++
		minCount := countA
		if countB < minCount {
			minCount = countB
		}

		strength := float64(shared) / float64(minCount) * toPercentC5
		if strength > couplingStrengthThreshold {
			coupledPairs++
			coupled = append(coupled, types.CoupledPair{
				FileA:         pair[0],
				FileB:         pair[1],
				Coupling:      strength,
				SharedCommits: shared,
			})
		}
	}

	sortCoupledPairs(coupled)
	return coupled, totalPairs, coupledPairs
}

// sortCoupledPairs puts the strongest pairs first, because the reports show only the
// first few. Pairs of the same strength come by shared commits, then by file name.
func sortCoupledPairs(pairs []types.CoupledPair) {
	slices.SortFunc(pairs, func(a, b types.CoupledPair) int {
		return cmp.Or(
			cmp.Compare(b.Coupling, a.Coupling),
			cmp.Compare(b.SharedCommits, a.SharedCommits),
			cmp.Compare(a.FileA, b.FileA),
			cmp.Compare(a.FileB, b.FileB),
		)
	})
}

func calculateCouplingPercentage(totalPairs int, coupledPairs int) float64 {
	if totalPairs == 0 {
		return 0
	}
	return float64(coupledPairs) / float64(totalPairs) * toPercentC5
}

// calcAuthorFragmentation computes the average distinct authors per file within a time window.
// High fragmentation (many authors per file) can indicate:
// - Lack of code ownership (everyone touches everything)
// - Unclear module boundaries
func calcAuthorFragmentation(commits []commitInfo, windowDays int, ref time.Time) float64 {
	cutoff := ref.Add(-time.Duration(windowDays) * 24 * time.Hour).Unix()
	fileAuthors := make(map[string]map[string]bool)

	for _, c := range commits {
		if c.Timestamp < cutoff {
			continue
		}
		for _, f := range c.Files {
			if fileAuthors[f.Path] == nil {
				fileAuthors[f.Path] = make(map[string]bool)
			}
			fileAuthors[f.Path][c.Author] = true
		}
	}

	if len(fileAuthors) == 0 {
		return 0
	}
	totalAuthors := 0
	for _, authors := range fileAuthors {
		totalAuthors += len(authors)
	}
	return float64(totalAuthors) / float64(len(fileAuthors))
}

// calcCommitStability computes the median days between changes across all files.
// Median is used instead of mean to handle outliers (very long or short gaps).
// Files with only 1 commit default to 30 days (assumes monthly review cycle).
func calcCommitStability(commits []commitInfo) float64 {
	fileTimestamps := make(map[string][]int64)
	for _, c := range commits {
		for _, f := range c.Files {
			fileTimestamps[f.Path] = append(fileTimestamps[f.Path], c.Timestamp)
		}
	}

	var allIntervals []float64
	for _, timestamps := range fileTimestamps {
		sort.Slice(timestamps, func(i, j int) bool { return timestamps[i] < timestamps[j] })
		for i := 1; i < len(timestamps); i++ {
			days := float64(timestamps[i]-timestamps[i-1]) / secondsPerDay
			allIntervals = append(allIntervals, days)
		}
	}

	if len(allIntervals) == 0 {
		return defaultStabilityDays // default: stable if no repeat changes
	}
	sort.Float64s(allIntervals)
	return allIntervals[len(allIntervals)/2] // median
}

// calcHotspotConcentration computes the percentage of total changes in the top 10% of files.
// It is 0 when no line changed, also if files are listed: git reports 0 changed lines for
// empty files, pure renames and mode changes. Nothing is concentrated then.
func calcHotspotConcentration(commits []commitInfo) (float64, []types.FileChurn) {
	fileChanges := make(map[string]int)
	totalChanges := 0
	for _, c := range commits {
		for _, f := range c.Files {
			fileChanges[f.Path] += f.Added + f.Deleted
			totalChanges += f.Added + f.Deleted
		}
	}

	if totalChanges == 0 {
		return 0, nil
	}

	type fc struct {
		path    string
		changes int
	}
	var sorted []fc
	for path, changes := range fileChanges {
		sorted = append(sorted, fc{path, changes})
	}
	slices.SortFunc(sorted, func(a, b fc) int {
		return cmp.Or(cmp.Compare(b.changes, a.changes), cmp.Compare(a.path, b.path))
	})

	top10Pct := len(sorted) / hotspotTopPercentDivisor
	if top10Pct < 1 {
		top10Pct = 1
	}
	top10Changes := 0
	var hotspots []types.FileChurn
	for i := 0; i < top10Pct && i < len(sorted); i++ {
		top10Changes += sorted[i].changes
		hotspots = append(hotspots, types.FileChurn{
			Path:         sorted[i].path,
			TotalChanges: sorted[i].changes,
		})
	}

	return float64(top10Changes) / float64(totalChanges) * toPercentC5, hotspots
}

// buildTopHotspots creates detailed FileChurn entries for the top N churning files.
func buildTopHotspots(commits []commitInfo, limit int) []types.FileChurn {
	type fileStats struct {
		totalChanges int
		commitCount  int
		authors      map[string]bool
	}
	stats := make(map[string]*fileStats)

	for _, c := range commits {
		for _, f := range c.Files {
			s, ok := stats[f.Path]
			if !ok {
				s = &fileStats{authors: make(map[string]bool)}
				stats[f.Path] = s
			}
			s.totalChanges += f.Added + f.Deleted
			s.commitCount++
			s.authors[c.Author] = true
		}
	}

	type ranked struct {
		path  string
		stats *fileStats
	}
	var all []ranked
	for path, s := range stats {
		all = append(all, ranked{path, s})
	}
	slices.SortFunc(all, func(a, b ranked) int {
		return cmp.Or(cmp.Compare(b.stats.totalChanges, a.stats.totalChanges), cmp.Compare(a.path, b.path))
	})

	if len(all) > limit {
		all = all[:limit]
	}

	var result []types.FileChurn
	for _, r := range all {
		result = append(result, types.FileChurn{
			Path:         r.path,
			TotalChanges: r.stats.totalChanges,
			CommitCount:  r.stats.commitCount,
			AuthorCount:  len(r.stats.authors),
		})
	}
	return result
}

// uniquePaths extracts unique file paths from a commit's file changes.
func uniquePaths(files []fileChange) []string {
	seen := make(map[string]bool, len(files))
	var paths []string
	for _, f := range files {
		if !seen[f.Path] {
			seen[f.Path] = true
			paths = append(paths, f.Path)
		}
	}
	sort.Strings(paths)
	return paths
}

// sortedPair returns a canonically ordered pair of strings.
func sortedPair(a, b string) [2]string {
	if a < b {
		return [2]string{a, b}
	}
	return [2]string{b, a}
}
