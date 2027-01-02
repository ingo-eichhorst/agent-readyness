package c5

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

func TestIsLockFile(t *testing.T) {
	lockFiles := []string{
		"go.sum", "go.work.sum",
		"package-lock.json", "npm-shrinkwrap.json", "yarn.lock", "pnpm-lock.yaml", "bun.lock", "bun.lockb", "deno.lock",
		"poetry.lock", "uv.lock", "Pipfile.lock", "pdm.lock",
		"Cargo.lock", "composer.lock", "Gemfile.lock",
		// in any folder, also if git puts the path in quotes
		"tools/go.sum", "packages/a/b/yarn.lock", `"m\303\263dulo/go.sum"`,
	}
	for _, path := range lockFiles {
		if !isLockFile(path) {
			t.Errorf("%s should be a lock file", path)
		}
	}

	otherFiles := []string{
		// written by hand
		"go.mod", "go.work", "package.json", "pnpm-workspace.yaml", "deno.json", "requirements.txt",
		"pyproject.toml", "Pipfile", "Cargo.toml", "composer.json", "Gemfile",
		// only similar names
		"old-go.sum", "go.sum.txt", "Go.sum", "yarn.lock/readme.md", "internal/lock.go", "db.lock", "",
	}
	for _, path := range otherFiles {
		if isLockFile(path) {
			t.Errorf("%s should not be a lock file", path)
		}
	}
}

// gitCommit is a commit of a test repository. Every file gets the given number of new lines.
type gitCommit struct {
	day    int // days after the first of January 2024
	author string
	files  map[string]int
}

// testRepo is a git repository that no setting of the machine changes.
type testRepo struct {
	t   *testing.T
	dir string
}

func newTestRepo(t *testing.T) testRepo {
	t.Helper()
	repo := testRepo{t, t.TempDir()}
	repo.git(0, "setup", "init", "-q", "-b", "main")
	return repo
}

// dayDate returns the date of a day of gitCommit.
func dayDate(day int) time.Time {
	return time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC).AddDate(0, 0, day)
}

// git runs a git command as the author on that day.
func (r testRepo) git(day int, author string, args ...string) {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	stamp := dayDate(day).Format(time.RFC3339)
	env := slices.DeleteFunc(os.Environ(), func(variable string) bool {
		return strings.HasPrefix(variable, "GIT_")
	})
	cmd.Env = append(env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME="+author, "GIT_AUTHOR_EMAIL="+author+"@example.com", "GIT_AUTHOR_DATE="+stamp,
		"GIT_COMMITTER_NAME="+author, "GIT_COMMITTER_EMAIL="+author+"@example.com", "GIT_COMMITTER_DATE="+stamp)
	if out, err := cmd.CombinedOutput(); err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// commit adds the lines to the files and commits them. Without files the commit is empty.
func (r testRepo) commit(c gitCommit) {
	r.t.Helper()
	for name, lines := range c.files {
		path := filepath.Join(r.dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			r.t.Fatal(err)
		}
		old, _ := os.ReadFile(path) // empty for a new file
		added := strings.Repeat(fmt.Sprintf("change on day %d\n", c.day), lines)
		if err := os.WriteFile(path, append(old, added...), 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
	r.git(c.day, c.author, "add", "-f", ".") // some people let git ignore lock files everywhere
	r.git(c.day, c.author, "commit", "-q", "--allow-empty", "-m", "change")
}

// analyze returns the C5 metrics as they are on that day, and the warnings.
func (r testRepo) analyze(day int) (*types.C5Metrics, []string) {
	r.t.Helper()
	a := patientAnalyzer()
	a.SetReferenceDate(dayDate(day))
	return analyze(r.t, a, r.dir)
}

// analyzeCommits creates a repository with the commits and returns its C5 metrics, as
// they were on the day of the last commit.
func analyzeCommits(t *testing.T, commits []gitCommit) *types.C5Metrics {
	t.Helper()
	repo := newTestRepo(t)
	for _, c := range commits {
		repo.commit(c)
	}
	metrics, _ := repo.analyze(commits[len(commits)-1].day)
	return metrics
}

// The same history gives the same metrics with and without its lock files. In this
// history, counting the lock files changes every one of the five metrics.
func TestC5Metrics_SameWithoutLockFiles(t *testing.T) {
	locks := []string{"package-lock.json", "tools/go.sum", "módulo/go.sum"}
	var with, without []gitCommit
	add := func(c gitCommit, lockLines int) {
		if len(c.files) > 0 {
			without = append(without, c)
		}
		withLocks := map[string]int{}
		for name, lines := range c.files {
			withLocks[name] = lines
		}
		for _, name := range locks {
			withLocks[name] = lockLines
		}
		with = append(with, gitCommit{c.day, c.author, withLocks})
	}
	for i := 0; i < 6; i++ {
		// A person changes code every ten days, and a bot updates only lock files the day after.
		add(gitCommit{i * 10, "ada", map[string]int{"main.go": 4, "go.mod": 1, fmt.Sprintf("file%d.go", i): 20}}, 300)
		add(gitCommit{day: i*10 + 1, author: "bot"}, 300)
		add(gitCommit{i*10 + 5, "ada", map[string]int{"util.go": 2}}, 300)
	}
	// main.go and util.go change together only here, so they are a pair without coupling.
	// The last day is the same in both histories, because the period ends there.
	add(gitCommit{60, "ada", map[string]int{"main.go": 4, "util.go": 2}}, 300)

	got, want := analyzeCommits(t, with), analyzeCommits(t, without)

	// Every commit stays in the total: it describes the history and has no score.
	if got.TotalCommits != len(with) || want.TotalCommits != len(without) {
		t.Errorf("TotalCommits = %d and %d, want %d and %d", got.TotalCommits, want.TotalCommits, len(with), len(without))
	}
	got.TotalCommits = want.TotalCommits
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the lock files count:\nwith    %+v\nwithout %+v", *got, *want)
	}
	if got.TemporalCouplingPct != 50 {
		t.Errorf("TemporalCouplingPct = %v, want 50, one of two pairs", got.TemporalCouplingPct)
	}
	// go.mod is written by hand and stays.
	if len(got.CoupledPairs) != 1 || got.CoupledPairs[0].FileA != "go.mod" || got.CoupledPairs[0].FileB != "main.go" {
		t.Errorf("CoupledPairs = %+v, want go.mod with main.go", got.CoupledPairs)
	}
}

// A commit counts for the churn rate unless it changes lock files and nothing else.
func TestChurnRate_CommitWithOnlyLockFiles(t *testing.T) {
	tests := []struct {
		name    string
		numstat []string // second commit, after one with 10 lines
		want    float64
	}{
		{"lock file", []string{"500\t2\tgo.sum"}, 10},
		{"lock files", []string{"500\t2\tgo.sum", "7\t7\tweb/yarn.lock"}, 10},
		{"binary lock file", []string{"-\t-\tbun.lockb"}, 10},
		{"renamed lock file", []string{"0\t0\t{old => new}/go.sum"}, 10},
		{"lock file and code", []string{"500\t2\tgo.sum", "4\t0\tgo.mod"}, 7},
		{"lock file and image", []string{"500\t2\tgo.sum", "-\t-\tlogo.png"}, 5},
		{"control: image", []string{"-\t-\tlogo.png"}, 5},
		{"control: no files", nil, 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			commits := append(parsed("10\t0\tmain.go"), parsed(tt.numstat...)...)
			ref := time.Unix(commits[0].Timestamp, 0)
			if got := calcChurnRate(commits, defaultChurnWindowDays, ref); got != tt.want {
				t.Errorf("churn rate = %v, want %v", got, tt.want)
			}
		})
	}
}

// A large commit does not count for temporal coupling. Its lock files do not make it large.
func TestTemporalCoupling_LockFileDoesNotFillTheLimit(t *testing.T) {
	numstat := []string{"9\t9\tgo.sum"}
	for i := 0; i < maxFilesPerCommitCoupling; i++ {
		numstat = append(numstat, fmt.Sprintf("1\t0\tfile%d.go", i))
	}
	var commits []commitInfo
	for i := 0; i < minCommitsForCoupling; i++ {
		commits = append(commits, parsed(numstat...)...)
	}
	if got, _ := calcTemporalCoupling(commits, minCommitsForCoupling, maxFilesPerCommitCoupling); got != 100 {
		t.Errorf("temporal coupling = %v, want 100", got)
	}
}
