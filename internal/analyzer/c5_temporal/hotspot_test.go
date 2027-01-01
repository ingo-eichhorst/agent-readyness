package c5

import (
	"bufio"
	"strings"
	"testing"
	"time"
)

// parsed turns the numstat lines of one commit into commits, the way runGitLog does.
func parsed(numstat ...string) []commitInfo {
	header := strings.Repeat("a", gitSHAMinLength) + "|a@example.com|1700000000"
	lines := append([]string{header}, numstat...)
	commits, _ := parseGitLogOutput(bufio.NewScanner(strings.NewReader(strings.Join(lines, "\n"))))
	return commits
}

func TestHotspotConcentration(t *testing.T) {
	tests := []struct {
		name    string
		numstat []string
		want    float64
		files   int // number of hotspots
	}{
		// Controls: these never divided by 0. The parser skips binary files.
		{"no files", nil, 0, 0},
		{"binary file", []string{"-\t-\tlogo.png"}, 0, 0},
		{"one changed line", []string{"1\t0\ta.py", "0\t0\tb.py"}, 100, 1},
		{"only deleted lines", []string{"0\t3\ta.py", "0\t1\tb.py"}, 75, 1},

		// Files are listed, but all with 0 changed lines.
		{"empty files", []string{"0\t0\ta.py", "0\t0\tb.py"}, 0, 0},
		{"pure rename", []string{"0\t0\ta.py => c.py"}, 0, 0},
		{"pure rename into a folder", []string{"0\t0\t{old => new}/a.py"}, 0, 0},
		{"mode change", []string{"0\t0\ta.py"}, 0, 0},
		{"binary and empty file", []string{"-\t-\tlogo.png", "0\t0\ta.py"}, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, hotspots := calcHotspotConcentration(parsed(tt.numstat...))
			if got != tt.want { // also true when got is NaN
				t.Errorf("concentration = %v, want %v", got, tt.want)
			}
			if len(hotspots) != tt.files {
				t.Errorf("hotspots = %v, want %d", hotspots, tt.files)
			}
		})
	}
}

// The other metrics have a value too when files are listed but no line changed.
func TestC5Metrics_NoLineChanged(t *testing.T) {
	commits := parsed("0\t0\ta.py", "0\t0\tb.py")
	ref := time.Unix(commits[0].Timestamp, 0)

	if got := calcChurnRate(commits, defaultChurnWindowDays, ref); got != 0 {
		t.Errorf("churn rate = %v, want 0", got)
	}
	if got, _ := calcTemporalCoupling(commits, minCommitsForCoupling, maxFilesPerCommitCoupling); got != 0 {
		t.Errorf("temporal coupling = %v, want 0", got)
	}
	if got := calcAuthorFragmentation(commits, defaultChurnWindowDays, ref); got != 1 {
		t.Errorf("author fragmentation = %v, want 1", got)
	}
	if got := calcCommitStability(commits); got != defaultStabilityDays {
		t.Errorf("commit stability = %v, want %v", got, defaultStabilityDays)
	}
}
