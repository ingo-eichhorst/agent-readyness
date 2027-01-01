package c2

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/internal/parser"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

func newTestParser(t *testing.T) *parser.TreeSitterParser {
	t.Helper()
	p, err := parser.NewTreeSitterParser()
	if err != nil {
		t.Fatalf("create parser: %v", err)
	}
	t.Cleanup(p.Close)
	return p
}

// Each code has one name to look at. The class around a method is called Box, which is
// one right name more.
func TestTSNamingConsistency_Names(t *testing.T) {
	const (
		right      = "right"
		wrong      = "wrong"
		notChecked = "not checked"
	)
	tests := []struct {
		name string
		ext  string
		code string
		want string
	}{
		{"function", ".ts", `function loadUser() {}`, right},
		{"function in snake_case", ".ts", `function load_user() {}`, wrong},
		{"uppercase function in .ts", ".ts", `export function Injectable() {}`, notChecked},
		{"uppercase function with underscore in .ts", ".ts", `function Load_User() {}`, wrong},
		{"component", ".tsx", `function UserList() { return <ul/>; }`, right},
		{"component with underscore", ".tsx", `function User_List() { return <ul/>; }`, wrong},
		{"lowercase function in .tsx", ".tsx", `function renderList() {}`, right},
		{"function with $", ".ts", `function $call() {}`, right},
		{"function with $ and snake_case", ".ts", `function $call_it() {}`, wrong},
		{"function with underscore prefix", ".ts", `function __init() {}`, right},
		{"function without a letter", ".ts", `function $() {}`, notChecked},
		{"function with one letter", ".ts", `function f() {}`, notChecked},
		{"function with one letter after the prefix", ".ts", `function $f() {}`, notChecked},
		{"function starting with a non-ASCII letter", ".ts", `function überall() {}`, right},
		{"function in a script without case", ".ts", `function 読む() {}`, notChecked},

		{"method", ".ts", `class Box { open() {} }`, right},
		{"uppercase method", ".ts", `class Box { Open() {} }`, wrong},
		{"uppercase method in .tsx", ".tsx", `class Box { Open() {} }`, wrong},
		{"getter", ".ts", `class Box { get Lid() { return 1; } }`, wrong},
		{"constructor", ".ts", `class Box { constructor() {} }`, notChecked},
		{"private method", ".ts", `class Box { #run() {} }`, right},
		{"uppercase private method", ".ts", `class Box { #Run() {} }`, wrong},
		{"private method in snake_case", ".ts", `class Box { #run_it() {} }`, wrong},
		{"computed key", ".ts", `class Box { [Symbol.iterator]() {} }`, notChecked},
		{"computed string key", ".ts", `class Box { ["Some"]() {} }`, notChecked},
		{"quoted key", ".ts", `class Box { "~validate"() {} }`, notChecked},
		{"quoted key with letters", ".ts", `class Box { "Content-Type"() {} }`, notChecked},
		{"method of an object", ".ts", `register({ open() {} })`, right},
		{"uppercase method of an object", ".ts", `register({ CallExpression(node) {} })`, notChecked},
		{"method of an object in snake_case", ".ts", `register({ Call_it(node) {} })`, wrong},
		{"uppercase method of a class in an object", ".ts", `register({ box: class { Open() {} } })`, wrong},
		{"number key", ".ts", `class Box { 42() {} }`, notChecked},

		{"class", ".ts", `class UserStore {}`, right},
		{"lowercase class", ".ts", `class userStore {}`, wrong},
		{"interface", ".ts", `interface UserStore {}`, right},
		{"lowercase interface", ".ts", `interface refine {}`, wrong},
		{"interface with $", ".ts", `interface $ZodType {}`, right},
		{"type", ".ts", `type UserId = string`, right},
		{"type with underscore prefix", ".ts", `type _Constraints = string`, right},
		{"lowercase type with $", ".ts", `type $input = string`, wrong},
		{"type in upper case", ".ts", `type OP_CONTINUE = string`, wrong},
		{"type starting with a non-ASCII letter", ".ts", `type Übersicht = string`, right},
	}

	p := newTestParser(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			content := []byte(tt.code)
			tree, err := p.ParseFile(types.LangTypeScript, tt.ext, content)
			if err != nil {
				t.Fatal(err)
			}
			defer tree.Close()
			if tree.RootNode().HasError() {
				t.Fatal("the code does not parse")
			}

			consistent, total := tsNamingConsistency(tree.RootNode(), content, tt.ext)
			if len(tt.code) > 9 && tt.code[:9] == "class Box" {
				consistent, total = consistent-1, total-1
			}
			got := notChecked
			if total == 1 && consistent == 1 {
				got = right
			} else if total == 1 {
				got = wrong
			}
			if got != tt.want {
				t.Errorf("%s is %s (consistent %d, total %d), want %s", tt.code, got, consistent, total, tt.want)
			}
		})
	}
}

// Naming counts where a name was checked. Code without one, such as the type declarations
// of a library in JavaScript, has no value: a 0 would be the worst score.
func TestNamingConsistency_AvailableOnlyWithNames(t *testing.T) {
	tests := []struct {
		name, file, code string
		lang             types.Language
		available        bool
		want             float64
	}{
		{"TypeScript with names", "a.ts", "function loadUser() {}\nfunction load_user() {}\n", types.LangTypeScript, true, 50},
		{"TypeScript without names", "a.ts", "export const size = 21\n", types.LangTypeScript, false, 0},
		{"Python with names", "a.py", "def load_user():\n    pass\n\ndef loadUser():\n    pass\n", types.LangPython, true, 50},
		{"Python without names", "a.py", "size = 21\n", types.LangPython, false, 0},
	}

	analyzer := NewC2Analyzer(newTestParser(t))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, tt.file)
			if err := os.WriteFile(path, []byte(tt.code), 0o644); err != nil {
				t.Fatal(err)
			}
			result, err := analyzer.Analyze([]*types.AnalysisTarget{{
				Language: tt.lang,
				RootDir:  dir,
				Files:    []types.SourceFile{{Path: path, RelPath: tt.file, Language: tt.lang, Class: types.ClassSource}},
			}})
			if err != nil {
				t.Fatal(err)
			}

			got := result.Metrics["c2"].(*types.C2Metrics).Aggregate
			if available := !got.Unavailable["naming_consistency"]; available != tt.available || got.NamingConsistency != tt.want {
				t.Errorf("naming = %v, available %v, want %v, %v", got.NamingConsistency, available, tt.want, tt.available)
			}
		})
	}
}
