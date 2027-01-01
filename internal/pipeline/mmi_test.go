package pipeline

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// scanMMI scans a folder like "ars scan --json --no-llm" and returns the composite score
// and the bytes of the mmi object.
func scanMMI(t *testing.T, root string) (composite float64, mmi string) {
	t.Helper()
	var out bytes.Buffer
	p := New(&out, false, nil, 0, true, nil)
	p.DisableLLM()
	if err := p.Run(root); err != nil {
		t.Fatalf("Run: %v", err)
	}
	var report struct {
		Composite float64         `json:"composite_score"`
		MMI       json.RawMessage `json:"mmi"`
	}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	return report.Composite, string(report.MMI)
}

func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// TestRun_MMIInJSON scans a small Go module from end to end. Paths must be relative to
// the scanned folder, and the numbers must come from both C1 and C3.
func TestRun_MMIInJSON(t *testing.T) {
	long := "package app\n\ntype A struct{ b *B }\n\ntype B struct{ a *A }\n\nfunc (a *A) Long() {\n"
	for range 58 {
		long += "\t_ = a\n"
	}
	root := writeFiles(t, map[string]string{
		"go.mod":        "module example.com/app\n\ngo 1.25\n",
		"app/a.go":      long + "}\n",
		"app/a_test.go": "package app\n\ntype inTest struct{ a A }\n",
	})
	composite, data := scanMMI(t, root)
	if composite <= 0 {
		t.Errorf("composite = %v, want a score", composite)
	}

	var mmi struct {
		Value    *float64
		Sections []struct {
			Criteria []struct {
				ID, Status string
				Raw        *float64
				Count, Of  *int
				Evidence   []struct {
					FilePath string `json:"file_path"`
				}
			}
		}
	}
	if err := json.Unmarshal([]byte(data), &mmi); err != nil {
		t.Fatalf("Unmarshal: %v\n%s", err, data)
	}
	if mmi.Value != nil {
		t.Errorf("value = %v, want null", *mmi.Value)
	}
	want := map[string][2]int{ // count and of
		"1.3.1": {0, 66}, "1.3.2": {60, 66}, "1.3.3": {0, 2}, "1.3.4": {0, 1},
		"2.2.1": {2, 2}, "2.2.2": {0, 1}, "2.2.3": {2, 2}, "2.2.4": {0, 1},
	}
	seen := 0
	for _, section := range mmi.Sections {
		for _, criterion := range section.Criteria {
			expected, measured := want[criterion.ID]
			if !measured {
				if criterion.Status != "missing" {
					t.Errorf("%s is %s, want missing", criterion.ID, criterion.Status)
				}
				continue
			}
			seen++
			if criterion.Status != "measured" || *criterion.Count != expected[0] || *criterion.Of != expected[1] {
				t.Errorf("%s is %s with %d of %d, want measured with %v", criterion.ID, criterion.Status,
					*criterion.Count, *criterion.Of, expected)
			}
			for _, item := range criterion.Evidence {
				if item.FilePath != "app/a.go" {
					t.Errorf("%s names %q, want app/a.go", criterion.ID, item.FilePath)
				}
			}
		}
	}
	if seen != len(want) {
		t.Errorf("found %d of %d measured criteria", seen, len(want))
	}
}

// TestRun_MMISameBytesEveryRun scans a project with Python and TypeScript, where ties and
// several cycles leave room for the random order of Go maps.
func TestRun_MMISameBytesEveryRun(t *testing.T) {
	root := writeFiles(t, map[string]string{
		"pyproject.toml": "", "tsconfig.json": "{}",
		"py/one/a.py": "from ..two import b\nfrom . import c\n", "py/one/c.py": "from . import a\n",
		"py/two/b.py": "from ..one import a\n", "py/two/d.py": "from . import e\n", "py/two/e.py": "from . import d\n",
		"ts/a.ts": "import './b'\nimport './lib/c'\n", "ts/b.ts": "import './a'\n",
		"ts/lib/c.ts": "import '../a'\nexport const f = () => 1\n", "ts/lib/d.ts": "import './e'\n", "ts/lib/e.ts": "import './d'\n",
	})
	_, first := scanMMI(t, root)
	for run := 2; run <= 20; run++ {
		if _, again := scanMMI(t, root); again != first {
			t.Fatalf("run %d differs:\n%s\nfirst:\n%s", run, again, first)
		}
	}
}

// TestRun_MMIWithoutGo scans a project with Python and a Go module that cannot be loaded.
// Measuring the Python files alone would pass for a result of the whole code.
func TestRun_MMIWithoutGo(t *testing.T) {
	root := writeFiles(t, map[string]string{
		"go.mod": "module\n", "main.go": "package main\n\nfunc main() {}\n",
		"pyproject.toml": "", "svc/a.py": "def f():\n    return 1\n",
	})
	_, mmi := scanMMI(t, root)
	if strings.Contains(mmi, `"measured"`) || !strings.Contains(mmi, `"weight_covered": 0,`) {
		t.Errorf("want every criterion missing, got %s", mmi)
	}
}
