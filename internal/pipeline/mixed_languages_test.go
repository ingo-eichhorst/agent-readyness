package pipeline

import (
	"bytes"
	"io"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// pooledMetrics are averages over the files, lines, modules or tests of all languages.
var pooledMetrics = []struct{ category, name, label string }{
	{"C1", "file_size_avg", "File size avg"},
	{"C1", "duplication_rate", "Duplication rate"},
	{"C3", "module_fanout_avg", "Avg module fanout"},
	{"C6", "test_to_code_ratio", "Test-to-code ratio"},
	{"C6", "test_isolation", "Test isolation"},
}

// Three small projects in one language each. In the comments, a file is one line longer in
// Python and TypeScript than its text, because it ends with a line break.
var (
	// 3 files with 14 lines and no duplicate. 3 packages with 2 imports between them.
	// 8 lines of tests with 1 test, which is not isolated.
	goMixed = map[string]string{
		"go.mod":  "module example.com/app\n\ngo 1.25\n",
		"main.go": "package main\n\nimport (\n\t\"example.com/app/a\"\n\t\"example.com/app/b\"\n)\n\nfunc main() { a.F(); b.F() }\n",
		"a/a.go":  "package a\n\nfunc F() {}\n",
		"b/b.go":  "package b\n\nfunc F() {}\n",
		"a/a_test.go": "package a\n\nimport (\n\t\"net/http\"\n\t\"testing\"\n)\n\n" +
			"func TestF(t *testing.T) { F(); _ = http.StatusOK }\n",
	}
	// 2 files with 18 and 3 lines, 12 of them duplicated. 1 file imports 1 other.
	// 4 lines of tests with 1 isolated test.
	pythonMixed = map[string]string{
		"pyproject.toml": "",
		"one.py":         "import two\n\n" + pythonCopy("f") + "\n" + pythonCopy("g"),
		"two.py":         "x = 1\ny = 2\n",
		"test_one.py":    "def test_f():\n    x = 1\n    assert x\n",
	}
	// 4 files with 31, 1, 1 and 1 lines and no duplicate. 1 file imports 3 others.
	// 7 lines of tests with 3 tests, 2 of them isolated.
	typescriptMixed = map[string]string{
		"tsconfig.json": "{}",
		"src/a.ts":      "import './b'\nimport './c'\nimport './d'\n" + strings.Repeat("\n", 27),
		"src/b.ts":      "export {}",
		"src/c.ts":      "export {}",
		"src/d.ts":      "export {}",
		"src/b.test.ts": "it('a', () => { expect(1) })\nit('b', () => { expect(1) })\n",
		"src/c.test.ts": "import axios from 'axios'\n\nit('c', () => { expect(axios) })\n",
	}
	// Source files of no language, but tests. None of them has a test function.
	goOnlyTests         = map[string]string{"go.mod": "module example.com/app\n\ngo 1.25\n", "a/a_test.go": "package a\n\nvar x = 1\n"}
	pythonOnlyTests     = map[string]string{"pyproject.toml": "", "test_a.py": "x = 1\n"}
	typescriptOnlyTests = map[string]string{"tsconfig.json": "{}", "src/a.test.ts": "export {}\n"}
)

// pythonCopy is a function with a body of 6 lines, a copy of all others.
func pythonCopy(name string) string {
	return "def " + name + "():\n    a = 1\n    b = [\n        2,\n        3,\n    ]\n    c = 4\n"
}

func percent(part, whole float64) float64 { return part / whole * 100 }

// TestRun_AverageOfSeveralLanguages checks that each average is the one over the files,
// lines, modules and tests of all languages together.
func TestRun_AverageOfSeveralLanguages(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  map[string]float64
	}{
		{"Go and Python", joined(goMixed, pythonMixed), map[string]float64{
			"file_size_avg":      (14. + 21) / (3 + 2),
			"duplication_rate":   percent(0+12, 14+21),
			"module_fanout_avg":  (2. + 1) / (3 + 1),
			"test_to_code_ratio": (8. + 4) / (14 + 21),
			"test_isolation":     percent(0+1, 1+1),
		}},
		{"Python and TypeScript", joined(pythonMixed, typescriptMixed), map[string]float64{
			"file_size_avg":      (21. + 34) / (2 + 4),
			"duplication_rate":   percent(12+0, 21+34),
			"module_fanout_avg":  (1. + 3) / (1 + 1),
			"test_to_code_ratio": (4. + 7) / (21 + 34),
			"test_isolation":     percent(1+2, 1+3),
		}},
		{"Go, Python and TypeScript", joined(goMixed, pythonMixed, typescriptMixed), map[string]float64{
			"file_size_avg":      (14. + 21 + 34) / (3 + 2 + 4),
			"duplication_rate":   percent(0+12+0, 14+21+34),
			"module_fanout_avg":  (2. + 1 + 3) / (3 + 1 + 1),
			"test_to_code_ratio": (8. + 4 + 7) / (14 + 21 + 34),
			"test_isolation":     percent(0+1+2, 1+1+3),
		}},
		// Go has nothing to measure but lines of tests, and its 0 does not count.
		{"only tests in Go", joined(goOnlyTests, pythonMixed), map[string]float64{
			"file_size_avg":      21. / 2,
			"duplication_rate":   percent(12, 21),
			"module_fanout_avg":  1,
			"test_to_code_ratio": (3. + 4) / 21,
			"test_isolation":     100,
		}},
		{"only tests in TypeScript", joined(pythonMixed, typescriptOnlyTests), map[string]float64{
			"file_size_avg":      21. / 2,
			"duplication_rate":   percent(12, 21),
			"module_fanout_avg":  1,
			"test_to_code_ratio": (4. + 2) / 21,
			"test_isolation":     100,
		}},
		// One language keeps its values.
		{"Python", pythonMixed, map[string]float64{
			"file_size_avg":      21. / 2,
			"duplication_rate":   percent(12, 21),
			"module_fanout_avg":  1,
			"test_to_code_ratio": 4. / 21,
			"test_isolation":     100,
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := writeFiles(t, tt.files)
			for _, metric := range pooledMetrics {
				got := jsonMetric(t, root, metric.category, metric.name)
				if !got.Available || got.RawValue != tt.want[metric.name] {
					t.Errorf("%s = %v, available %v, want %v", metric.name, got.RawValue, got.Available, tt.want[metric.name])
				}
			}
		})
	}
}

// TestRun_MeasuredByNoLanguage checks that a project with several languages, none of which
// has anything to measure, has no value. With one language the 0 stays that it always had.
func TestRun_MeasuredByNoLanguage(t *testing.T) {
	tests := []struct {
		name      string
		files     map[string]string
		available bool
	}{
		{"Go and Python", joined(goOnlyTests, pythonOnlyTests), false},
		{"Python and TypeScript", joined(pythonOnlyTests, typescriptOnlyTests), false},
		{"Go", goOnlyTests, true},
		{"Python", pythonOnlyTests, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := writeFiles(t, tt.files)
			text := scanOnce(t, root, false)
			for _, metric := range pooledMetrics {
				got := jsonMetric(t, root, metric.category, metric.name)
				if got.Available != tt.available || got.RawValue != 0 {
					t.Errorf("%s = %v, available %v, want 0 and %v", metric.name, got.RawValue, got.Available, tt.available)
				}
				if got.Evidence == nil {
					t.Errorf("%s: evidence is null, want a list", metric.name)
				}
				notMeasured := regexp.MustCompile(metric.label + `: +n/a \(no `).MatchString(text)
				if notMeasured == tt.available {
					t.Errorf("%s: n/a in the terminal = %v, want %v:\n%s", metric.label, notMeasured, !tt.available, text)
				}
			}
		})
	}
}

// TestAnalyzers_OrderOfLanguages checks that the order of the languages changes neither the
// last digit of an average nor the file that the evidence names. All three languages have a
// largest file of 31 lines and a module with 3 imports.
func TestAnalyzers_OrderOfLanguages(t *testing.T) {
	root := writeFiles(t, joined(goMixed, pythonMixed, typescriptMixed, map[string]string{
		"c/c.go":   "package c\n\nimport (\n\t_ \"example.com/app/a\"\n\t_ \"example.com/app/b\"\n\t_ \"example.com/app/d\"\n)\n" + strings.Repeat("\n", 23) + "var X = 1\n",
		"d/d.go":   "package d\n",
		"three.py": "import one\nimport two\nimport four\n" + strings.Repeat("\n", 27),
		"four.py":  "",
	}))
	p := New(io.Discard, false, nil, 0, true, nil)
	p.DisableLLM()
	p.SetStatusWriter(&bytes.Buffer{})
	_, targets, pkgs, err := p.discoverAndParse(root)
	if err != nil {
		t.Fatal(err)
	}
	p.injectGoPackages(pkgs)
	if len(targets) != 3 {
		t.Fatalf("%d languages, want 3", len(targets))
	}

	type values struct {
		fileSize, fanout             types.MetricSummary
		duplication, ratio, isolated float64
	}
	measure := func(targets []*types.AnalysisTarget) (v values) {
		for _, a := range p.analyzers {
			if name := a.Name()[:2]; name != "C1" && name != "C3" && name != "C6" {
				continue
			}
			result, err := a.Analyze(targets)
			if err != nil {
				t.Fatal(err)
			}
			for _, metrics := range result.Metrics {
				switch m := metrics.(type) {
				case *types.C1Metrics:
					v.fileSize, v.duplication = m.FileSize, m.DuplicationRate
				case *types.C3Metrics:
					v.fanout = m.ModuleFanout
				case *types.C6Metrics:
					v.ratio, v.isolated = m.TestToCodeRatio, m.TestIsolation
				}
			}
		}
		return v
	}

	want := measure(targets)
	if want.fileSize.Max != 31 || want.fanout.Max != 3 {
		t.Fatalf("largest file %v, most imports %v, want 31 and 3", want.fileSize, want.fanout)
	}
	for _, order := range [][]int{{0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
		changed := slices.Clone(targets)
		for i, j := range order {
			changed[i] = targets[j]
		}
		if got := measure(changed); got != want {
			t.Errorf("order %v: %+v\nwant %+v", order, got, want)
		}
	}
}
