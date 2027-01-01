package c2

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/internal/parser"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// Small files that count as 10 lines each, so that every language weighs the same. ARS counts
// one line more if a Python or TypeScript file ends with a line break.
var sampleFiles = map[types.Language]struct{ name, code string }{
	// naming 100, null safety 100, strict
	types.LangGo: {"main.go", `package main

func main() {
	run()
}

func run() {
	println("a")
	println("b")
}
`},
	// naming 50, null safety not measured, not strict
	types.LangPython: {"app.py", `def load_user():
    return None


def loadUser():
    return None


load_user()
loadUser()`},
	// naming not measured, null safety 50, strict
	types.LangTypeScript: {"limits.ts", `export const a = true
export const b = true
export const c = true
export const d = true
export const e = true
export const f = true
export const g = true
export const h = true
export const i = true
export const j = true`},
}

// analyzeSample writes a project with one file per language and returns its aggregate.
func analyzeSample(t *testing.T, languages ...types.Language) *types.C2LanguageMetrics {
	t.Helper()
	dir := t.TempDir()
	write := func(name, code string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(code), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}

	analyzer := NewC2Analyzer(newTestParser(t))
	var targets []*types.AnalysisTarget
	for _, lang := range languages {
		file := sampleFiles[lang]
		path := write(file.name, file.code)
		targets = append(targets, &types.AnalysisTarget{
			Language: lang,
			RootDir:  dir,
			Files:    []types.SourceFile{{Path: path, RelPath: file.name, Language: lang, Class: types.ClassSource}},
		})
	}
	write("tsconfig.json", `{"compilerOptions": {"strict": true}}`)
	if slices.Contains(languages, types.LangGo) {
		write("go.mod", "module example.com/sample\n\ngo 1.21\n")
		pkgs, err := (&parser.GoPackagesParser{}).Parse(dir)
		if err != nil {
			t.Fatal(err)
		}
		analyzer.SetGoPackages(pkgs)
	}

	result, err := analyzer.Analyze(targets)
	if err != nil {
		t.Fatal(err)
	}
	return result.Metrics["c2"].(*types.C2Metrics).Aggregate
}

// Each metric is the average over the languages that measure it. Python does not measure
// null safety, and the TypeScript file has no name to check.
func TestC2Analyzer_SeveralLanguages(t *testing.T) {
	const golang, python, typescript = types.LangGo, types.LangPython, types.LangTypeScript
	tests := []struct {
		name       string
		languages  []types.Language
		naming     float64
		nullSafety float64
		strictness float64
	}{
		{"Go and Python", []types.Language{golang, python}, 75, 100, 0.5},
		{"Go and TypeScript", []types.Language{golang, typescript}, 100, 75, 1},
		{"Python and TypeScript", []types.Language{python, typescript}, 50, 50, 0.5},
		{"all three", []types.Language{golang, python, typescript}, 75, 75, 2.0 / 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := analyzeSample(t, tt.languages...)
			if got.NamingConsistency != tt.naming || got.NullSafety != tt.nullSafety || got.TypeStrictness != tt.strictness {
				t.Errorf("naming = %v, null safety = %v, strictness = %v, want %v, %v, %v",
					got.NamingConsistency, got.NullSafety, got.TypeStrictness, tt.naming, tt.nullSafety, tt.strictness)
			}
			if len(got.Unavailable) > 0 {
				t.Errorf("Unavailable = %v, want none", got.Unavailable)
			}
			if want := 10 * len(tt.languages); got.LOC != want {
				t.Errorf("LOC = %d, want %d", got.LOC, want)
			}
		})
	}
}

func TestAggregateC2Metrics_Unavailable(t *testing.T) {
	noNaming := map[string]bool{"naming_consistency": true}
	noNamingNoNull := map[string]bool{"naming_consistency": true, "null_safety": true}
	tests := []struct {
		name       string
		perLang    map[types.Language]*types.C2LanguageMetrics
		want       map[string]bool
		nullSafety float64
	}{
		{"no language measures it", map[types.Language]*types.C2LanguageMetrics{
			types.LangPython:     {LOC: 30, Unavailable: noNamingNoNull},
			types.LangTypeScript: {LOC: 10, NullSafety: 60, Unavailable: noNaming},
		}, noNaming, 60},
		// A language without source files, for example with nothing but tests, says nothing
		// about what it measures.
		{"the other language has no code", map[types.Language]*types.C2LanguageMetrics{
			types.LangPython:     {LOC: 30, Unavailable: noNamingNoNull},
			types.LangTypeScript: {},
		}, noNamingNoNull, 0},
		{"weighted by lines", map[types.Language]*types.C2LanguageMetrics{
			types.LangGo:         {LOC: 30, NullSafety: 100},
			types.LangPython:     {LOC: 500, Unavailable: map[string]bool{"null_safety": true}},
			types.LangTypeScript: {LOC: 10, NullSafety: 60},
		}, nil, 90},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := aggregateC2Metrics(tt.perLang)
			if !maps.Equal(got.Unavailable, tt.want) || got.NullSafety != tt.nullSafety {
				t.Errorf("unavailable = %v, null safety = %v, want %v, %v", got.Unavailable, got.NullSafety, tt.want, tt.nullSafety)
			}
		})
	}
}

// Strict mode in every language is strict, whatever the sizes: the terminal shows
// "off" for anything below 1.
func TestAggregateC2Metrics_StrictInEveryLanguage(t *testing.T) {
	for loc := 1; loc < 200; loc++ {
		got := aggregateC2Metrics(map[types.Language]*types.C2LanguageMetrics{
			types.LangGo:         {LOC: loc, TypeStrictness: 1},
			types.LangPython:     {LOC: 3, TypeStrictness: 1},
			types.LangTypeScript: {LOC: 7, TypeStrictness: 1},
		})
		if got.TypeStrictness != 1 {
			t.Fatalf("TypeStrictness = %v with %d lines of Go, want 1", got.TypeStrictness, loc)
		}
	}
}
