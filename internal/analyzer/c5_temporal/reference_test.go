package c5

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// People change the code until day 20. Each test lets a bot go on from there.
func repoOfPeople(t *testing.T) testRepo {
	t.Helper()
	repo := newTestRepo(t)
	repo.commit(gitCommit{0, "ada", map[string]int{"main.go": 10, "go.mod": 2, "go.sum": 50}})
	repo.commit(gitCommit{10, "bob", map[string]int{"main.go": 4, "util.go": 7}})
	repo.commit(gitCommit{20, "ada", map[string]int{"main.go": 1, "go.sum": 5}})
	return repo
}

// monthsUntil returns the staleness on that day, if the last change was on the other one.
// A commit is made at noon, and staleness counts up to midnight.
func monthsUntil(today, lastChange int) float64 {
	return (float64(today-lastChange) - 0.5) / approxDaysPerMonth
}

// An abandoned repository gets the same metrics with and without the commits in which a bot
// updates its lock files, directly and by merges. They go on for longer than the period.
func TestReference_BotGoesOnAfterTheLastChange(t *testing.T) {
	const today = 800
	want, warnings := repoOfPeople(t).analyze(today)
	if len(warnings) != 0 || want.TotalCommits != 3 || want.RepoStalenessMonths != monthsUntil(today, 20) {
		t.Fatalf("without the bot: %+v, warnings %q", *want, warnings)
	}

	repo := repoOfPeople(t)
	for day := 100; day < today; day += 200 {
		repo.commit(gitCommit{day, "bot", map[string]int{"go.sum": 30}})
		repo.git(day, "bot", "checkout", "-q", "-b", "update")
		repo.commit(gitCommit{day + 1, "bot", map[string]int{"go.sum": 3, "web/yarn.lock": 500}})
		repo.git(day, "bot", "checkout", "-q", "main")
		repo.git(day+2, "bot", "merge", "-q", "--no-ff", "-m", "merge", "update")
		repo.git(day, "bot", "branch", "-q", "-d", "update")
	}
	got, warnings := repo.analyze(today)
	if len(warnings) != 0 {
		t.Errorf("got warnings %q, want none", warnings)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the commits of the bot count:\nwith    %+v\nwithout %+v", *got, *want)
	}
}

// What the last change is decides from which day on a repository gets stale.
func TestReference_LastChange(t *testing.T) {
	// merge makes a branch with the files on day 30 and merges it on day 40.
	merge := func(files map[string]int) func(testRepo) {
		return func(repo testRepo) {
			repo.git(30, "bot", "checkout", "-q", "-b", "branch")
			repo.commit(gitCommit{30, "bot", files})
			repo.git(40, "bot", "checkout", "-q", "main")
			repo.git(40, "bot", "merge", "-q", "--no-ff", "-m", "merge", "branch")
		}
	}
	commit := func(files map[string]int) func(testRepo) {
		return func(repo testRepo) { repo.commit(gitCommit{40, "bot", files}) }
	}
	run := func(args ...string) func(testRepo) {
		return func(repo testRepo) {
			repo.git(40, "bot", args...)
			repo.git(40, "bot", "commit", "-q", "-m", "change")
		}
	}
	// mergeNothing merges code on day 40 that the branch does not take over.
	mergeNothing := func(repo testRepo) {
		repo.git(30, "bob", "checkout", "-q", "-b", "branch")
		repo.commit(gitCommit{30, "bob", map[string]int{"util.go": 1}})
		repo.git(40, "ada", "checkout", "-q", "main")
		repo.git(40, "ada", "merge", "-q", "-s", "ours", "-m", "merge", "branch")
	}
	tests := []struct {
		name   string
		change func(testRepo)
		want   int // day of the commit that counts
	}{
		{"lock file", commit(map[string]int{"go.sum": 1}), 20},
		{"lock files", commit(map[string]int{"go.sum": 1, "web/yarn.lock": 1}), 20},
		{"lock file with special characters", commit(map[string]int{"módulo/go.sum": 1}), 20},
		{"lock file deleted", run("rm", "-q", "go.sum"), 20},
		{"lock file renamed to another one", run("mv", "go.sum", "go.work.sum"), 20},
		{"merge of a lock file", merge(map[string]int{"go.sum": 1}), 20},
		{"code", commit(map[string]int{"main.go": 1}), 40},
		{"lock file and go.mod", commit(map[string]int{"go.sum": 1, "go.mod": 1}), 40},
		{"lock file renamed to code", run("mv", "go.sum", "sums.go"), 40},
		{"mode of a file", run("update-index", "--chmod=+x", "main.go"), 40},
		{"no files", commit(nil), 40},
		{"no files, after a lock file", func(repo testRepo) {
			commit(map[string]int{"go.sum": 1})(repo)
			repo.commit(gitCommit{50, "bot", nil})
		}, 50},
		{"merge of code", merge(map[string]int{"util.go": 1}), 40},
		{"merge of a lock file and code", merge(map[string]int{"go.sum": 1, "util.go": 1}), 40},
		{"lock file after a merge of code", func(repo testRepo) {
			merge(map[string]int{"util.go": 1})(repo)
			repo.commit(gitCommit{50, "bot", map[string]int{"go.sum": 1}})
		}, 40},
		{"merge of a lock file, with a setting that hides it", func(repo testRepo) {
			repo.git(0, "bot", "config", "log.diffMerges", "remerge")
			merge(map[string]int{"go.sum": 1})(repo)
		}, 20},
		{"merge that brings in nothing", mergeNothing, 40},
		{"lock file after a merge that brings in nothing", func(repo testRepo) {
			mergeNothing(repo)
			repo.commit(gitCommit{50, "bot", map[string]int{"go.sum": 1}})
		}, 40},
		{"merge of the same lock file as before", func(repo testRepo) {
			for _, branch := range []string{"one", "two"} {
				repo.git(30, "bot", "branch", branch)
			}
			for _, branch := range []string{"one", "two"} {
				repo.git(30, "bot", "checkout", "-q", branch)
				repo.commit(gitCommit{30, "bot " + branch, map[string]int{"go.sum": 1}})
			}
			repo.git(40, "bot", "checkout", "-q", "main")
			repo.git(40, "bot", "merge", "-q", "--no-ff", "-m", "merge", "one")
			repo.git(41, "bot", "merge", "-q", "--no-ff", "-m", "merge", "two") // brings in nothing
		}, 20},
		{"merge of a lock file and of code that was taken back", func(repo testRepo) {
			repo.git(30, "bot", "checkout", "-q", "-b", "update")
			repo.commit(gitCommit{30, "bot", map[string]int{"util.go": 1}})
			repo.git(31, "bot", "revert", "--no-edit", "HEAD")
			repo.commit(gitCommit{32, "bot", map[string]int{"go.sum": 1}})
			repo.git(40, "bot", "checkout", "-q", "main")
			repo.git(40, "bot", "merge", "-q", "--no-ff", "-m", "merge", "update")
		}, 20},
		{"merge of a lock file from before the last change", func(repo testRepo) {
			repo.git(30, "bot", "branch", "update")
			repo.commit(gitCommit{35, "ada", map[string]int{"main.go": 1}})
			repo.git(30, "bot", "checkout", "-q", "update")
			repo.commit(gitCommit{30, "bot", map[string]int{"go.sum": 1}})
			repo.git(40, "bot", "checkout", "-q", "main")
			repo.git(40, "bot", "merge", "-q", "--no-ff", "-m", "merge", "update")
		}, 35},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repo := repoOfPeople(t)
			tt.change(repo)
			ref, warning := findReference(repo.dir, time.Now(), generousLimit)
			if ref == nil || warning != "" {
				t.Fatalf("reference = %v with warning %q, want a commit", ref, warning)
			}
			if !ref.date.Equal(dayDate(tt.want)) {
				t.Errorf("date = %v, want %v", ref.date.UTC(), dayDate(tt.want))
			}
		})
	}
}

// The first commit has no other to compare with. If git hides its files, it still counts.
func TestReference_FirstCommit(t *testing.T) {
	for _, showRoot := range []string{"true", "false"} {
		repo := newTestRepo(t)
		repo.git(0, "ada", "config", "log.showRoot", showRoot)
		repo.commit(gitCommit{0, "ada", map[string]int{"go.sum": 1, "main.go": 1}})
		repo.commit(gitCommit{300, "bot", map[string]int{"go.sum": 1}})
		if m, warnings := repo.analyze(360); m.RepoStalenessMonths != monthsUntil(360, 0) || len(warnings) != 0 {
			t.Errorf("showRoot=%s: staleness = %v with warnings %q, want %v",
				showRoot, m.RepoStalenessMonths, warnings, monthsUntil(360, 0))
		}
	}
}

// With nothing but lock files in the whole history there is nothing to score.
func TestReference_OnlyLockFilesInHistory(t *testing.T) {
	for _, showRoot := range []string{"true", "false"} {
		repo := newTestRepo(t)
		repo.git(0, "ada", "config", "log.showRoot", showRoot)
		repo.commit(gitCommit{0, "bot", map[string]int{"go.sum": 1}})
		repo.commit(gitCommit{10, "bot", map[string]int{"go.sum": 1}})
		m, warnings := repo.analyze(20)
		if m.Available {
			t.Errorf("metrics = %+v, want them not available", *m)
		}
		checkWarning(t, warnings, "no commit changes anything but lock files", "C5 has no score")
	}
}

// The oldest commit of a shallow clone seems to add all files. It counts only if it is HEAD.
func TestReference_ShallowClone(t *testing.T) {
	repo := repoOfPeople(t)
	repo.commit(gitCommit{300, "bot", map[string]int{"go.sum": 1}})
	repo.commit(gitCommit{310, "bot", map[string]int{"go.sum": 1}})
	tests := []struct {
		depth     int
		available bool
		last      int // day from which staleness counts
	}{
		{1, true, 310},
		{2, false, 0},
		{3, false, 0},
		{4, true, 20},
		{99, true, 20},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("depth %d", tt.depth), func(t *testing.T) {
			t.Parallel()
			clone := testRepo{t, t.TempDir()}
			clone.git(0, "ada", "clone", "-q", fmt.Sprintf("--depth=%d", tt.depth), "file://"+repo.dir, ".")
			m, warnings := clone.analyze(400)
			if m.Available != tt.available {
				t.Fatalf("metrics = %+v, want available = %v", *m, tt.available)
			}
			if !tt.available {
				checkWarning(t, warnings, "this clone is shallow", fmt.Sprintf("Commits searched: %d. C5 has no score.", tt.depth))
				return
			}
			if want := monthsUntil(400, tt.last); m.RepoStalenessMonths != want || len(warnings) != 0 {
				t.Errorf("staleness = %v with warnings %q, want %v", m.RepoStalenessMonths, warnings, want)
			}
		})
	}
}

// If the search reads nothing, the history starts at HEAD, also if there is a file called HEAD.
func TestReference_FileWithTheNameHead(t *testing.T) {
	repo := newTestRepo(t)
	repo.commit(gitCommit{0, "ada", map[string]int{"HEAD": 1}})
	a := patientAnalyzer()
	a.headTimeout = 0
	a.SetReferenceDate(dayDate(1))
	m, warnings := analyze(t, a, repo.dir)
	if m.TotalCommits != 1 {
		t.Errorf("TotalCommits = %d, want 1", m.TotalCommits)
	}
	checkWarning(t, warnings, "the date of the last commit was not read within 0 seconds")
}

// lockCommit is what git prints for a commit in which a bot updates a lock file.
func lockCommit(digit string) string {
	return fmt.Sprintf("%s %d %s\n\nM\tgo.sum\n",
		strings.Repeat(digit, gitSHAMinLength), commitTime, strings.Repeat("e", gitSHAMinLength))
}

// printing returns shell commands that print the text and then run the others.
func printing(t *testing.T, text, after string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "output")
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("cat '%s'\n%s", file, after)
}

// The search ends after some commits, and all of them change only lock files. The history
// could be read, but nobody knows from which commit on.
func TestReference_SearchEndsEarly(t *testing.T) {
	// The last path is cut short: web/yarn.lock.
	output := lockCommit("a") + lockCommit("b") + strings.Repeat("c", gitSHAMinLength) + " 1\n\nM\tgo.sum\nM\tweb/yarn.lo"

	t.Run("too slow", func(t *testing.T) {
		repo := fakeGit(t, printing(t, output, stopHere), closed, "")
		a := patientAnalyzer()
		for a.headTimeout = 250 * time.Millisecond; a.headTimeout < time.Minute; a.headTimeout *= 2 {
			m, warnings := analyze(t, a, repo)
			if m.Available && len(warnings) == 1 && strings.Contains(warnings[0], "Today's date was used") {
				continue // the fake git did not get going
			}
			if m.Available {
				t.Errorf("metrics = %+v, want them not available", *m)
			}
			checkWarning(t, warnings,
				fmt.Sprintf("the last commit that changes more than lock files was not found within %g seconds", a.headTimeout.Seconds()),
				"Commits searched: 3. C5 has no score in this run.",
				"can differ between runs")
			return
		}
		t.Fatal("the fake git did not get going")
	})
	t.Run("git fails", func(t *testing.T) {
		repo := fakeGit(t, printing(t, output, failHere), closed, "")
		m, warnings := analyze(t, patientAnalyzer(), repo)
		if m.Available {
			t.Errorf("metrics = %+v, want them not available", *m)
		}
		checkWarning(t, warnings,
			"could not be found (git log: exit status 128: fatal: unable to read 1234)",
			"Commits searched: 3. C5 has no score in this run.")
	})
}

// The search stops git as soon as it has the commit, and does not wait for the whole history.
func TestReference_StopsAtTheCommit(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "read-to-the-end")
	head := printing(t, lockCommit("b"), headDate+"\nsleep 20\ntouch '"+marker+"'")
	repo := fakeGit(t, head, closed, "")

	m, warnings := analyze(t, patientAnalyzer(), repo)
	if !m.Available || len(warnings) != 0 {
		t.Errorf("metrics = %+v with warnings %q, want metrics and no warning", *m, warnings)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("git ran to its end, although the commit was found before")
	}
}
