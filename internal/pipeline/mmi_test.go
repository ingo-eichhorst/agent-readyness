package pipeline

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	mmipkg "github.com/ingo-eichhorst/agent-readyness/internal/mmi"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// scanMMI scans a folder like "ars scan --json --no-llm" and returns the composite score
// and the bytes of the mmi object.
func scanMMI(t *testing.T, root string) (composite float64, mmi string) {
	t.Helper()
	composite, mmi, err := scanWithModel(t, root, "")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return composite, mmi
}

// scanWithModel does the same with the content of an .arsrc.yml.
func scanWithModel(t *testing.T, root, config string) (composite float64, mmi string, err error) {
	t.Helper()
	model, err := mmipkg.ReadModel([]byte(config))
	if err != nil {
		t.Fatalf("ReadModel: %v", err)
	}
	var out bytes.Buffer
	p := New(&out, false, nil, 0, true, nil)
	p.DisableLLM()
	p.SetArchitecture(model)
	if err := p.Run(root); err != nil {
		return 0, "", err
	}
	var report struct {
		Composite float64         `json:"composite_score"`
		MMI       json.RawMessage `json:"mmi"`
	}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	return report.Composite, string(report.MMI), nil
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

	// Nobody knows the Go files, so a layer without files is no mistake. Answers count.
	_, mmi, err := scanWithModel(t, root, "architecture: {layers: [{name: a, match: [/main.go]}], review: {patterns_visible: yes}}")
	if err != nil {
		t.Fatalf("Run with a model: %v", err)
	}
	if strings.Contains(mmi, `"measured"`) || strings.Count(mmi, `"reviewed"`) != 1 {
		t.Errorf("want one answer and the rest missing, got %s", mmi)
	}
}

// layeredApp has Python and TypeScript files in two folders that use each other. There are
// 4 relations from ui to db and 4 back, and the tests in db are no part of the code graph.
var layeredApp = map[string]string{
	"pyproject.toml": "", "tsconfig.json": "{}",
	"ui/page.py": "from db import row\n", "ui/list.py": "from db import row\n",
	"db/row.py": "from ui import page\n", "db/col.py": "from ui import list\n",
	"ui/page.ts": "import '../db/row'\n", "ui/list.ts": "import '../db/row'\n",
	"db/row.ts": "import '../ui/page'\n", "db/col.ts": "import '../ui/page'\n",
	"db/row.test.ts": "import '../ui/page'\n", "db/test_row.py": "from ui import page\n",
}

// TestRun_ArchitectureSameBytesEveryRun scans with a model that leaves ties everywhere:
// relations, interfaces, files outside the modules and ignored cycles.
func TestRun_ArchitectureSameBytesEveryRun(t *testing.T) {
	const config = `
architecture:
  layers:
  - {name: ui, match: [/ui/**], interface: [/ui/page.py]}
  - {name: db, match: [/db/**], interface: [/db/row.*]}
  modules:
  - {name: rows, match: ["/**/row.*"]}
  - {name: pages, match: ["/**/page.*"]}
  patterns:
  - {name: all, match: [/**]}
  ignore_cycles: ["/**/*.ts"]
  review: {patterns_visible: yes, reviewed_by: [Ada, Grace], reviewed_at: 2026-12-30}
`
	root := writeFiles(t, layeredApp)
	composite, first, err := scanWithModel(t, root, config)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	var mmi struct {
		Sections []struct {
			Criteria []struct {
				ID, Status string
				Count, Of  int
			}
		}
	}
	if err := json.Unmarshal([]byte(first), &mmi); err != nil {
		t.Fatal(err)
	}
	for _, section := range mmi.Sections {
		for _, criterion := range section.Criteria {
			want, ok := map[string]int{"2.1.1": 4, "1.2.1": 3}[criterion.ID]
			if ok && (criterion.Status != "measured" || criterion.Count != want || criterion.Of != 8) {
				t.Errorf("%s = %+v, want %d of 8 relations", criterion.ID, criterion, want)
			}
		}
	}
	for run := 2; run <= sameResultRuns; run++ {
		if _, again, _ := scanWithModel(t, root, config); again != first {
			t.Fatalf("run %d differs:\n%s", run, firstDifference(first, again))
		}
	}

	// The model changes nothing outside of the mmi object.
	if without, _ := scanMMI(t, root); without != composite {
		t.Errorf("composite = %v with a model and %v without", composite, without)
	}
}

// TestRun_ArchitectureErrors checks that several wrong blocks or files give the same error
// in every run, and that the scan ends before the analyzers, which can take minutes.
func TestRun_ArchitectureErrors(t *testing.T) {
	root := writeFiles(t, layeredApp)
	for config, want := range map[string]string{
		"architecture: {modules: [{name: a, match: [/db/**]}, {name: b, match: ['/**/*.ts']}, {name: c, match: [/gone/**]}]}": "architecture: modules: " +
			`"db/col.ts" is in two blocks, "a" and "b"`,
		// The tests in db are no source files.
		"architecture: {layers: [{name: tests, match: [/db/test_row.py, /db/row.test.ts]}, {name: c, match: [/gone/**]}]}": "architecture: layers: " +
			`"tests" matches no source file (tests and generated files do not count)`,
	} {
		for range sameResultRuns {
			model, err := mmipkg.ReadModel([]byte(config))
			if err != nil {
				t.Fatal(err)
			}
			p := New(io.Discard, false, nil, 0, true, nil)
			p.DisableLLM()
			p.SetArchitecture(model)
			p.analyzers = []analyzerIface{unwantedAnalyzer{t}}
			if err := p.Run(root); err == nil || err.Error() != want {
				t.Fatalf("error:\n got %v\nwant %s", err, want)
			}
		}
	}
}

// unwantedAnalyzer fails the test if it runs.
type unwantedAnalyzer struct{ t *testing.T }

func (u unwantedAnalyzer) Name() string { return "unwanted" }

func (u unwantedAnalyzer) Analyze([]*types.AnalysisTarget) (*types.AnalysisResult, error) {
	u.t.Error("the analyzers ran")
	return nil, nil
}

// TestRun_ArchitectureInGo checks that the paths of a model fit Go files too, which C1 and
// the parser know by their absolute path, and that a Go test is no source file.
func TestRun_ArchitectureInGo(t *testing.T) {
	root := writeFiles(t, map[string]string{
		"go.mod":        "module example.com/app\n\ngo 1.25\n",
		"ui/ui.go":      "package ui\n\nimport \"example.com/app/db\"\n\nvar Page = db.Row\n",
		"db/db.go":      "package db\n\nconst Row = 1\n",
		"db/db_test.go": "package db\n",
		// The go command leaves these out, but the model is right about them.
		"plan9/a_plan9.go": "package plan9\n",
		"tool/go.mod":      "module example.com/tool\n", "tool/main.go": "package main\n\nfunc main() {}\n",
	})
	const config = "architecture: {layers: [{name: db, match: [%s]}, {name: ui, match: [/ui/**]}, {name: other, match: [/plan9/**]}, {name: tool, match: [/tool/**]}]}"
	_, mmi, err := scanWithModel(t, root, fmt.Sprintf(config, "/db/**"))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if want := `uses db/db.go: layer \"db\" is above \"ui\"`; !strings.Contains(mmi, want) {
		t.Errorf("no evidence %q in %s", want, mmi)
	}
	_, _, err = scanWithModel(t, root, fmt.Sprintf(config, "/db/db_test.go"))
	if err == nil || !strings.Contains(err.Error(), `"db" matches no source file`) {
		t.Errorf("error = %v, want a layer without source files", err)
	}
}
