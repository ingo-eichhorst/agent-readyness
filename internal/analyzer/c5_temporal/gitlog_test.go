package c5

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// Commands for the fake git.
const (
	stopHere = "exec sleep 60" // exec: the limit kills the sleep, not a shell around it
	failHere = "echo 'warning: first line' >&2; echo 'fatal: unable to read 1234' >&2; exit 128"
)

// Output of the fake git. The commits lie in the time window of a scan today.
var (
	commitTime = time.Now().Add(-24 * time.Hour).Unix()
	headDate   = fmt.Sprintf("printf '%s %d %s\\n\\nM\\tmain.go\\n'",
		strings.Repeat("a", gitSHAMinLength), commitTime, strings.Repeat("e", gitSHAMinLength))
	closed = commitHeader("a") + "3\t1\tmain.go\n2\t0\tutil.go\n\n"
	open   = commitHeader("b") + "5\t5\tmain.go\n7\t0\tsrc/hal" // stops inside src/half.go
)

// commitHeader returns the line that starts a commit. Its hash repeats the digit.
func commitHeader(digit string) string {
	return fmt.Sprintf("%s|dev@example.com|%d\n", strings.Repeat(digit, gitSHAMinLength), commitTime)
}

// generousLimit is for tests that do not test a limit. No busy machine needs that long to
// start git, and one that hangs is stopped, so that the test fails with its own message.
const generousLimit = 2 * time.Minute

// patientAnalyzer returns an analyzer that a busy machine does not stop.
func patientAnalyzer() *C5Analyzer {
	a := NewC5Analyzer()
	a.logTimeout, a.headTimeout = generousLimit, generousLimit
	return a
}

// fakeGit puts a git in front of the real one. It runs the shell commands in head when
// it is asked for the commit to count from (see referenceCommand). Asked for the history, it
// prints output and then runs the commands in after. The returned directory looks like a repository.
func fakeGit(t *testing.T, head, output, after string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake git is a shell script")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "history"), []byte(output), 0o644); err != nil {
		t.Fatal(err)
	}
	script := fmt.Sprintf("#!/bin/sh\nif [ \"$1\" = -c ]; then\n%s\nexit\nfi\ncat '%s/history'\n%s\n", head, bin, after)
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return repo
}

// analyze returns the C5 metrics and the warnings of a scan.
func analyze(t *testing.T, a *C5Analyzer, repo string) (*types.C5Metrics, []string) {
	t.Helper()
	result, err := a.Analyze(makeTarget(repo))
	if err != nil {
		t.Fatalf("Analyze returned error: %v", err)
	}
	return result.Metrics["c5"].(*types.C5Metrics), result.Warnings
}

// checkWarning fails unless there is exactly one warning and it has all the parts.
func checkWarning(t *testing.T, warnings []string, parts ...string) {
	t.Helper()
	if len(warnings) != 1 {
		t.Fatalf("got %d warnings, want 1: %q", len(warnings), warnings)
	}
	for _, part := range parts {
		if !strings.Contains(warnings[0], part) {
			t.Errorf("warning is missing %q, got: %s", part, warnings[0])
		}
	}
}

// analyzeCutOff scans with a short limit for the history. On a busy machine the fake git can
// need longer than that just to start. Then the scan is repeated with more time, until
// gotGoing reports that the fake git did what the test needs.
func analyzeCutOff(t *testing.T, a *C5Analyzer, repo string, gotGoing func(*types.C5Metrics) bool) (*types.C5Metrics, []string) {
	t.Helper()
	for a.logTimeout = 250 * time.Millisecond; a.logTimeout < time.Minute; a.logTimeout *= 2 {
		if m, warnings := analyze(t, a, repo); gotGoing(m) {
			return m, warnings
		}
	}
	t.Fatalf("the fake git did not get going within %v", a.logTimeout/2)
	return nil, nil
}

// checkOnlyClosedCommit fails if a file of the open commit was counted.
func checkOnlyClosedCommit(t *testing.T, m *types.C5Metrics) {
	t.Helper()
	if m.TotalCommits != 1 {
		t.Errorf("TotalCommits = %d, want 1", m.TotalCommits)
	}
	if m.ChurnRate != 6 {
		t.Errorf("ChurnRate = %v, want 6 from the first commit alone", m.ChurnRate)
	}
	for _, hotspot := range m.TopHotspots {
		if hotspot.Path != "main.go" && hotspot.Path != "util.go" {
			t.Errorf("hotspot %q is no file of the first commit", hotspot.Path)
		}
	}
}

func TestC5Analyzer_HistoryCutOff(t *testing.T) {
	repo := fakeGit(t, headDate, closed+open, stopHere)
	a := patientAnalyzer()

	m, warnings := analyzeCutOff(t, a, repo, func(m *types.C5Metrics) bool { return m.Available })
	checkOnlyClosedCommit(t, m)
	checkWarning(t, warnings,
		fmt.Sprintf("git history was not read completely within %g seconds", a.logTimeout.Seconds()),
		"Commits used: 1.",
		"The C5 score, and so the composite score, can differ between runs")
}

func TestC5Analyzer_HistoryCutOffBeforeFirstCommit(t *testing.T) {
	repo := fakeGit(t, headDate, "", stopHere)
	a := patientAnalyzer()
	a.logTimeout = 50 * time.Millisecond

	m, warnings := analyze(t, a, repo)
	if m.Available {
		t.Error("Available should be false without commits")
	}
	checkWarning(t, warnings, "within 0.05 seconds", "Commits used: 0. C5 has no score in this run.")
}

// In a partial clone git log starts git fetch. That process survives and keeps the
// pipes open when the limit stops git log, but the scan must not wait for it. So the
// helper must still run when the scan is done, however long that took.
func TestC5Analyzer_HistoryCutOffWithSurvivingHelper(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "helper")
	repo := fakeGit(t, headDate, "", fmt.Sprintf("sh -c 'echo $$ > \"%s\"; exec sleep 120'\n:", pidFile))
	a := patientAnalyzer()

	var helper int
	_, warnings := analyzeCutOff(t, a, repo, func(*types.C5Metrics) bool {
		pid, err := os.ReadFile(pidFile)
		if err == nil {
			helper, err = strconv.Atoi(strings.TrimSpace(string(pid)))
		}
		return err == nil
	})
	process, err := os.FindProcess(helper)
	if err != nil {
		t.Fatal(err)
	}
	if err := process.Kill(); err != nil {
		t.Errorf("the scan waited until the helper was done (%v)", err)
	}
	checkWarning(t, warnings, fmt.Sprintf("within %g seconds", a.logTimeout.Seconds()))
}

func TestC5Analyzer_HistoryFailsAfterSomeCommits(t *testing.T) {
	repo := fakeGit(t, headDate, closed+open, failHere)

	m, warnings := analyze(t, patientAnalyzer(), repo)
	checkOnlyClosedCommit(t, m)
	checkWarning(t, warnings,
		"git history was not read completely",
		"(git log: exit status 128: fatal: unable to read 1234)",
		"Commits used: 1.")
}

// Without one complete commit there is nothing to score, so C5 reports an error.
func TestC5Analyzer_HistoryFailsInFirstCommit(t *testing.T) {
	repo := fakeGit(t, headDate, open, failHere)

	_, err := patientAnalyzer().Analyze(makeTarget(repo))
	if err == nil || !strings.Contains(err.Error(), "fatal: unable to read 1234") {
		t.Errorf("error = %v, want the reason from git", err)
	}
}

// The parser gives up on a line that is too long, although git itself succeeds.
func TestC5Analyzer_HistoryHasUnreadableLine(t *testing.T) {
	longLine := "1\t1\t" + strings.Repeat("x", 1<<20) + "\n"
	repo := fakeGit(t, headDate, closed+commitHeader("b")+longLine, "")

	m, warnings := analyze(t, patientAnalyzer(), repo)
	checkOnlyClosedCommit(t, m)
	checkWarning(t, warnings, "(git log: bufio.Scanner: token too long)", "Commits used: 1.")
}

func TestC5Analyzer_HeadDateFallback(t *testing.T) {
	tests := []struct {
		name  string
		head  string
		limit time.Duration
		want  string
	}{
		{"too slow", stopHere, 50 * time.Millisecond, "was not read within 0.05 seconds"},
		{"git fails", failHere, generousLimit, "could not be read (exit status 128: fatal: unable to read 1234)"},
		{"no date", strings.Replace(headDate, fmt.Sprint(commitTime), "soon", 1), generousLimit,
			`could not be read (strconv.ParseInt: parsing "soon"`},
		{"no commit", "echo soon", generousLimit, "could not be read (git log shows no commit)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := fakeGit(t, tt.head, closed, "")
			a := patientAnalyzer()
			a.headTimeout = tt.limit

			m, warnings := analyze(t, a, repo)
			if !m.Available {
				t.Error("Available should be true, the history was read")
			}
			checkWarning(t, warnings,
				"the date of the last commit "+tt.want,
				"Today's date was used",
				"The C5 score, and so the composite score, can differ between runs")
		})
	}
}

// A scan that reads everything keeps the last commit, which no blank line closes.
func TestC5Analyzer_NoWarningInNormalScan(t *testing.T) {
	t.Run("real git", func(t *testing.T) {
		m, warnings := analyze(t, patientAnalyzer(), initRepo(t, time.Now()))
		if m.TotalCommits != 1 {
			t.Errorf("TotalCommits = %d, want 1", m.TotalCommits)
		}
		if len(warnings) != 0 {
			t.Errorf("got warnings %q, want none", warnings)
		}
	})
	for name, after := range map[string]string{
		"message on stderr":   "echo 'warning: harmless' >&2",
		"helper holds stderr": "sleep 5 >/dev/null &",
	} {
		t.Run(name, func(t *testing.T) {
			repo := fakeGit(t, headDate, closed+commitHeader("b")+"5\t5\tmain.go\n", after)
			m, warnings := analyze(t, patientAnalyzer(), repo)
			if m.TotalCommits != 2 {
				t.Errorf("TotalCommits = %d, want 2", m.TotalCommits)
			}
			if len(warnings) != 0 {
				t.Errorf("got warnings %q, want none", warnings)
			}
		})
	}
}

// The limits that users get, and that the warnings name.
func TestNewC5Analyzer_Limits(t *testing.T) {
	a := NewC5Analyzer()
	if a.logTimeout != 25*time.Second || a.headTimeout != 5*time.Second {
		t.Errorf("limits = %v and %v, want 25s and 5s", a.logTimeout, a.headTimeout)
	}
}
