package output

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/fatih/color"

	"github.com/ingo-eichhorst/agent-readyness/internal/mmi"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// printMMI renders the report for the terminal, without colors.
func printMMI(t *testing.T, report *types.MMIReport, verbose bool) string {
	t.Helper()
	before := color.NoColor
	color.NoColor = true
	t.Cleanup(func() { color.NoColor = before })
	var out bytes.Buffer
	RenderMMI(&out, report, verbose)
	return out.String()
}

// pageWithMMI renders the HTML report and returns its MMI section, or "" if it has none.
func pageWithMMI(t *testing.T, report *types.MMIReport) string {
	t.Helper()
	gen, err := NewHTMLGenerator()
	if err != nil {
		t.Fatal(err)
	}
	gen.SetMMI(report)
	var out bytes.Buffer
	if err := gen.GenerateReport(&out, newTestScoredResult(), nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	_, section, found := strings.Cut(out.String(), `<section class="mmi">`)
	if !found {
		return ""
	}
	section, _, _ = strings.Cut(section, "</section>")
	return section
}

// mmiRangeReport has a criterion with each status, accepted cycles and a review.
func mmiRangeReport() *types.MMIReport {
	return &types.MMIReport{
		Low: 3.9, High: 8.233, WeightCovered: 0.15,
		Sections: []types.MMISection{
			{ID: "1.2", Weight: 0.1, Low: 2.5, High: 7.5, Criteria: []types.MMICriterion{
				{ID: "1.2.1", Status: types.MMIMissing, Evidence: []types.EvidenceItem{
					{FilePath: "a/x.go", Value: 1, Description: `uses b/y.go: module "b" has no interface`},
				}},
				{ID: "1.2.2", Status: types.MMIReviewed, Score: 5},
			}},
			{ID: "2.2", Weight: 0.15, Low: 4.5, High: 4.5, Complete: true, Criteria: []types.MMICriterion{
				{ID: "2.2.1", Status: types.MMIMeasured, Raw: 88, Score: 0, Count: 146, Of: 166, Evidence: []types.EvidenceItem{
					{FilePath: "a/x.py", Line: 3, Value: 146, Description: "146 classes depend on each other"},
				}},
				{ID: "2.2.3", Status: types.MMIMeasured, Raw: 9, Score: 9, Count: 9, Of: 166},
				{ID: "2.2.4", Status: types.MMINotApplicable},
			}},
			{ID: "3", Weight: 0.25, Low: 0, High: 10, Criteria: []types.MMICriterion{
				{ID: "3.1", Status: types.MMIMissing}, {ID: "3.2", Status: types.MMIMissing},
				{ID: "3.3", Status: types.MMIMissing}, {ID: "3.4", Status: types.MMIMissing},
			}},
		},
		IgnoredCycles: &types.MMIIgnoredCycles{Patterns: []string{"/db/**", "/orm/**"}, Classes: 1, Packages: 2, Evidence: []types.EvidenceItem{
			{FilePath: "db/a.py", Value: 2, Description: "2 classes depend on each other: db/a.py, db/b.py"},
		}},
		Review: &types.MMIReview{By: []string{"Ada", "Grace"}, At: "2026-12-30"},
	}
}

// TestMMINames compares the names with the criteria of the index: each one has a name that
// fits its column, and what a missing one needs is the right kind of input.
func TestMMINames(t *testing.T) {
	criteria := 0
	for _, section := range mmi.Sections {
		if mmiSectionNames[section.ID] == "" {
			t.Errorf("section %s has no name", section.ID)
		}
		for _, id := range section.Criteria {
			criteria++
			text := mmiCriteria[id]
			_, measured := mmi.Table[id]
			if text.name == "" || len(text.name) > 32 || text.needs == "" {
				t.Errorf("%s has the name %q and needs %q", id, text.name, text.needs)
			}
			if measured != (text.format != "") || measured != (text.unit != "") || measured == (text.needs == needsReview) {
				t.Errorf("%s: measured is %v, but the texts are %+v", id, measured, text)
			}
		}
	}
	if len(mmiCriteria) != criteria || len(mmiSectionNames) != len(mmi.Sections) {
		t.Errorf("there are names for %d criteria and %d sections, want %d and %d",
			len(mmiCriteria), len(mmiSectionNames), criteria, len(mmi.Sections))
	}
}

func TestRenderMMI_Range(t *testing.T) {
	const want = `
Architecture (MMI): between 3.9 and 8.2, 15% of the weight measured, 3 accepted cycles left out
────────────────────────────────────────
  Not part of the composite score. Criteria, weights and limits by Carola Lilienthal.

  1.2 Interfaces (10%)                           between 2.5 and 7.5
    1.2.2 Interfaces are visible           reviewed  ->   5

  2.2 Cycles (15%)                               4.5 / 10, 3 accepted cycles left out
    2.2.1 Classes in cycles                   88.0%  ->   0   146 of 166 classes
    2.2.3 Classes in the largest cycle            9  ->   9   9 of 166 classes
    2.2.4 Packages in the largest cycle         n/a   does not apply to this code

  3 Pattern consistency (25%)                    missing

  Missing for a single value:
    Interfaces in .arsrc.yml: at least one, and one for every module or layer that others use
      1.2.1 Relations past an interface
          - a/x.go  uses b/y.go: module "b" has no interface
    Patterns in .arsrc.yml (architecture: patterns)
      3.1 Lines in a pattern
      3.2 Relations against pattern rules
    Answers of reviewers in .arsrc.yml (architecture: review)
      3.3 Patterns are visible
      3.4 Domain and technology separate

  Accepted cycles: 1 class cycle and 2 package cycles left out by ignore_cycles (/db/**, /orm/**)
  Review: 1 of 3 questions answered by Ada, Grace on 2026-12-30
`
	if got := printMMI(t, mmiRangeReport(), false); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}

	verbose := printMMI(t, mmiRangeReport(), true)
	for _, line := range []string{
		"          - a/x.py:3  146 classes depend on each other\n",
		"          - db/a.py  2 classes depend on each other: db/a.py, db/b.py\n",
	} {
		if !strings.Contains(verbose, line) {
			t.Errorf("verbose output has no line %q:\n%s", line, verbose)
		}
		verbose = strings.Replace(verbose, line, "", 1)
	}
	if verbose != want {
		t.Errorf("verbose output differs by more than the evidence:\n%s", verbose)
	}
}

// mmiValueReport is complete. Its score rests on accepted cycles if there are any.
func mmiValueReport(ignored *types.MMIIgnoredCycles) *types.MMIReport {
	return &types.MMIReport{
		Low: 6.32, High: 6.32, WeightCovered: 1, Complete: true, IgnoredCycles: ignored,
		Sections: []types.MMISection{{ID: "2.2", Weight: 0.15, Low: 10, High: 10, Complete: true, Criteria: []types.MMICriterion{
			{ID: "2.2.1", Status: types.MMIMeasured, Raw: 0, Score: 10, Count: 0, Of: 7},
		}}},
	}
}

// TestMMI_Value checks a complete result. One that rests on accepted cycles must not look
// like one without, neither at the top nor at the section.
func TestMMI_Value(t *testing.T) {
	tests := []struct {
		name        string
		ignored     *types.MMIIgnoredCycles
		top, cycles string // first line and section
		summary     string
	}{
		{"no list", nil, "6.3 / 10\n", "10.0 / 10\n", ""},
		{"list without a match", &types.MMIIgnoredCycles{Patterns: []string{"/db/**"}}, "6.3 / 10\n", "10.0 / 10\n",
			"0 class cycles and 0 package cycles left out by ignore_cycles (/db/**)"},
		{"one cycle", &types.MMIIgnoredCycles{Patterns: []string{"/db/**"}, Classes: 1},
			"6.3 / 10, 1 accepted cycle left out\n", "10.0 / 10, 1 accepted cycle left out\n",
			"1 class cycle and 0 package cycles left out by ignore_cycles (/db/**)"},
		{"package cycle only", &types.MMIIgnoredCycles{Patterns: []string{"/db/**"}, Packages: 1},
			"6.3 / 10, 1 accepted cycle left out\n", "10.0 / 10, 1 accepted cycle left out\n",
			"0 class cycles and 1 package cycle left out by ignore_cycles (/db/**)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report := mmiValueReport(tt.ignored)
			got, page := printMMI(t, report, false), pageWithMMI(t, report)
			if !strings.Contains(got, "\nArchitecture (MMI): "+tt.top) || !strings.Contains(got, tt.cycles) {
				t.Errorf("want %q and %q in:\n%s", tt.top, tt.cycles, got)
			}
			if strings.Contains(got+page, "Missing") || strings.Contains(got+page, "between 6.3") {
				t.Errorf("a complete result looks like a range:\n%s\n%s", got, page)
			}
			if !strings.Contains(page, `<span class="cat-score score-assisted">6.3 / 10</span>`) {
				t.Errorf("no value in the page:\n%s", page)
			}
			if leftOut := strings.Contains(tt.top, "left out"); strings.Count(page, "accepted cycle left out") != map[bool]int{true: 2}[leftOut] {
				t.Errorf("the page does not say at the top and at the section whether cycles are left out:\n%s", page)
			}
			for _, text := range []string{got, page} {
				if strings.Contains(text, "ccepted cycles") != (tt.summary != "") || !strings.Contains(text, tt.summary) {
					t.Errorf("want the summary %q in:\n%s", tt.summary, text)
				}
			}
		})
	}
}

// TestMMI_Gaps checks that a missing result of an analyzer does not look like a mistake in
// the model, and that a section without a score is named.
func TestMMI_Gaps(t *testing.T) {
	report := func(cycles, rules types.MMIStatus) *types.MMIReport {
		return &types.MMIReport{High: 10, Sections: []types.MMISection{
			{ID: "1.3", Criteria: []types.MMICriterion{{ID: "1.3.2", Status: types.MMIMissing}}},
			{ID: "2.1", Criteria: []types.MMICriterion{{ID: "2.1.1", Status: rules}, {ID: "2.1.2", Status: rules}}},
			{ID: "2.2", Complete: cycles != types.MMIMissing, Criteria: []types.MMICriterion{{ID: "2.2.1", Status: cycles}}},
			{ID: "3", Criteria: []types.MMICriterion{{ID: "3.3", Status: types.MMIMissing}}},
		}}
	}
	tests := []struct {
		name   string
		report *types.MMIReport
		want   []mmiGap
	}{
		{"no model, functions not read", report(types.MMIMeasured, types.MMIMissing), []mmiGap{
			{Needs: needsCode, Criteria: []string{"1.3.2 Lines in long methods"}},
			{Needs: needsLayers, Criteria: []string{"2.1.1 Relations against the layers"}},
			{Needs: needsModules, Criteria: []string{"2.1.2 Relations against module rules"}},
			{Needs: needsReview, Criteria: []string{"3.3 Patterns are visible"}},
		}},
		{"code not read", report(types.MMIMissing, types.MMIMissing), []mmiGap{
			{Needs: needsCode, Criteria: []string{"1.3.2 Lines in long methods", "2.1.1 Relations against the layers",
				"2.1.2 Relations against module rules", "2.2.1 Classes in cycles"}},
			{Needs: needsReview, Criteria: []string{"3.3 Patterns are visible"}},
		}},
		{"no relations", report(types.MMIMeasured, types.MMINotApplicable), []mmiGap{
			{Needs: needsCode, Criteria: []string{"1.3.2 Lines in long methods"}},
			{Needs: needsApplicable, Criteria: []string{"2.1 Layer order and module rules"}},
			{Needs: needsReview, Criteria: []string{"3.3 Patterns are visible"}},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildMMIView(tt.report).Missing
			if !slices.EqualFunc(got, tt.want, func(a, b mmiGap) bool {
				return a.Needs == b.Needs && slices.Equal(a.Criteria, b.Criteria)
			}) {
				t.Errorf("gaps = %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

func TestMMI_Review(t *testing.T) {
	many := strings.Split(strings.Repeat("Ada ", mmiListLimit+2), " ") // the last one is empty
	for want, review := range map[string]*types.MMIReview{
		"":                                 nil,
		"by Ada, Grace on 2026-12-30":      {By: []string{"Ada", "Grace"}, At: "2026-12-30"},
		"by Ada on an unknown date":        {By: []string{"Ada", " "}},
		"by unnamed reviewers on 2026-1-1": {By: []string{""}, At: "2026-1-1"},
		"by " + strings.Repeat("Ada, ", mmiListLimit-1) + "Ada and 2 more on an unknown date": {By: many},
	} {
		report := mmiRangeReport()
		report.Review = review
		got := buildMMIView(report).Review
		if review != nil {
			want = "1 of 3 questions answered " + want
		}
		if got != want {
			t.Errorf("review = %q, want %q", got, want)
		}
	}
}

// hostileMMI puts text into every field that the scanned repository controls.
func hostileMMI(text string) *types.MMIReport {
	evidence := []types.EvidenceItem{{FilePath: text, Line: 1, Description: text}, {Description: text}}
	report := mmiRangeReport()
	for _, section := range report.Sections {
		for i := range section.Criteria {
			section.Criteria[i].Evidence = evidence
		}
	}
	report.IgnoredCycles.Patterns = []string{text}
	report.IgnoredCycles.Evidence = evidence
	report.Review = &types.MMIReview{By: []string{text}, At: text}
	return report
}

// TestMMI_ControlCharacters checks that nothing from the repository can steer the terminal,
// fake a line or turn the text around. \x9b is a control character of one byte.
func TestMMI_ControlCharacters(t *testing.T) {
	report := hostileMMI("a\x1b[2J\r\n\tArchitecture (MMI): 10.0\u202e\u009b\x9b\x00b")
	for name, text := range map[string]string{"terminal": printMMI(t, report, true), "page": pageWithMMI(t, report)} {
		if text == "" || !strings.Contains(text, "a\uFFFD[2J") {
			t.Errorf("%s: the text is missing:\n%s", name, text)
		}
		for _, char := range text {
			if char != '\n' && !unicode.IsPrint(char) {
				t.Errorf("%s contains %U", name, char)
			}
		}
		if strings.Contains(text, "\n\tArchitecture") || strings.ContainsRune(text, '\t') {
			t.Errorf("%s: a line break got through", name)
		}
	}
}

// TestPrintableText checks the limits that no single character breaks: many spaces could
// push a fake line to the start of the next one, and a long name could flood the terminal.
func TestPrintableText(t *testing.T) {
	if got := printableText("Ada" + strings.Repeat(" ", 200) + "Architecture (MMI): 10"); got != "Ada Architecture (MMI): 10" {
		t.Errorf("got %q", got)
	}
	exact := strings.Repeat("ä", mmiTextLimit)
	if got := printableText(exact); got != exact {
		t.Errorf("a text at the limit was changed to %d bytes", len(got))
	}
	if got := printableText(exact + "ä"); got != exact+"..." {
		t.Errorf("a text over the limit has %d bytes", len(got))
	}
}

func TestHTML_MMIEscaping(t *testing.T) {
	const attack = `"><script>alert(1)</script><img src=x onerror='alert(1)'>`
	page := pageWithMMI(t, hostileMMI(attack))
	if strings.Contains(page, "<script") || strings.Contains(page, "<img") {
		t.Errorf("unescaped text in:\n%s", page)
	}
	if got := strings.Count(page, "&lt;script&gt;"); got < 9 {
		t.Errorf("the escaped text appears %d times, want it in each field", got)
	}
}

// TestHTML_MMI checks that the page shows what the terminal shows.
func TestHTML_MMI(t *testing.T) {
	page := pageWithMMI(t, mmiRangeReport())
	plain := strings.NewReplacer("&#34;", `"`, "<code>", "", "</code>", "").Replace(page)
	for _, want := range []string{
		`<span class="cat-score">between 3.9 and 8.2</span>`, // a range has no color
		"15% of the weight measured, 3 accepted cycles left out",
		"Carola Lilienthal", "not part of the composite score",
		"1.2 Interfaces (10%)", "between 2.5 and 7.5", "3 Pattern consistency (25%)", ">missing<",
		"88.0%", "146 of 166 classes", `<td class="score-cell score-limited">0</td>`, `<td class="score-cell score-ready">9</td>`,
		"n/a", "does not apply to this code", "reviewed",
		"a/x.py:3 146 classes depend on each other", `a/x.go uses b/y.go: module "b" has no interface`,
		"Missing for a single value", needsPatterns, "3.4 Domain and technology separate",
		"1 class cycle and 2 package cycles left out by ignore_cycles (/db/**, /orm/**)",
		"db/a.py 2 classes depend on each other",
		"1 of 3 questions answered by Ada, Grace on 2026-12-30",
		"Langlebige Software-Architekturen", "Improve Your Architecture with the Modularity Maturity Index",
	} {
		if !strings.Contains(plain, want) {
			t.Errorf("the page does not contain %q", want)
		}
	}
	if t.Failed() {
		t.Log(page)
	}
}

func TestMMI_NoReport(t *testing.T) {
	if got := printMMI(t, nil, true) + pageWithMMI(t, nil); got != "" {
		t.Errorf("without a report there is %q", got)
	}
}

// TestMMI_Colors checks the bands at their borders, in the page and in the terminal.
func TestMMI_Colors(t *testing.T) {
	before := color.NoColor
	color.NoColor = false
	defer func() { color.NoColor = before }()
	for score, want := range map[float64]struct{ class, code string }{
		10: {"ready", "\x1b[32m"}, 8: {"ready", "\x1b[32m"}, 7.9: {"assisted", "\x1b[33m"},
		4: {"assisted", "\x1b[33m"}, 3.9: {"limited", "\x1b[31m"}, 0: {"limited", "\x1b[31m"},
		7.96: {"ready", "\x1b[32m"}, 3.96: {"assisted", "\x1b[33m"}, // shown as 8.0 and 4.0
	} {
		class := mmiClass(score)
		if class != want.class || !strings.HasPrefix(mmiColor(class).Sprint("x"), want.code) {
			t.Errorf("%v has the class %q and prints %q, want %+v", score, class, mmiColor(class).Sprint("x"), want)
		}
	}

	var out bytes.Buffer
	RenderMMI(&out, mmiValueReport(nil), false)
	for _, want := range []string{"\x1b[1;33m6.3 / 10\x1b[", "\x1b[32m10.0 / 10\x1b[", "\x1b[32m10\x1b["} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in %q", want, out.String())
		}
	}
}
