package parser

import (
	"path/filepath"
	"strings"
	"testing"
)

// parseFixture loads a fixture module and returns its root and its packages by ID.
func parseFixture(t *testing.T, name string) (string, map[string]*ParsedPackage) {
	t.Helper()
	root := filepath.Join(repoRoot(t), "testdata", name)
	pkgs, err := (&GoPackagesParser{}).Parse(root)
	if err != nil {
		t.Fatalf("Parse(%s) error: %v", name, err)
	}
	byID := make(map[string]*ParsedPackage)
	for _, pkg := range pkgs {
		byID[pkg.ID] = pkg
	}
	return root, byID
}

// fileNames returns the base names of the package's files, joined by a space.
func fileNames(pkg *ParsedPackage) string {
	names := make([]string, 0, len(pkg.GoFiles))
	for _, goFile := range pkg.GoFiles {
		names = append(names, filepath.Base(goFile))
	}
	return strings.Join(names, " ")
}

// TestParse_DropsSyntheticTestPackages verifies that the main package "go test"
// generates for each tested package never reaches the analyzers.
func TestParse_DropsSyntheticTestPackages(t *testing.T) {
	root, pkgs := parseFixture(t, "with-tests")

	const module = "example.com/with-tests/"
	if _, found := pkgs[module+"calc.test"]; found {
		t.Error("the synthetic test main package calc.test was not dropped")
	}
	for _, id := range []string{
		module + "calc",
		module + "calc [" + module + "calc.test]",
		module + "calc_test [" + module + "calc.test]",
		module + "tool.test", // handwritten, in a directory of that name
	} {
		if _, found := pkgs[id]; !found {
			t.Errorf("package %q is missing", id)
		}
	}
	for _, pkg := range pkgs {
		for _, goFile := range pkg.GoFiles {
			if !strings.HasPrefix(goFile, root) {
				t.Errorf("package %s has a file outside the module: %s", pkg.ID, goFile)
			}
		}
	}
}

// TestParse_DropsGeneratedFiles verifies that generated files leave the file list,
// the syntax trees and the imports, while their types stay available.
func TestParse_DropsGeneratedFiles(t *testing.T) {
	_, pkgs := parseFixture(t, "generated")

	if _, found := pkgs["example.com/generated/wiring"]; found {
		t.Error("package wiring has only generated files and was not dropped")
	}

	mixed := pkgs["example.com/generated/mixed"]
	if mixed == nil {
		t.Fatal("package mixed is missing")
	}
	if got := fileNames(mixed); got != "hand.go" {
		t.Errorf("mixed.GoFiles = %q, want only hand.go", got)
	}
	if len(mixed.Syntax) != 1 {
		t.Fatalf("mixed has %d syntax trees, want 1", len(mixed.Syntax))
	}
	if got := filepath.Base(mixed.Fset.Position(mixed.Syntax[0].Pos()).Filename); got != "hand.go" {
		t.Errorf("mixed.Syntax[0] is %s, want hand.go", got)
	}
	if _, found := mixed.Imports["example.com/generated/model"]; !found {
		t.Error("mixed lost the import of its handwritten file")
	}
	if _, found := mixed.Imports["example.com/generated/wiring"]; found {
		t.Error("mixed still has an import that only its generated file uses")
	}
	if mixed.Types.Scope().Lookup("OrderName") == nil {
		t.Error("the types of the generated file are no longer available")
	}

	notice := pkgs["example.com/generated/notice"]
	if notice == nil || fileNames(notice) != "notice.go" || len(notice.Syntax) != 1 {
		t.Error("notice.go only mentions the header and must stay, whatever its //line directive says")
	}
}

// TestParse_DropsPackagesWithOnlyGeneratedTests verifies that a directory whose only
// files are generated tests disappears as a whole. For go/packages it is a source
// package without files next to its test variant.
func TestParse_DropsPackagesWithOnlyGeneratedTests(t *testing.T) {
	_, pkgs := parseFixture(t, "generated")

	for id := range pkgs {
		if strings.Contains(id, "/conformance/") {
			t.Errorf("package %q has only generated tests and was not dropped", id)
		}
	}
	const acceptance = "example.com/generated/acceptance"
	for _, id := range []string{acceptance, acceptance + " [" + acceptance + ".test]"} {
		if _, found := pkgs[id]; !found {
			t.Errorf("package %q has a handwritten test and is missing", id)
		}
	}
}

// TestParse_KeepsHandwrittenCgoFile verifies that a file which imports "C" stays.
// Its syntax tree comes from a copy that cgo wrote, header included.
func TestParse_KeepsHandwrittenCgoFile(t *testing.T) {
	_, pkgs := parseFixture(t, "generated-cgo")

	native := pkgs["example.com/generated-cgo/native"]
	if native == nil {
		t.Fatal("package native is missing")
	}
	if got := fileNames(native); got != "native.go" {
		t.Errorf("native.GoFiles = %q, want native.go", got)
	}
	if len(native.Syntax) != 1 {
		t.Fatalf("native has %d syntax trees, want 1 without the helper files of cgo", len(native.Syntax))
	}
	if native.Syntax[0].Scope == nil || native.Syntax[0].Scope.Lookup("Abs") == nil {
		t.Error("the remaining syntax tree does not declare Abs")
	}
}
