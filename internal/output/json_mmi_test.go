package output

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// renderMMI returns the mmi object of a JSON report without line breaks.
func renderMMI(t *testing.T, mmi *types.MMIReport) string {
	t.Helper()
	var out bytes.Buffer
	if err := RenderJSON(&out, BuildJSONReport(newTestScoredResult(), nil, false, false, nil, mmi)); err != nil {
		t.Fatalf("RenderJSON: %v", err)
	}
	var report map[string]json.RawMessage
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, report["mmi"]); err != nil {
		t.Fatalf("no mmi object: %v", err)
	}
	return compact.String()
}

// TestJSON_MMIRange checks every status while criteria are missing: what is not known is
// null and never 0, and evidence is a list even if it is empty.
func TestJSON_MMIRange(t *testing.T) {
	got := renderMMI(t, &types.MMIReport{
		Low: 2.15, High: 9.65, WeightCovered: 0.25,
		Sections: []types.MMISection{
			{ID: "1.2", Weight: 0.1, Low: 2.5, High: 7.5, Criteria: []types.MMICriterion{
				{ID: "1.2.1", Status: types.MMIMissing},
				{ID: "1.2.2", Status: types.MMIReviewed, Score: 5},
			}},
			{ID: "2.1", Weight: 0.15, Complete: true, Criteria: []types.MMICriterion{
				{ID: "2.1.1", Status: types.MMINotApplicable},
				{ID: "2.1.2", Status: types.MMIMeasured, Raw: 100, Score: 0, Count: 4, Of: 4, Evidence: []types.EvidenceItem{
					{FilePath: "a.go", Line: 3, Value: 1, Description: "a uses b"},
				}},
			}},
		},
	})
	want := `{"value":null,"range":[2.15,9.65],"weight_covered":0.25,"sections":[` +
		`{"id":"1.2","weight":0.1,"score":null,"criteria":[` +
		`{"id":"1.2.1","status":"missing","raw":null,"score":null,"count":null,"of":null,"evidence":[]},` +
		`{"id":"1.2.2","status":"reviewed","raw":null,"score":5,"count":null,"of":null,"evidence":[]}]},` +
		`{"id":"2.1","weight":0.15,"score":0,"criteria":[` +
		`{"id":"2.1.1","status":"not_applicable","raw":null,"score":null,"count":0,"of":0,"evidence":[]},` +
		`{"id":"2.1.2","status":"measured","raw":100,"score":0,"count":4,"of":4,"evidence":[` +
		`{"file_path":"a.go","line":3,"value":1,"description":"a uses b"}]}]}]}`
	if got != want {
		t.Errorf("mmi:\n got %s\nwant %s", got, want)
	}
}

func TestJSON_MMIValue(t *testing.T) {
	got := renderMMI(t, &types.MMIReport{Low: 7.5, High: 7.5, WeightCovered: 1, Complete: true})
	if want := `{"value":7.5,"range":[7.5,7.5],"weight_covered":1,"sections":[]}`; got != want {
		t.Errorf("mmi = %s, want %s", got, want)
	}
}

// TestJSON_MMIModel checks what an architecture block adds: the cycles left out and the
// reviewers. What is unknown is null or an empty list.
func TestJSON_MMIModel(t *testing.T) {
	const start = `{"value":null,"range":[0,10],"weight_covered":0,"sections":[]`
	tests := []struct {
		name   string
		report types.MMIReport
		want   string
	}{
		{"everything", types.MMIReport{
			IgnoredCycles: &types.MMIIgnoredCycles{Patterns: []string{"/db/**"}, Classes: 1, Packages: 2, Evidence: []types.EvidenceItem{
				{FilePath: "db/a.py", Value: 2, Description: "2 classes"},
			}},
			Review: &types.MMIReview{By: []string{"Ada", "Grace"}, At: "2026-12-30"},
		}, `,"ignored_cycles":{"patterns":["/db/**"],"classes":1,"packages":2,"evidence":[` +
			`{"file_path":"db/a.py","line":0,"value":2,"description":"2 classes"}]},` +
			`"review":{"reviewed_by":["Ada","Grace"],"reviewed_at":"2026-12-30"}}`},
		{"empty", types.MMIReport{IgnoredCycles: &types.MMIIgnoredCycles{}, Review: &types.MMIReview{}},
			`,"ignored_cycles":{"patterns":[],"classes":0,"packages":0,"evidence":[]},"review":{"reviewed_by":[],"reviewed_at":null}}`},
		{"no model", types.MMIReport{}, `}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.report.High = 10
			if got := renderMMI(t, &tt.report); got != start+tt.want {
				t.Errorf("mmi:\n got %s\nwant %s", got, start+tt.want)
			}
		})
	}
}
