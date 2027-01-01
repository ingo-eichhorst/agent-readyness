package mmi

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// repeats is how often a test asks for the same error. Go maps come in a random order.
const repeats = 30

// readModel reads the content of the `architecture` block.
func readModel(t *testing.T, block string) *Model {
	t.Helper()
	model, err := ReadModel([]byte("architecture:\n" + block))
	if err != nil {
		t.Fatalf("ReadModel: %v", err)
	}
	if model == nil {
		t.Fatal("ReadModel returned no model")
	}
	return model
}

// assertError checks that an error has the wanted text every time.
func assertError(t *testing.T, want string, run func() error) {
	t.Helper()
	for range repeats {
		if err := run(); err == nil || err.Error() != want {
			t.Fatalf("error:\n got %v\nwant %s", err, want)
		}
	}
}

func TestReadModel_NoBlock(t *testing.T) {
	for _, config := range []string{
		"", "# nothing\n", "version: 1\n", "architecture:\n", "version: 1\nlayer: {x: 1}\nbad: !!int foo\n",
	} {
		if model, err := ReadModel([]byte(config)); model != nil || err != nil {
			t.Errorf("%q: got %v, %v, want no model and no error", config, model, err)
		}
	}
	// A project without a block has a nil model.
	var model *Model
	if err := model.Check([]string{"a.go"}); err != nil {
		t.Errorf("Check without a model: %v", err)
	}
}

// TestReadModel_Errors has one case for each rule that does not need the source files.
// The cases with several mistakes check that the first one of the file is named.
func TestReadModel_Errors(t *testing.T) {
	const fine = "  - {name: a, match: [/a/**]}\n"
	tests := []struct{ name, block, want string }{
		{"unknown key", "  layer: []\n  modul: []\n", "yaml: unmarshal errors:\n" +
			"  line 2: field layer not found in type mmi.architecture\n  line 3: field modul not found in type mmi.architecture"},
		{"unknown key in a layer", "  layers:\n  - {name: a, match: [/a/**], uses: []}\n",
			"yaml: unmarshal errors:\n  line 3: field uses not found in type mmi.layer"},
		{"unknown key in a module", "  modules:\n  - {name: a, mach: [/a/**]}\n",
			"yaml: unmarshal errors:\n  line 3: field mach not found in type mmi.module"},
		{"unknown question", "  review: {clear: yes}\n",
			"yaml: unmarshal errors:\n  line 2: field clear not found in type mmi.review"},
		{"key given twice", "  layers: []\n  layers: []\n",
			"yaml: unmarshal errors:\n  line 3: mapping key \"layers\" already defined at line 2"},

		{"no leading slash", "  layers:\n  - {name: a, match: [/a/**, cmd/**, x/**]}\n",
			`architecture: layers: "a": the pattern "cmd/**" must start with "/"`},
		{"negated", "  modules:\n  - {name: a, match: ['!/a/**']}\n",
			`architecture: modules: "a": the pattern "!/a/**" must start with "/"`},
		{"outside of the root", "  patterns:\n  - {name: a, match: [/../other/**]}\n",
			`architecture: patterns: "a": the pattern "/../other/**" must not contain ".."`},
		{"range", "  modules:\n  - {name: a, match: ['/c[1-3]/**']}\n", `architecture: modules: "a": the pattern "/c[1-3]/**" ` +
			`has a "[": ranges such as [a-z] are not supported, write "\[" for the character`},
		{"open escape", "  modules:\n  - {name: a, match: ['/a\\']}\n",
			`architecture: modules: "a": the pattern "/a\\" must not end with "\"`},
		{"interface", "  modules:\n  - {name: a, match: [/a/**], interface: [a/x.go]}\n",
			`architecture: modules: interface of "a": the pattern "a/x.go" must start with "/"`},
		{"ignore_cycles", "  ignore_cycles: [/a/**, b/**]\n",
			`architecture: ignore_cycles: the pattern "b/**" must start with "/"`},

		{"no name", "  layers:\n" + fine + "  - {match: [/b/**]}\n", "architecture: layers: layer 2 has no name"},
		{"no patterns", "  modules:\n  - {name: a}\n  - {name: b}\n", `architecture: modules: "a" has no match patterns`},
		{"same name", "  modules:\n" + fine + fine, `architecture: modules: two entries have the name "a"`},
		{"escape sequence in a name", "  layers:\n  - {name: \"a\\e[2J\", match: [/a/**]}\n",
			`architecture: layers: the name "a\x1b[2J" has characters that cannot be printed`},
		{"uses names no block", "  modules:\n" + fine + "  - {name: b, match: [/b/**], uses: [a, c, d]}\n",
			`architecture: modules: "b" uses "c", but there is no module with this name`},
		{"uses names a block of another view", "  layers:\n  - {name: l, match: [/l/**]}\n  patterns:\n  - {name: p, match: [/p/**], uses: [l]}\n",
			`architecture: patterns: "p" uses "l", but there is no pattern with this name`},

		{"true is no answer", "  review: {patterns_visible: true, clear_responsibilities: maybe}\n",
			`architecture: review: clear_responsibilities is "maybe", want yes, partial or no`},
		{"a boolean is no answer", "  review: {patterns_visible: true}\n",
			`architecture: review: patterns_visible is "true", want yes, partial or no`},
		{"date", "  review: {reviewed_at: yesterday}\n",
			`architecture: review: reviewed_at is "yesterday", want a date such as 2026-12-30`},
		{"reviewer", "  review: {reviewed_by: [\"a\\tb\"]}\n",
			`architecture: review: the name "a\tb" in reviewed_by has characters that cannot be printed`},
		{"too many patterns", "  ignore_cycles: [/" + strings.Repeat("a", maxPatternLength) + "]\n",
			"architecture: all patterns together have 100001 characters, the limit is 100000"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertError(t, tt.want, func() error {
				model, err := ReadModel([]byte("architecture:\n" + tt.block))
				if model != nil {
					t.Fatal("got a model next to the error")
				}
				return err
			})
		})
	}
}

// TestReadModel_Answers checks that YAML does not read yes and no as true and false.
func TestReadModel_Answers(t *testing.T) {
	model := readModel(t, `
  review:
    clear_responsibilities: partial
    folders_mirror_architecture: yes
    interfaces_visible: no
    domain_and_technical_separate: "yes"
    reviewed_by: [Ada, Grace H.]
    reviewed_at: 2026-12-30
`)
	want := map[string]string{"1.1.5": "partial", "1.1.6": "yes", "1.2.2": "no", "3.4": "yes"}
	if fmt.Sprint(model.answers) != fmt.Sprint(want) {
		t.Errorf("answers = %v, want %v", model.answers, want)
	}
	if model.review == nil || !slices.Equal(model.review.By, []string{"Ada", "Grace H."}) || model.review.At != "2026-12-30" {
		t.Errorf("review = %+v", model.review)
	}
	if model := readModel(t, "  review: {reviewed_by: [Ada]}\n"); model.review != nil {
		t.Errorf("a review without answers: %+v, want none", model.review)
	}
}

// TestPathPatterns checks patterns against paths. The plain library fails the cases marked
// with (lib).
func TestPathPatterns(t *testing.T) {
	tests := []struct {
		pattern string
		matches []string
		others  []string
	}{
		{"/cmd/**", []string{"cmd/a.go", "cmd/x/a.go"}, []string{"internal/cmd/a.go", "cmdx/a.go", "cmd"}},
		{"/cmd", []string{"cmd/a.go"}, []string{"cmdx/a.go"}},
		{"/**", []string{"main.py", "a/b.py"}, nil}, // (lib)
		{"/*.py", []string{"main.py"}, []string{"a/b.py"}},
		{"/**/b.py", []string{"b.py", "a/b.py", "a/x/b.py"}, []string{"a/ab.py"}},
		{"/a/**/b.py", []string{"a/b.py", "a/x/y/b.py"}, []string{"ab/b.py"}},
		{"/c1_*/**", []string{"c1_code/a.go"}, []string{"c1_code.go", "c2/a.go"}},              // (lib)
		{"/extract_?.go", []string{"extract_a.go"}, []string{"extract_ab.go", "extract_/.go"}}, // (lib)
		{"/a.b/**", []string{"a.b/x.go"}, []string{"axb/x.go"}},
		{"/app/(auth)/**", []string{"app/(auth)/page.ts"}, []string{"app/auth/page.ts"}}, // (lib)
		{"/r/+page.ts", []string{"r/+page.ts"}, []string{"rr/page.ts"}},                  // (lib)
		{"/$lib|x/{a}^/**", []string{"$lib|x/{a}^/b.ts"}, []string{"x/a.ts"}},            // (lib)
		{`/app/\[slug\]/**`, []string{"app/[slug]/page.ts"}, []string{"app/s/page.ts"}},
		{`/a\*b.py`, []string{"a*b.py"}, []string{"axb.py"}},
		{`/a\?b.py`, []string{"a?b.py"}, []string{"axb.py", "ab.py"}}, // (lib)
		{`/\d/x.py`, []string{"d/x.py"}, []string{"1/x.py"}},          // (lib)
		{"/#a b/** ", []string{"#a b/x.py"}, []string{"a b/x.py"}},
	}
	for _, tt := range tests {
		patterns, err := compilePatterns([]string{"/no/match", tt.pattern})
		if err != nil {
			t.Errorf("%s: %v", tt.pattern, err)
			continue
		}
		for _, file := range tt.matches {
			if !(&matcher{}).covers(patterns, file) {
				t.Errorf("%s does not match %s", tt.pattern, file)
			}
		}
		for _, file := range tt.others {
			if (&matcher{}).covers(patterns, file) {
				t.Errorf("%s matches %s", tt.pattern, file)
			}
		}
	}
}

// TestPathPatterns_Work checks that patterns cannot stall a scan: work is limited, and a
// path that does not have the start of a pattern costs nothing.
func TestPathPatterns_Work(t *testing.T) {
	patterns, err := compilePatterns([]string{"/internal/a/**", "/**/*.py"})
	if err != nil {
		t.Fatal(err)
	}
	paths := &matcher{}
	if paths.covers(patterns[:1], "cmd/main.go"); paths.work != 0 {
		t.Errorf("work = %d for a path with another start, want 0", paths.work)
	}
	if paths.covers(patterns, "cmd/main.go"); paths.work != len("/**/*.py")*len("cmd/main.go") {
		t.Errorf("work = %d", paths.work)
	}

	model := readModel(t, "  layers:\n  - {name: a, match: ['/**/*.py']}\n")
	files := []string{"a.py", "b.py"}
	const want = "architecture: layers: the patterns take too long for this number of files; use fewer that start with a wildcard"
	assertError(t, want, func() error {
		_, err := model.layers.place(files, &matcher{work: maxMatchingWork - 1})
		return err
	})
	if _, err := model.layers.place(files, &matcher{work: maxMatchingWork - 2*len("/**/*.pya.py")*100}); err != nil {
		t.Errorf("below the limit: %v", err)
	}
}

// TestModel_Check compares models with files. Several mistakes give the same error every
// time: the first file in the order of paths, or the first block in the order of .arsrc.yml.
func TestModel_Check(t *testing.T) {
	files := []string{"z/late.py", "b/two.py", "a/one.py", "b/also.py"}
	tests := []struct{ name, block, want string }{
		{"a file in two blocks", `
  modules:
  - {name: all, match: [/**]}
  - {name: z, match: [/z/**]}
  - {name: b, match: [/b/**]}
`, `architecture: modules: "b/also.py" is in two blocks, "all" and "b"`},
		{"blocks without files", `
  layers:
  - {name: a, match: [/a/**]}
  - {name: y, match: [/y/**, /x/**]}
  - {name: c, match: [/c/**]}
`, `architecture: layers: "y" matches no source file (tests, generated files and files for other platforms do not count)`},
		{"interface without files", `
  patterns:
  - {name: a, match: [/a/**], interface: [/b/two.py]}
`, `architecture: patterns: the interface of "a" matches none of its source files`},
		{"layers come before modules", `
  modules:
  - {name: m, match: [/none/**]}
  layers:
  - {name: l, match: [/none/**]}
`, `architecture: layers: "l" matches no source file (tests, generated files and files for other platforms do not count)`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertError(t, tt.want, func() error {
				slices.Reverse(files)
				return readModel(t, tt.block).Check(files)
			})
		})
	}

	// The same file may be in one block of each view, and a pattern may match nothing as
	// long as its block has a file.
	model := readModel(t, `
  layers: [{name: x, match: [/a/**, /gone/**]}]
  modules: [{name: x, match: [/a/**]}]
  patterns: [{name: x, match: [/a/**]}]
`)
	if err := model.Check(files); err != nil {
		t.Errorf("Check: %v", err)
	}
}
