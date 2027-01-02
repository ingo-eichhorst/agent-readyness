package c6

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/internal/parser"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// analyzeGoProject writes a Go module, loads it as a scan does and returns its C6 metrics.
func analyzeGoProject(t *testing.T, files map[string]string) *types.C6Metrics {
	t.Helper()
	dir := t.TempDir()
	files["go.mod"] = "module example.com/app\n\ngo 1.21\n"
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pkgs, err := (&parser.GoPackagesParser{}).Parse(dir)
	if err != nil {
		t.Fatal(err)
	}

	analyzer := NewC6Analyzer(nil)
	analyzer.SetGoPackages(pkgs)
	result, err := analyzer.Analyze(nil)
	if err != nil {
		t.Fatal(err)
	}
	return result.Metrics["c6"].(*types.C6Metrics)
}

// Go loads the source files of a package a second time, together with the tests of the same
// package. Only the _test.go files are tests.
func TestC6_GoSourceFilesAreNotTests(t *testing.T) {
	const source = `package app

func Add(a, b int) int {
	return a + b
}

const Zero = 0
` // 7 lines
	const test = `package app

import "testing"

func TestAdd(t *testing.T) {
	t.Error(Add(1, 2))
}
` // 7 lines
	const externalTest = `package app_test

import "testing"

func TestAddFromOutside(t *testing.T) {
	t.Error("no")
}
` // 7 lines

	tests := []struct {
		name      string
		files     map[string]string
		testFiles int
		ratio     float64
	}{
		{"same package", map[string]string{"app.go": source, "app_test.go": test}, 1, 1},
		{"external package", map[string]string{"app.go": source, "ext_test.go": externalTest}, 1, 1},
		{"both", map[string]string{"app.go": source, "app_test.go": test, "ext_test.go": externalTest}, 2, 2},
		{"no tests", map[string]string{"app.go": source}, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := analyzeGoProject(t, tt.files)
			if m.TestFileCount != tt.testFiles || m.SourceFileCount != 1 {
				t.Errorf("test files = %d, source files = %d, want %d and 1", m.TestFileCount, m.SourceFileCount, tt.testFiles)
			}
			if m.TestToCodeRatio != tt.ratio {
				t.Errorf("TestToCodeRatio = %v, want %v", m.TestToCodeRatio, tt.ratio)
			}
			if len(m.TestFunctions) != tt.testFiles {
				t.Errorf("got %d test functions, want %d", len(m.TestFunctions), tt.testFiles)
			}
		})
	}
}

// A helper that looks like a test is none if it stands in a source file, as in a package
// of shared test cases. Here app_test imports check, which imports app, so Go builds check
// again for this test.
func TestC6_GoHelpersInSourceFilesAreNotTests(t *testing.T) {
	m := analyzeGoProject(t, map[string]string{
		"app.go": "package app\n\nfunc Add(a, b int) int { return a + b }\n",
		"app_test.go": `package app_test

import (
	"testing"

	"example.com/app/check"
)

func TestAdd(t *testing.T) {
	check.TestAll(t)
	t.Error("one")
	t.Error("two")
}
`,
		"check/check.go": `package check

import (
	_ "net/http"
	"testing"

	"example.com/app"
)

func TestAll(t *testing.T) { app.Add(1, 2) }
`,
		"check/check_test.go": `package check

import "testing"

func TestSelf(t *testing.T) {
	t.Error("one")
	t.Error("two")
}
`,
	})

	var names []string
	for _, tf := range m.TestFunctions {
		names = append(names, tf.Name)
	}
	slices.Sort(names)
	if want := []string{"TestAdd", "TestSelf"}; !slices.Equal(names, want) {
		t.Errorf("test functions = %v, want %v", names, want)
	}
	if m.AssertionDensity.Avg != 2 {
		t.Errorf("AssertionDensity.Avg = %v, want 2", m.AssertionDensity.Avg)
	}
	if m.TestIsolation != 100 {
		t.Errorf("TestIsolation = %v, want 100: only the helper imports net/http", m.TestIsolation)
	}
	if m.TestFileCount != 2 || m.SourceFileCount != 2 {
		t.Errorf("test files = %d, source files = %d, want 2 and 2", m.TestFileCount, m.SourceFileCount)
	}
}

// A file counts once, even if go/packages returns it in two packages for tests.
func TestC6_GoTestFileLoadedTwice(t *testing.T) {
	pkgs := buildTestPackages(t,
		map[string]string{"foo.go": "package pkg\n\nfunc Foo() {}\n"},
		map[string]string{"foo_test.go": "package pkg\n\nimport \"testing\"\n\nfunc TestFoo(t *testing.T) {}\n"},
	)
	a := &C6Analyzer{}
	a.SetGoPackages(append(pkgs, pkgs[1]))
	result, err := a.Analyze(nil)
	if err != nil {
		t.Fatal(err)
	}
	m := result.Metrics["c6"].(*types.C6Metrics)
	if m.TestFileCount != 1 || len(m.TestFunctions) != 1 || m.TestToCodeRatio != 5.0/3 {
		t.Errorf("test files = %d, test functions = %d, ratio = %v, want 1, 1 and %v",
			m.TestFileCount, len(m.TestFunctions), m.TestToCodeRatio, 5.0/3)
	}
}
