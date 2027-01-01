package output

import (
	"bytes"
	"regexp"
	"slices"
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// Maps are walked in a random order, so each case is rendered several times.
const orderRuns = 50

var languageName = regexp.MustCompile(`(?m)^    (go|python|typescript):`)

// languagesIn returns the languages at the start of a line, in the order printed.
func languagesIn(text string) []string {
	var languages []string
	for _, match := range languageName.FindAllStringSubmatch(text, -1) {
		languages = append(languages, match[1])
	}
	return languages
}

func TestRender_LanguagesInFixedOrder(t *testing.T) {
	summary := &types.ScanResult{PerLanguage: map[types.Language]int{
		types.LangTypeScript: 1, types.LangPython: 2, types.LangGo: 3,
	}}
	c2 := &types.AnalysisResult{Category: "C2", Metrics: map[string]types.CategoryMetrics{"c2": &types.C2Metrics{
		Aggregate: &types.C2LanguageMetrics{},
		PerLanguage: map[types.Language]*types.C2LanguageMetrics{
			types.LangTypeScript: {}, types.LangPython: {}, types.LangGo: {},
		},
	}}}
	want := []string{"go", "python", "typescript"}

	for range orderRuns {
		var header, breakdown bytes.Buffer
		renderPerLanguageCounts(&header, summary)
		renderC2(&breakdown, c2, true)
		if got := languagesIn(header.String()); !slices.Equal(got, want) {
			t.Fatalf("header: got %v, want %v", got, want)
		}
		if got := languagesIn(breakdown.String()); !slices.Equal(got, want) {
			t.Fatalf("C2 breakdown: got %v, want %v", got, want)
		}
	}
}

func TestFormatLanguageBreakdown_TiesComeByName(t *testing.T) {
	breakdown := map[types.Language]float64{types.LangTypeScript: 40, types.LangPython: 30, types.LangGo: 30}
	for range orderRuns {
		if got, want := formatLanguageBreakdown(breakdown), "Typescript 40.0%, Go 30.0%, Python 30.0%"; got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
}

func TestRenderC1TopFunctions_TiesComeByFileThenLine(t *testing.T) {
	functions := []types.FunctionMetric{
		{File: "b.py", Line: 1, Complexity: 2},
		{File: "a.py", Line: 9, Complexity: 2},
		{File: "a.py", Line: 3, Complexity: 2},
		{File: "c.py", Line: 1, Complexity: 5},
	}
	var out bytes.Buffer
	renderC1TopFunctions(&out, functions,
		func(a, b types.FunctionMetric) bool { return a.Complexity > b.Complexity },
		func(f types.FunctionMetric) string { return f.File + string(rune('0'+f.Line)) + " " })
	if got, want := out.String(), "c.py1 a.py3 a.py9 b.py1 "; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
