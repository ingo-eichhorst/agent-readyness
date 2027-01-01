package output

import (
	"bytes"
	"strings"
	"testing"

	"github.com/fatih/color"

	"github.com/ingo-eichhorst/agent-readyness/internal/termtext"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// renderNamed prints all sections with name in every field that the scanned repository
// controls. The MMI section has tests of its own.
func renderNamed(t *testing.T, name string) string {
	t.Helper()
	noColor := color.NoColor
	color.NoColor = true
	defer func() { color.NoColor = noColor }()

	entity := types.MetricSummary{Avg: 1, Max: 2, MaxEntity: name}
	metrics := map[string]types.CategoryMetrics{
		"c1": &types.C1Metrics{
			CyclomaticComplexity: entity, FunctionLength: entity, FileSize: entity,
			Functions: []types.FunctionMetric{{Package: name, Name: name, File: name, Line: 1}},
		},
		"c3": &types.C3Metrics{
			CircularDeps: [][]string{{name, name}},
			DeadExports:  []types.DeadExport{{Package: name, Name: name, File: name, Line: 1, Kind: "func"}},
		},
		"c5": &types.C5Metrics{
			Available:    true,
			TopHotspots:  []types.FileChurn{{Path: name}},
			CoupledPairs: []types.CoupledPair{{FileA: name, FileB: name}},
		},
		"c6": &types.C6Metrics{TestFunctions: []types.TestFunctionMetric{{Package: name, Name: name, File: name, Line: 1}}},
		"c7": &types.C7Metrics{
			Available:   true,
			TaskResults: []types.C7TaskResult{{TaskName: "Task", Reasoning: "read " + name}},
			MetricResults: []types.C7MetricResult{{DebugSamples: []types.C7DebugSample{
				{Description: "Exported identifier " + name, FilePath: name, Error: "open " + name},
			}}},
		},
	}
	var results []*types.AnalysisResult
	for _, category := range []string{"C1", "C3", "C5", "C6", "C7"} {
		results = append(results, &types.AnalysisResult{Category: category, Metrics: metrics})
	}
	scan := &types.ScanResult{RootDir: "/tmp/" + name, Files: []types.DiscoveredFile{
		{RelPath: name}, {RelPath: name, Class: types.ClassExcluded, ExcludeReason: "vendor"},
	}}

	var out bytes.Buffer
	RenderSummary(&out, scan, results, true)
	RenderC7Debug(&out, results)
	return out.String()
}

// TestRender_Names puts a name into every place. The output must be the one for a harmless
// name, with the characters that could steer the terminal replaced and the rest as it is.
func TestRender_Names(t *testing.T) {
	const harmless = "HARMLESS"
	template := renderNamed(t, harmless)
	if got, want := strings.Count(template, harmless), 27; got != want {
		t.Fatalf("the name appears %d times, want %d:\n%s", got, want, template)
	}
	for name, shown := range map[string]string{
		"b\x1b[2Jx.go":           "b\uFFFD[2Jx.go",
		"d\u202egpj.go":          "d\uFFFDgpj.go",
		"src/u\u0308ber  ü.go":   "src/u\u0308ber  ü.go",
		strings.Repeat("ä", 4e3): strings.Repeat("ä", 4e3), // a path is not cut
	} {
		if got, want := renderNamed(t, name), strings.ReplaceAll(template, harmless, shown); got != want {
			t.Errorf("%.20q: got:\n%.3000q\nwant:\n%.3000q", name, got, want)
		}
	}

	// A message of another program shows a line break as a space, a name as U+FFFD.
	got := renderNamed(t, "c\nComposite 10")
	if strings.Count(got, "\n") != strings.Count(template, "\n") || strings.Contains(got, "\nComposite") {
		t.Errorf("a line break got through:\n%s", got)
	}
	if want := 25; strings.Count(got, "c\uFFFDComposite 10") != want || strings.Count(got, "c Composite 10") != 2 {
		t.Errorf("want the name %d times and twice in a message:\n%s", want, got)
	}
}

// Prompts and responses have lines of their own. None may look like a line of the report.
func TestRenderC7Debug_Text(t *testing.T) {
	const text = "Read a\x1b[2J\n  Composite Score:  10.0 / 10\r\n\tx := \"ü\""
	results := []*types.AnalysisResult{{Category: "C7", Metrics: map[string]types.CategoryMetrics{
		"c7": &types.C7Metrics{Available: true, MetricResults: []types.C7MetricResult{
			{DebugSamples: []types.C7DebugSample{{Prompt: text, Response: text}}},
		}},
	}}}
	var out bytes.Buffer
	RenderC7Debug(&out, results)
	const shown = "Read a\uFFFD[2J\n              Composite Score:  10.0 / 10\n                x := \"ü\"\n"
	for _, want := range []string{"  Prompt:   " + shown, "  Response: " + shown} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("want %q in:\n%q", want, out.String())
		}
	}
	if got := out.String(); termtext.Lines(got) != got {
		t.Errorf("a control character got through:\n%q", got)
	}
}
