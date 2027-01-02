//go:build benchmark

package benchmark

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The names start with TestBenchmarkRepos so that the documented command
// (-run TestBenchmarkRepos) runs these tests too. None of them uses the network.

// newOrigin creates a git repo with one commit of 2020-01-01 on branch main,
// tagged v1.0.0, and returns its path and the SHA of the commit.
func newOrigin(t *testing.T) (dir, sha string) {
	t.Helper()
	dir = t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.py"), []byte("def hi():\n    return 1\n"), 0644); err != nil {
		t.Fatal(err)
	}
	const date = "2020-01-01T00:00:00Z"
	for _, args := range [][]string{
		{"init", "-q"},
		{"checkout", "-q", "-b", "main"},
		{"add", "."},
		{"-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "first"},
		{"-c", "tag.gpgsign=false", "tag", "v1.0.0"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return dir, headOf(t, dir)
}

func headOf(t *testing.T, dir string) string {
	t.Helper()
	out, err := runGit(dir, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(out)
}

func TestBenchmarkReposPins(t *testing.T) {
	origin, sha := newOrigin(t)

	tests := []struct {
		name   string
		commit string
		ok     bool
	}{
		{"tag", "v1.0.0", true},
		{"full SHA", sha, true},
		{"unknown tag", "v9.9.9", false},
		{"unknown SHA", strings.Repeat("0123", 10), false},
		{"branch", "main", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reposDir := t.TempDir()
			good := BenchmarkRepo{Name: "good-repo", Language: "python", URL: origin, Commit: sha}
			repo := BenchmarkRepo{Name: "some-repo", Language: "python", URL: origin, Commit: tt.commit}

			err := cloneRepos([]BenchmarkRepo{good, repo}, reposDir)
			if tt.ok {
				if err != nil {
					t.Fatalf("cloneRepos: %v", err)
				}
				if got := headOf(t, filepath.Join(reposDir, "python", "some-repo")); got != sha {
					t.Errorf("HEAD = %s, want %s", got, sha)
				}
				return
			}
			if err == nil {
				t.Fatalf("cloneRepos accepted %q", tt.commit)
			}
			if !strings.Contains(err.Error(), "some-repo") || strings.Contains(err.Error(), "good-repo") {
				t.Errorf("error should name some-repo and only that: %v", err)
			}
		})
	}
}

// A checkout from an earlier run must not make a bad pin pass.
func TestBenchmarkReposPinsWithLeftoverCheckout(t *testing.T) {
	origin, sha := newOrigin(t)
	for _, commit := range []string{"v9.9.9", "main", "HEAD", sha[:7]} {
		t.Run(commit, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "some-repo")
			if err := ensureRepo(dir, origin, sha); err != nil {
				t.Fatal(err)
			}
			if err := ensureRepo(dir, origin, commit); err == nil {
				t.Errorf("ensureRepo accepted %q", commit)
			}
		})
	}
}

// A checkout at the pinned commit is kept: the second call has no remote to ask.
func TestBenchmarkReposKeepsPinnedCheckout(t *testing.T) {
	origin, sha := newOrigin(t)
	if _, err := runGit(origin, "-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "tag.gpgsign=false",
		"tag", "-a", "-m", "second", "v2.0.0"); err != nil {
		t.Fatal(err)
	}
	for name, commit := range map[string]string{"full SHA": sha, "lightweight tag": "v1.0.0", "annotated tag": "v2.0.0"} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "some-repo")
			if err := ensureRepo(dir, origin, commit); err != nil {
				t.Fatal(err)
			}
			if got := headOf(t, dir); got != sha {
				t.Errorf("HEAD = %s, want %s", got, sha)
			}
			if err := ensureRepo(dir, filepath.Join(t.TempDir(), "gone"), commit); err != nil {
				t.Errorf("ensureRepo fetched again: %v", err)
			}
		})
	}
}

func TestBenchmarkReposConfig(t *testing.T) {
	if _, err := loadConfig("benchmark.yaml"); err != nil {
		t.Errorf("benchmark.yaml: %v", err)
	}

	tests := []struct {
		name, yaml, want string
	}{
		{"no reference date", "repos:\n  - name: a\n    commit: v1\n", "reference_date"},
		{"no commit", "reference_date: 2027-01-01\nrepos:\n  - name: a\n", "a: commit"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "benchmark.yaml")
			if err := os.WriteFile(path, []byte(tt.yaml), 0644); err != nil {
				t.Fatal(err)
			}
			_, err := loadConfig(path)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("loadConfig error = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

// The scan has to hand the reference date to C5: the same repo is fresh on the day
// of its commit and stale ten years later, whatever the day of the run is.
func TestBenchmarkReposReferenceDate(t *testing.T) {
	dir, _ := newOrigin(t)
	c5On := func(year int) float64 {
		t.Helper()
		g, err := scanRepo(dir, time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range g.Categories {
			if c.Name == "C5" {
				return c.Score
			}
		}
		t.Fatal("no C5 score")
		return 0
	}

	fresh, stale := c5On(2020), c5On(2030)
	// Comparing with < is not enough. On the wall clock the second scan is a little
	// later than the first, so its score is a tiny bit lower.
	if stale > fresh/2 {
		t.Errorf("C5 = %.2f in 2020 and %.2f in 2030, want less than half", fresh, stale)
	}
}

// A Go repo without a go.mod loads from any folder, with the same scores.
func TestBenchmarkReposWithoutGoMod(t *testing.T) {
	repo := BenchmarkRepo{Name: "some-repo", Language: "go", ReferenceDate: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)}
	var scores []*GoldenFile
	for _, folder := range []string{".", filepath.Join("a", "b", "c")} {
		reposDir := filepath.Join(t.TempDir(), folder)
		sub := filepath.Join(reposDir, "go", "some-repo", "sub")
		if err := os.MkdirAll(sub, 0755); err != nil {
			t.Fatal(err)
		}
		for file, code := range map[string]string{
			filepath.Join(sub, "..", "a.go"): "package some\n\nfunc One() int { return 1 }\n",
			filepath.Join(sub, "b.go"):       "package sub\n\nfunc Two() int { return 2 }\n",
		} {
			if err := os.WriteFile(file, []byte(code), 0644); err != nil {
				t.Fatal(err)
			}
		}
		scored, err := scanCheckout(repo, reposDir)
		if err != nil {
			t.Fatal(err)
		}
		scores = append(scores, scored)
	}
	if !reflect.DeepEqual(scores[0], scores[1]) {
		t.Errorf("scores differ by folder: %+v and %+v", scores[0], scores[1])
	}
}

// A repo without its own date gets the one for all.
func TestBenchmarkReposDatePerRepo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "benchmark.yaml")
	config := "reference_date: 2027-01-01\nrepos:\n  - name: own\n    commit: v1\n    reference_date: 2025-02-16\n  - name: shared\n    commit: v1\n"
	if err := os.WriteFile(path, []byte(config), 0644); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"2025-02-16", "2027-01-01"} {
		if got := cfg.Repos[i].ReferenceDate.Format(time.DateOnly); got != want {
			t.Errorf("%s: reference date %s, want %s", cfg.Repos[i].Name, got, want)
		}
	}
}

func TestBenchmarkReposRange(t *testing.T) {
	repo := BenchmarkRepo{Name: "a", ExpectedScoreRange: [2]float64{8.5, 10}}
	for score, ok := range map[float64]bool{8.49: false, 8.5: true, 10: true, 10.01: false} {
		if err := checkRange(repo, score); (err == nil) != ok {
			t.Errorf("checkRange(%g) = %v, want ok %t", score, err, ok)
		}
	}
}
