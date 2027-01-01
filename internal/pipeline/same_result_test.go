package pipeline

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

const sameResultRuns = 20

// gitLimit replaces the limits of C5. A busy machine can reach those, and then the scan
// uses today's date or a part of the history, which differs from the other runs.
const gitLimit = 2 * time.Minute

// The same files give the same bytes in every run. The fixtures are full of ties
// (blocks of the same length, files with the same history), because a tie is where
// an order that comes from a map shows.
func TestRun_SameResultInEveryRun(t *testing.T) {
	for _, fixture := range []string{"python-typescript", "go"} {
		dir := repoWithTies(t, filepath.Join("..", "..", "testdata", "same-result", fixture))
		for _, format := range []string{"json", "terminal"} {
			t.Run(fixture+"/"+format, func(t *testing.T) {
				t.Parallel()
				first := scanOnce(t, dir, format == "json")
				if !strings.Contains(first, "pricing") && !strings.Contains(first, "example.com/shop") {
					t.Fatalf("the output names no file of the fixture:\n%s", first)
				}
				for run := 2; run <= sameResultRuns; run++ {
					if got := scanOnce(t, dir, format == "json"); got != first {
						t.Fatalf("run %d differs from run 1:\n%s", run, firstDifference(first, got))
					}
				}
			})
		}
	}
}

// The limit must reach both git commands of C5. None of them can start with a limit of 0.
func TestSetGitLimit(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.py": "x = 1\n"})
	gitAt(t, dir, 1, "init", "-q")
	gitAt(t, dir, 1, "add", ".")
	gitAt(t, dir, 1, "commit", "-q", "-m", "first")

	var status bytes.Buffer
	p := New(io.Discard, false, nil, 0, true, nil)
	p.DisableLLM()
	p.SetStatusWriter(&status)
	p.SetGitLimit(0)
	if err := p.Run(dir); err != nil {
		t.Fatalf("Run: %v", err)
	}
	for _, want := range []string{
		"the date of the last commit was not read within 0 seconds",
		"the git history was not read completely within 0 seconds",
	} {
		if !strings.Contains(status.String(), want) {
			t.Errorf("missing %q in:\n%s", want, status.String())
		}
	}
}

// scanOnce runs the whole pipeline without LLM and returns what it prints. The
// terminal output is the verbose one, which contains the normal one. The reference
// date keeps a run over midnight from failing the test.
func scanOnce(t *testing.T, dir string, jsonOutput bool) string {
	t.Helper()
	var out bytes.Buffer
	p := New(&out, !jsonOutput, nil, 0, jsonOutput, nil)
	p.DisableLLM()
	p.SetReferenceDate(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))
	p.SetGitLimit(gitLimit)
	if err := p.Run(dir); err != nil {
		t.Fatalf("Run: %v", err)
	}
	return out.String()
}

// repoWithTies copies a fixture into a new git repository and changes all its source
// files in each of six commits, so that C5 finds many pairs and hotspots of equal rank.
func repoWithTies(t *testing.T, fixture string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "shop")
	if err := os.CopyFS(dir, os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	gitAt(t, dir, 1, "init", "-q")
	for day := 1; day <= 6; day++ {
		appendComment(t, dir, fmt.Sprintf("revision %d", day))
		gitAt(t, dir, day, "add", ".")
		gitAt(t, dir, day, "commit", "-q", "-m", "change everything")
	}
	return dir
}

// appendComment adds a comment line to every source file below dir.
func appendComment(t *testing.T, dir, text string) {
	t.Helper()
	markers := map[string]string{".go": "//", ".py": "#", ".ts": "//"}
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		marker, isSource := markers[filepath.Ext(path)]
		if err != nil || entry.IsDir() || !isSource {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(path, fmt.Appendf(content, "%s %s\n", marker, text), 0644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// gitAt runs git in dir as if it were the given day of January 2020. It drops GIT_DIR
// and the like, which a git hook sets and which would lead to another repository.
func gitAt(t *testing.T, dir string, day int, args ...string) {
	t.Helper()
	date := time.Date(2020, 1, day, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
	cmd := exec.Command("git", append([]string{
		"-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false",
	}, args...)...)
	cmd.Dir = dir
	env := slices.DeleteFunc(os.Environ(), func(variable string) bool {
		return strings.HasPrefix(variable, "GIT_")
	})
	cmd.Env = append(env, "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// firstDifference returns the first line in which two outputs differ.
func firstDifference(a, b string) string {
	linesA, linesB := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := range min(len(linesA), len(linesB)) {
		if linesA[i] != linesB[i] {
			return fmt.Sprintf("line %d\n  run 1: %s\n  now:   %s", i+1, linesA[i], linesB[i])
		}
	}
	return fmt.Sprintf("%d lines and %d lines", len(linesA), len(linesB))
}

// failingAnalyzer fails after a delay.
type failingAnalyzer struct {
	name  string
	delay time.Duration
}

func (f *failingAnalyzer) Name() string { return f.name }

func (f *failingAnalyzer) Analyze(_ []*types.AnalysisTarget) (*types.AnalysisResult, error) {
	time.Sleep(f.delay)
	return nil, errors.New("test error")
}

// In text mode the warnings are part of the output, so they must not come in the
// order in which the analyzers happen to finish.
func TestRunAnalyzers_WarningsKeepAnalyzerOrder(t *testing.T) {
	var out bytes.Buffer
	p := New(&out, false, nil, 0, false, nil)
	p.analyzers = []analyzerIface{
		&failingAnalyzer{name: "slow", delay: 100 * time.Millisecond},
		&failingAnalyzer{name: "fast"},
	}
	p.runAnalyzers(nil)

	want := "Warning: slow analyzer error: test error\nWarning: fast analyzer error: test error\n"
	if out.String() != want {
		t.Errorf("got:\n%swant:\n%s", out.String(), want)
	}
}
