package pipeline

import (
	"encoding/json"
	"testing"
)

// lastYear and lastWeek are days for gitAt. Seen from lastWeek, a commit of lastYear is
// older than the period that C5 looks at.
const (
	lastYear = 1
	lastWeek = 365
)

// JSON has no NaN, so a metric that divides 0 by 0 costs the user the whole report.
// Here no commit in the analysed period changes a line.
func TestRun_JSONWithoutChangedLines(t *testing.T) {
	code := map[string]string{"pyproject.toml": "[project]\n", "a.py": "def double(x):\n    return 2 * x\n", "b.py": "LIMIT = 3\n"}
	tests := []struct {
		name   string
		files  map[string]string
		change []string // git arguments for the only change in the period; nil leaves the first commit in it
	}{
		{"empty files", map[string]string{"pyproject.toml": "", "a.py": "", "b.py": ""}, nil},
		{"pure rename", code, []string{"mv", "a.py", "c.py"}},
		{"mode change", code, []string{"update-index", "--chmod=+x", "a.py"}},
		{"control: commit without files", code, []string{"add", "."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := writeFiles(t, tt.files)
			gitAt(t, dir, lastYear, "init", "-q")
			gitAt(t, dir, lastYear, "add", ".")
			gitAt(t, dir, lastYear, "commit", "-q", "-m", "first")
			if tt.change != nil {
				gitAt(t, dir, lastWeek, tt.change...)
				gitAt(t, dir, lastWeek, "commit", "-q", "--allow-empty", "-m", "second")
			}

			got := jsonMetric(t, dir, "C5", "hotspot_concentration")
			if !got.Available || got.RawValue != 0 {
				t.Errorf("hotspot_concentration = %+v, want 0 and available", got)
			}
			if got.Evidence == nil {
				t.Error("evidence is null, want a list")
			}
		})
	}
}

// The line rate comes from a file in the scanned repository, and "NaN" is a valid number
// for the XML parser.
func TestRun_JSONWithCoverageOfNoLines(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"pyproject.toml": "[project]\n",
		"a.py":           "LIMIT = 3\n",
		"coverage.xml":   `<coverage line-rate="NaN" lines-covered="0" lines-valid="0"></coverage>`,
	})
	got := jsonMetric(t, dir, "C6", "coverage_percent")
	if !got.Available || got.RawValue != 0 || got.Score != 1 {
		t.Errorf("coverage_percent = %+v, want 0 and available, with the lowest score", got)
	}
}

// reportedMetric is a metric as a reader of the JSON output sees it.
type reportedMetric struct {
	Name      string            `json:"name"`
	RawValue  float64           `json:"raw_value"`
	Score     float64           `json:"score"`
	Available bool              `json:"available"`
	Evidence  []json.RawMessage `json:"evidence"`
}

// jsonMetric scans dir with JSON output and returns one metric of the report.
func jsonMetric(t *testing.T, dir, category, metric string) reportedMetric {
	t.Helper()
	var report struct {
		Categories []struct {
			Name      string           `json:"name"`
			SubScores []reportedMetric `json:"sub_scores"`
		} `json:"categories"`
	}
	if err := json.Unmarshal([]byte(scanOnce(t, dir, true)), &report); err != nil {
		t.Fatalf("the report is not valid JSON: %v", err)
	}
	for _, cat := range report.Categories {
		for _, m := range cat.SubScores {
			if cat.Name == category && m.Name == metric {
				return m
			}
		}
	}
	t.Fatalf("the report has no metric %s in %s", metric, category)
	return reportedMetric{}
}
