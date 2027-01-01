package pipeline

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

const cyclesMetric = "modules_in_cycles_pct"

var (
	pythonCycle = map[string]string{
		"pyproject.toml": "", "pkg/__init__.py": "",
		"pkg/a.py": "from .b import g\n", "pkg/b.py": "from .a import f\n", "pkg/c.py": "from .a import f\n",
		"tests/test_a.py": "from pkg.a import f\n\n\ndef test_f():\n    assert f() == 1\n",
	}
	typescriptCycle = map[string]string{
		"tsconfig.json": "{}",
		"src/a.ts":      "import './b'\n", "src/b.ts": "import './c'\n", "src/c.ts": "import './a'\n",
		"src/d.ts": "import './a'\n", "src/e.ts": "export const e = 1\n", "src/f.ts": "export const f = 1\n",
		"src/a.test.ts": "import './a'\n",
	}
	// Two types that use each other. The Go compiler allows it within a package.
	goTypeCycle = map[string]string{
		"go.mod":     "module example.com/app\n\ngo 1.25\n",
		"main.go":    "package main\n\nimport \"example.com/app/db\"\n\nfunc main() { db.Open() }\n",
		"db/open.go": "package db\n\ntype conn struct{ pool *pool }\n\ntype pool struct{ conns []conn }\n\nfunc Open() *pool { return nil }\n",
	}
)

// shareOfClasses scans root and returns the raw value of criterion 2.2.1 of the MMI.
func shareOfClasses(t *testing.T, root string) float64 {
	t.Helper()
	_, mmi := scanMMI(t, root)
	var index struct {
		Sections []struct {
			Criteria []struct {
				ID  string   `json:"id"`
				Raw *float64 `json:"raw"`
			} `json:"criteria"`
		} `json:"sections"`
	}
	if err := json.Unmarshal([]byte(mmi), &index); err != nil {
		t.Fatal(err)
	}
	for _, section := range index.Sections {
		for _, criterion := range section.Criteria {
			if criterion.ID == "2.2.1" && criterion.Raw != nil {
				return *criterion.Raw
			}
		}
	}
	t.Fatalf("2.2.1 has no raw value:\n%s", mmi)
	return 0
}

// TestRun_ModulesInCycles checks the metric in the JSON output, and how it relates to the
// share of classes in cycles (2.2.1). Both are the same for Python and TypeScript, where a
// file stands for a class. In Go a module is a package and a class a named type.
func TestRun_ModulesInCycles(t *testing.T) {
	for _, tt := range []struct {
		name       string
		files      map[string]string
		share      float64
		evidence   []string
		sameAsMMI  bool
		classShare float64
	}{
		{"Python", pythonCycle, 50, []string{"2 of 4 modules depend on each other: pkg/a.py, pkg/b.py"}, true, 50},
		{"TypeScript", typescriptCycle, 50, []string{"3 of 6 modules depend on each other: src/a.ts, src/b.ts, src/c.ts"}, true, 50},
		{"Python and TypeScript", joined(pythonCycle, typescriptCycle), 50,
			[]string{"2 of 10 modules depend on each other: pkg/a.py, pkg/b.py", "3 of 10 modules depend on each other: src/a.ts, src/b.ts, src/c.ts"}, true, 50},
		{"Go", goTypeCycle, 0, nil, false, 100},
		// Two Go packages and four Python files.
		{"Go and Python", joined(goTypeCycle, pythonCycle), 100. * 2 / 6, []string{"2 of 6 modules depend on each other: pkg/a.py, pkg/b.py"}, false, 100. * 4 / 6},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := writeFiles(t, tt.files)
			got := jsonMetric(t, root, "C3", cyclesMetric)
			if !got.Available || got.RawValue != tt.share {
				t.Errorf("%s = %+v, want %v", cyclesMetric, got, tt.share)
			}
			if got.Evidence == nil || len(got.Evidence) != len(tt.evidence) {
				t.Fatalf("evidence = %s, want a list of %d groups", got.Evidence, len(tt.evidence))
			}
			for i, want := range tt.evidence {
				if !bytes.Contains(got.Evidence[i], []byte(want)) {
					t.Errorf("evidence %d = %s, want it to contain %q", i, got.Evidence[i], want)
				}
			}
			classShare := shareOfClasses(t, root)
			if classShare != tt.classShare || (classShare == got.RawValue) != tt.sameAsMMI {
				t.Errorf("2.2.1 = %v, want %v, and %v for %s", classShare, tt.classShare, tt.share, cyclesMetric)
			}
		})
	}
}

// Code without a single module has no share. That must not look like a perfect score.
func TestRun_ModulesInCyclesWithoutModules(t *testing.T) {
	root := writeFiles(t, map[string]string{
		"pyproject.toml": "", "tests/test_a.py": "def test_f():\n    assert True\n",
	})
	if got := jsonMetric(t, root, "C3", cyclesMetric); got.Available || got.Score != 0 || got.Evidence == nil || len(got.Evidence) != 0 {
		t.Errorf("%s = %+v, want not available and an empty list as evidence", cyclesMetric, got)
	}
}

// TestRun_ModulesInCyclesInReports checks that the reports show the numbers behind the share.
func TestRun_ModulesInCyclesInReports(t *testing.T) {
	text, page := scanReports(t, writeFiles(t, pythonCycle), "", true)
	for _, want := range []string{"Modules in cycles:   50.0% (2 of 4)", "1. 2 modules: pkg/a.py, pkg/b.py"} {
		if !strings.Contains(text, want) {
			t.Errorf("the terminal misses %q:\n%s", want, text)
		}
	}
	_, row, _ := strings.Cut(page, `data-metric="`+cyclesMetric+`"`)
	row, _, _ = strings.Cut(row, `data-for="`+cyclesMetric+`"`)
	if !strings.Contains(row, "<td>50.0%</td>") {
		t.Errorf("the page does not show the share as a percentage:\n%s", row)
	}
	for _, want := range []string{"2 of 4 modules depend on each other: pkg/a.py, pkg/b.py", "criterion 2.2.1 of the MMI by Carola Lilienthal"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page misses %q", want)
		}
	}
}
