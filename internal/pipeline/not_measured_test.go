package pipeline

import (
	"bytes"
	"encoding/json"
	"io"
	"regexp"
	"strings"
	"testing"
)

// goOnlyMetrics are the metrics that ARS measures in Go only, by category.
var goOnlyMetrics = map[string][]string{
	"C1": {"afferent_coupling_avg", "efferent_coupling_avg"},
	"C3": {"import_complexity_avg"},
}

var (
	goPart = map[string]string{
		"go.mod":     "module example.com/app\n\ngo 1.25\n",
		"main.go":    "package main\n\nimport \"example.com/app/db\"\n\nfunc main() { db.Open() }\n",
		"db/open.go": "package db\n\nfunc Open() {}\n",
	}
	pythonPart = map[string]string{
		"pyproject.toml": "", "pkg/__init__.py": "",
		"pkg/a.py": "from pkg.b import g\n\n\ndef f():\n    return g()\n",
		"pkg/b.py": "def g():\n    return 1\n",
	}
	typescriptPart = map[string]string{
		"tsconfig.json": "{}",
		"src/a.ts":      "import { g } from './b'\n\nexport const f = () => g()\n",
		"src/b.ts":      "export const g = () => 1\n",
	}
)

func joined(parts ...map[string]string) map[string]string {
	all := make(map[string]string)
	for _, part := range parts {
		for name, content := range part {
			all[name] = content
		}
	}
	return all
}

// scanGoOnly scans root with JSON output and returns the metrics in goOnlyMetrics. With
// brokenGo, the Go packages cannot be loaded.
func scanGoOnly(t *testing.T, root string, brokenGo bool) map[string]reportedMetric {
	t.Helper()
	var out bytes.Buffer
	p := New(&out, false, nil, 0, true, nil)
	p.DisableLLM()
	p.SetStatusWriter(io.Discard)
	if brokenGo {
		p.parser = brokenParser{"no go command"}
	}
	if err := p.Run(root); err != nil {
		t.Fatalf("Run: %v", err)
	}
	var report struct {
		Categories []struct {
			Name      string           `json:"name"`
			SubScores []reportedMetric `json:"sub_scores"`
		} `json:"categories"`
		Recommendations []struct {
			MetricName string `json:"metric_name"`
		} `json:"recommendations"`
	}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("the report is not valid JSON: %v", err)
	}
	found := make(map[string]reportedMetric)
	for _, category := range report.Categories {
		for _, name := range goOnlyMetrics[category.Name] {
			for _, metric := range category.SubScores {
				if metric.Name == name {
					found[name] = metric
				}
			}
		}
	}
	if len(found) != 3 {
		t.Fatalf("found %d of 3 metrics: %v", len(found), found)
	}
	for _, rec := range report.Recommendations {
		if metric, ok := found[rec.MetricName]; ok && !metric.Available {
			t.Errorf("%s is not available, but there is a recommendation for it", rec.MetricName)
		}
	}
	return found
}

// TestRun_GoOnlyMetricsInJSON checks when coupling and import complexity are available, and
// that in a mixed project they stand for the Go part.
func TestRun_GoOnlyMetricsInJSON(t *testing.T) {
	tests := []struct {
		name      string
		files     map[string]string
		brokenGo  bool
		available bool
	}{
		{"Python", pythonPart, false, false},
		{"TypeScript", typescriptPart, false, false},
		// C1 is capped here. A recommendation counts as useful if it beats the cap, even for
		// a metric without a value, so only its availability can keep it out.
		{"Python with large files", map[string]string{"pyproject.toml": "", "big.py": strings.Repeat("x = 1\n", 1200)}, false, false},
		{"Go", goPart, false, true},
		{"Go and Python", joined(goPart, pythonPart), false, true},
		{"Go that cannot be loaded and Python", joined(goPart, pythonPart), true, false},
	}
	// main imports db: one import among two packages, with one path segment below the module.
	goValues := map[string]float64{"afferent_coupling_avg": 0.5, "efferent_coupling_avg": 0.5, "import_complexity_avg": 1}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for name, metric := range scanGoOnly(t, writeFiles(t, tt.files), tt.brokenGo) {
				if metric.Available != tt.available {
					t.Errorf("%s: available = %v, want %v", name, metric.Available, tt.available)
				}
				if metric.Evidence == nil {
					t.Errorf("%s: evidence is null, want a list", name)
				}
				if tt.available && metric.RawValue != goValues[name] {
					t.Errorf("%s = %v, want %v", name, metric.RawValue, goValues[name])
				}
				if !tt.available && (metric.Score != 0 || len(metric.Evidence) != 0) {
					t.Errorf("%s = %+v, want no score and no evidence", name, metric)
				}
			}
		})
	}
}

// TestRun_GoOnlyMetricsInReports checks that the terminal and the page say "n/a" for a
// Python project and never show a number.
func TestRun_GoOnlyMetricsInReports(t *testing.T) {
	text, page := scanReports(t, writeFiles(t, pythonPart), "", true)
	for _, label := range []string{"Afferent coupling", "Efferent coupling", "Import complexity"} {
		if !regexp.MustCompile(label + `: +n/a +\(\d+%, excluded\)\n`).MatchString(text) {
			t.Errorf("the terminal does not say that %s is not available:\n%s", label, text)
		}
	}
	for _, metrics := range goOnlyMetrics {
		for _, name := range metrics {
			_, row, _ := strings.Cut(page, `data-metric="`+name+`"`)
			row, details, _ := strings.Cut(row, `data-for="`+name+`"`)
			if !strings.Contains(row, "<td>n/a</td>") || !strings.Contains(row, `<td class="score-cell">n/a</td>`) {
				t.Errorf("%s: value and score are not n/a in the page:\n%s", name, row)
			}
			details, _, _ = strings.Cut(details, "</tr>\n                    <tr")
			if !strings.Contains(details, "Not available: this metric was not measured") ||
				strings.Contains(details, "Current value:") || strings.Contains(details, "trace-current-band") {
				t.Errorf("%s: the trace in the page shows a value:\n%s", name, details)
			}
			if strings.Contains(page, `id="prompt-`+name+`"`) {
				t.Errorf("%s: the page has an improvement prompt", name)
			}
			if !strings.Contains(details, "Measured for Go only.") {
				t.Errorf("%s: the description does not say that only Go is measured", name)
			}
		}
	}
}
