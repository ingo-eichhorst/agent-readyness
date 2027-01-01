package c3

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/internal/analyzer/shared"
	"github.com/ingo-eichhorst/agent-readyness/internal/parser"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// pyTestdataDir returns the absolute path to the project testdata directory.
// Note: Uses same pattern as architecture_test.go but different name to avoid redeclaration.
func pyTestdataDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "testdata")
}

// pyLoadTestPackages loads Go packages from a testdata subdirectory.
func pyLoadTestPackages(t *testing.T, subdir string) []*parser.ParsedPackage {
	t.Helper()
	p := &parser.GoPackagesParser{}
	pkgs, err := p.Parse(filepath.Join(pyTestdataDir(), subdir))
	if err != nil {
		t.Fatalf("failed to parse %s: %v", subdir, err)
	}
	return pkgs
}

func TestPyBuildImportGraph(t *testing.T) {
	tsParser, err := parser.NewTreeSitterParser()
	if err != nil {
		t.Fatalf("failed to create Tree-sitter parser: %v", err)
	}
	defer tsParser.Close()

	testDir, _ := filepath.Abs("../../../testdata/valid-python-project")

	target := &types.AnalysisTarget{
		Language: types.LangPython,
		RootDir:  testDir,
		Files: []types.SourceFile{
			{
				Path:     filepath.Join(testDir, "app.py"),
				RelPath:  "app.py",
				Language: types.LangPython,
				Class:    types.ClassSource,
			},
			{
				Path:     filepath.Join(testDir, "utils.py"),
				RelPath:  "utils.py",
				Language: types.LangPython,
				Class:    types.ClassSource,
			},
			{
				Path:     filepath.Join(testDir, "test_app.py"),
				RelPath:  "test_app.py",
				Language: types.LangPython,
				Class:    types.ClassTest,
			},
		},
	}

	parsed, err := tsParser.ParseTargetFiles(target)
	if err != nil {
		t.Fatalf("ParseTargetFiles error: %v", err)
	}
	defer parser.CloseAll(parsed)

	graph := pyBuildImportGraph(parsed)

	// test_app.py imports from app.py: "from app import User, create_user, get_greeting"
	testAppImports := graph.Forward["test_app"]
	found := false
	for _, imp := range testAppImports {
		if imp == "app" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected test_app to import app, got Forward[test_app]=%v", testAppImports)
	}

	// Reverse: app should be imported by test_app
	appImporters := graph.Reverse["app"]
	found = false
	for _, imp := range appImporters {
		if imp == "test_app" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected app to be imported by test_app, got Reverse[app]=%v", appImporters)
	}

	t.Logf("Import graph Forward: %v", graph.Forward)
	t.Logf("Import graph Reverse: %v", graph.Reverse)
}

func TestPyDetectDeadCode(t *testing.T) {
	tsParser, err := parser.NewTreeSitterParser()
	if err != nil {
		t.Fatalf("failed to create Tree-sitter parser: %v", err)
	}
	defer tsParser.Close()

	testDir, _ := filepath.Abs("../../../testdata/valid-python-project")

	target := &types.AnalysisTarget{
		Language: types.LangPython,
		RootDir:  testDir,
		Files: []types.SourceFile{
			{
				Path:     filepath.Join(testDir, "app.py"),
				RelPath:  "app.py",
				Language: types.LangPython,
				Class:    types.ClassSource,
			},
			{
				Path:     filepath.Join(testDir, "utils.py"),
				RelPath:  "utils.py",
				Language: types.LangPython,
				Class:    types.ClassSource,
			},
			{
				Path:     filepath.Join(testDir, "test_app.py"),
				RelPath:  "test_app.py",
				Language: types.LangPython,
				Class:    types.ClassTest,
			},
		},
	}

	parsed, err := tsParser.ParseTargetFiles(target)
	if err != nil {
		t.Fatalf("ParseTargetFiles error: %v", err)
	}
	defer parser.CloseAll(parsed)

	dead := pyDetectDeadCode(parsed)

	// utils.py has functions not imported anywhere (DataProcessor, simple_add, etc.)
	if len(dead) == 0 {
		t.Error("expected at least one dead export from utils.py")
	}

	deadNames := make(map[string]bool)
	for _, d := range dead {
		deadNames[d.Name] = true
		t.Logf("Dead export: %s (%s) in %s:%d", d.Name, d.Kind, d.File, d.Line)
	}

	// DataProcessor should be flagged (not imported by other source files)
	if !deadNames["DataProcessor"] {
		t.Error("expected DataProcessor to be flagged as dead export")
	}
}

func TestPyAnalyzeDirectoryDepth(t *testing.T) {
	tsParser, err := parser.NewTreeSitterParser()
	if err != nil {
		t.Fatalf("failed to create Tree-sitter parser: %v", err)
	}
	defer tsParser.Close()

	testDir, _ := filepath.Abs("../../../testdata/valid-python-project")

	target := &types.AnalysisTarget{
		Language: types.LangPython,
		RootDir:  testDir,
		Files: []types.SourceFile{
			{
				Path:     filepath.Join(testDir, "app.py"),
				RelPath:  "app.py",
				Language: types.LangPython,
				Class:    types.ClassSource,
			},
		},
	}

	parsed, err := tsParser.ParseTargetFiles(target)
	if err != nil {
		t.Fatalf("ParseTargetFiles error: %v", err)
	}
	defer parser.CloseAll(parsed)

	maxDepth, avgDepth := shared.AnalyzeDirectoryDepth(parsed, testDir)

	// Files are in root dir, so depth should be 0
	if maxDepth != 0 {
		t.Errorf("maxDepth = %d, want 0 for root-level files", maxDepth)
	}
	if avgDepth != 0 {
		t.Errorf("avgDepth = %f, want 0 for root-level files", avgDepth)
	}
}

func TestPyFileToModule(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{"app.py", "app"},
		{"utils.py", "utils"},
		{"pkg/sub/foo.py", "pkg.sub.foo"},
		{"pkg/__init__.py", "pkg"},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			got := pyFileToModule(tt.path)
			if got != tt.want {
				t.Errorf("pyFileToModule(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}

func TestPyC3Integration(t *testing.T) {
	tsParser, err := parser.NewTreeSitterParser()
	if err != nil {
		t.Fatalf("failed to create Tree-sitter parser: %v", err)
	}
	defer tsParser.Close()

	testDir, _ := filepath.Abs("../../../testdata/valid-python-project")

	a := NewC3Analyzer(tsParser)
	targets := []*types.AnalysisTarget{
		{
			Language: types.LangPython,
			RootDir:  testDir,
			Files: []types.SourceFile{
				{
					Path:     filepath.Join(testDir, "app.py"),
					RelPath:  "app.py",
					Language: types.LangPython,
					Class:    types.ClassSource,
				},
				{
					Path:     filepath.Join(testDir, "utils.py"),
					RelPath:  "utils.py",
					Language: types.LangPython,
					Class:    types.ClassSource,
				},
				{
					Path:     filepath.Join(testDir, "test_app.py"),
					RelPath:  "test_app.py",
					Language: types.LangPython,
					Class:    types.ClassTest,
				},
			},
		},
	}

	result, err := a.Analyze(targets)
	if err != nil {
		t.Fatalf("Analyze() error: %v", err)
	}

	metrics, ok := result.Metrics["c3"].(*types.C3Metrics)
	if !ok {
		t.Fatal("expected C3Metrics in Metrics[\"c3\"]")
	}

	// With flat directory, maxDepth is 0 but that's correct
	t.Logf("C3 Python: MaxDepth=%d AvgDepth=%.1f DeadExports=%d CircularDeps=%d",
		metrics.MaxDirectoryDepth, metrics.AvgDirectoryDepth,
		len(metrics.DeadExports), len(metrics.CircularDeps))
}

// TestC3_GoRegressionWithNewConstructor verifies Go C3 analysis still works.
func TestC3_GoRegressionWithNewConstructor(t *testing.T) {
	pkgs := pyLoadTestPackages(t, "coupling")

	a := NewC3Analyzer(nil)
	a.SetGoPackages(pkgs)
	result, err := a.Analyze(nil)
	if err != nil {
		t.Fatalf("Analyze failed: %v", err)
	}

	metrics, ok := result.Metrics["c3"].(*types.C3Metrics)
	if !ok {
		t.Fatal("expected C3Metrics")
	}

	// coupling testdata should have some depth and dead exports
	t.Logf("Go C3 regression: MaxDepth=%d AvgDepth=%.1f DeadExports=%d",
		metrics.MaxDirectoryDepth, metrics.AvgDirectoryDepth, len(metrics.DeadExports))
}

func TestPyCollectImportedNames(t *testing.T) {
	tests := []struct {
		name string
		code string
		want []string
	}{
		{"plain name", "from app.core import load\n", []string{"load"}},
		{"several names", "from app.core import load, save\n", []string{"load", "save"}},
		{"parenthesised names", "from app.core import (\n    load,\n    save,\n)\n", []string{"load", "save"}},
		{"relative module", "from .core import load\n", []string{"load"}},
		{"bare relative", "from . import core\n", []string{"core"}},
		{"aliased name", "from app.core import load as read\n", []string{"load"}},
		{"plain next to aliased", "from app.core import load, save as write\n", []string{"load", "save"}},
		{"module path is not a name", "from load import other\n", []string{"other"}},
		{"wildcard names nothing", "from app.core import *\n", []string{}},
	}

	tsParser, err := parser.NewTreeSitterParser()
	if err != nil {
		t.Fatalf("failed to create Tree-sitter parser: %v", err)
	}
	defer tsParser.Close()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "main.py")
			if err := os.WriteFile(path, []byte(tt.code), 0644); err != nil {
				t.Fatal(err)
			}
			parsed, err := tsParser.ParseTargetFiles(&types.AnalysisTarget{
				Language: types.LangPython,
				RootDir:  dir,
				Files: []types.SourceFile{{
					Path: path, RelPath: "main.py", Language: types.LangPython,
					Class: types.ClassSource, Content: []byte(tt.code),
				}},
			})
			if err != nil {
				t.Fatalf("ParseTargetFiles error: %v", err)
			}
			defer parser.CloseAll(parsed)

			got := pyCollectImportedNames(parsed)
			if len(got) != len(tt.want) {
				t.Errorf("imported names = %v, want %v", got, tt.want)
			}
			for _, name := range tt.want {
				if !got[name] {
					t.Errorf("imported names = %v, missing %q", got, name)
				}
			}
		})
	}
}
