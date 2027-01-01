package mmi

import (
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// tolerance absorbs rounding when weighted sums are compared.
const tolerance = 1e-9

// codeOnly holds the raw values of this repository from issue #94, section 9:
// the eight criteria that need no setup.
var codeOnly = map[string]float64{
	"1.3.1": 11.2, "1.3.2": 8.3, "1.3.3": 0, "1.3.4": 0.28,
	"2.2.1": 0, "2.2.2": 0, "2.2.3": 0, "2.2.4": 0,
}

// withModel holds the six criteria that the layers and modules of the same example add.
var withModel = map[string]float64{
	"1.1.1": 57.8, "1.1.2": 100, "1.1.3": 0.61, "1.1.4": 3.5018,
	"2.1.1": 0, "2.1.2": 100,
}

// reviewed lists the five criteria that only a reviewer can answer.
var reviewed = []string{"1.1.5", "1.1.6", "1.2.2", "3.3", "3.4"}

// measure scores raw values with the step table.
func measure(t *testing.T, raws ...map[string]float64) map[string]Result {
	t.Helper()
	results := make(map[string]Result)
	for _, group := range raws {
		for id, raw := range group {
			steps, ok := Table[id]
			if !ok {
				t.Fatalf("criterion %s is not in the table", id)
			}
			results[id] = Result{Status: Scored, Score: steps.Score(raw)}
		}
	}
	return results
}

// allScored gives every criterion the same score.
func allScored(score float64) map[string]Result {
	results := make(map[string]Result)
	for _, section := range Sections {
		for _, id := range section.Criteria {
			results[id] = Result{Status: Scored, Score: score}
		}
	}
	return results
}

func assertNear(t *testing.T, what string, got, want, within float64) {
	t.Helper()
	if math.Abs(got-want) > within {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

// publishedLimits repeats the step table of issue #94 row by row. It is written out on
// purpose: limits read from Table itself would hide a changed value.
var publishedLimits = []struct {
	id         string
	higherWins bool
	limits     []float64
}{
	{"1.1.1", true, []float64{54, 58, 62, 66, 70, 74, 78, 82, 86, 90}},
	{"1.1.2", true, []float64{75, 77.5, 80, 82.5, 85, 87.5, 90, 92.5, 95, 97.5}},
	{"1.1.3", false, []float64{7.5, 5, 3.5, 2.5, 2, 1.5, 1.1, 0.85, 0.65, 0.5}},
	{"1.1.4", false, []float64{16.5, 11, 7.5, 5, 3.5, 2.5, 2, 1.5, 1.1, 0.85}},
	{"1.2.1", false, []float64{6.5, 4, 2.5, 1.5, 1, 0.65, 0.4, 0.25, 0.15, 0.1}},
	{"1.3.1", false, []float64{23, 18, 13.5, 10.5, 8, 6, 4.75, 3.5, 2.75, 2}},
	{"1.3.2", false, []float64{23, 18, 13.5, 10.5, 8, 6, 4.75, 3.5, 2.75, 2}},
	{"1.3.3", false, []float64{23, 18, 13.5, 10.5, 8, 6, 4.75, 3.5, 2.75, 2}},
	{"1.3.4", false, []float64{3.6, 2.6, 1.9, 1.4, 1, 0.75, 0.5, 0.4, 0.3, 0.2}},
	{"2.1.1", false, []float64{6.5, 4, 2.5, 1.5, 1, 0.65, 0.4, 0.25, 0.15, 0.1}},
	{"2.1.2", false, []float64{14, 9.6, 6.5, 4.5, 3.2, 2.25, 1.5, 1.1, 0.75, 0.5}},
	{"2.2.1", false, []float64{25, 22.5, 20, 17.5, 15, 12.5, 10, 7.5, 5, 2.5}},
	{"2.2.2", false, []float64{50, 45, 40, 35, 30, 25, 20, 15, 10, 5}},
	{"2.2.3", false, []float64{106, 82, 62, 48, 37, 29, 22, 17, 13, 10}},
	{"2.2.4", false, []float64{37, 30, 24, 19, 15, 12, 10, 8, 6, 5}},
	{"3.1", true, []float64{54.5, 59, 63.5, 68, 72.5, 77, 81.5, 86, 90.5, 95}},
	{"3.2", false, []float64{7.5, 5, 3.5, 2.5, 2, 1.5, 1.1, 0.85, 0.65, 0.5}},
}

// TestSteps_EveryLimit checks each limit exactly at the value, just before it and just
// past it. Between two limits the score must stay flat, or the table would interpolate.
func TestSteps_EveryLimit(t *testing.T) {
	if len(publishedLimits) != len(Table) {
		t.Errorf("got %d criteria in the table, want %d", len(Table), len(publishedLimits))
	}
	for _, row := range publishedLimits {
		t.Run(row.id, func(t *testing.T) {
			steps, ok := Table[row.id]
			if !ok {
				t.Fatal("not in the table")
			}
			if len(row.limits) != maxScore {
				t.Fatalf("got %d limits in the test, want %d", len(row.limits), maxScore)
			}
			better := math.Inf(-1)
			if row.higherWins {
				better = math.Inf(1)
			}
			check := func(where string, raw, want float64) {
				t.Helper()
				if got := steps.Score(raw); got != want {
					t.Errorf("%s %v: got %v, want %v", where, raw, got, want)
				}
			}
			for i, limit := range row.limits {
				points := float64(i)
				check("just before limit", math.Nextafter(limit, -better), points)
				check("at limit", limit, points)
				check("just past limit", math.Nextafter(limit, better), points+1)
				if i+1 < len(row.limits) {
					check("between limits", (limit+row.limits[i+1])/2, points+1)
				}
			}
		})
	}
}

// TestSteps_IssueExamples checks the table against scores that issue #94 states
// elsewhere (sections 1, 3, 4, 9 and 10), as a check that does not depend on a copy
// of the table. Raw values that the issue rounds onto a limit are left out.
func TestSteps_IssueExamples(t *testing.T) {
	tests := []struct {
		id   string
		raw  float64
		want float64
	}{
		{"1.1.1", 57.8, 1},
		{"1.1.2", 100, 10},
		{"1.1.3", 0.61, 9},
		{"1.1.3", 1, 7}, // a single module
		{"1.1.4", 3.5018, 4},
		{"1.1.4", 1, 9}, // a single layer
		{"1.3.1", 53.2, 0}, {"1.3.1", 15.1, 2}, {"1.3.1", 11.2, 3}, {"1.3.1", 4.1, 7}, {"1.3.1", 0, 10},
		{"1.3.2", 29.3, 0}, {"1.3.2", 14.2, 2}, {"1.3.2", 8.3, 4},
		{"1.3.3", 36.2, 0}, {"1.3.3", 12.7, 3}, {"1.3.3", 0, 10},
		{"1.3.4", 4.2, 0}, {"1.3.4", 3.1, 1}, {"1.3.4", 2.1, 2}, {"1.3.4", 1.5, 3},
		{"1.3.4", 0.8, 5}, {"1.3.4", 0.6, 6}, {"1.3.4", 0.28, 9},
		{"2.1.1", 0, 10},
		{"2.1.2", 100, 0},
		{"2.2.1", 26.2, 0}, {"2.2.1", 22.7, 1}, {"2.2.1", 21.6, 2}, {"2.2.1", 12.9, 5},
		{"2.2.1", 12.4, 6}, {"2.2.1", 9.5, 7}, {"2.2.1", 5.2, 8}, {"2.2.1", 1.3, 10},
		{"2.2.2", 0, 10},
		{"2.2.3", 146, 0}, {"2.2.3", 12, 9}, {"2.2.3", 4, 10},
		{"2.2.4", 0, 10},
	}
	for _, tt := range tests {
		if got := Table[tt.id].Score(tt.raw); got != tt.want {
			t.Errorf("%s with %v: got %v, want %v", tt.id, tt.raw, got, tt.want)
		}
	}
}

func TestSections_CriteriaAndWeights(t *testing.T) {
	const wantCriteria, wantMeasured = 22, 17

	seen := make(map[string]bool)
	var notInTable []string
	total := 0.0
	byTopic := make(map[string]float64)
	for _, section := range Sections {
		total += section.Weight
		topic, _, _ := strings.Cut(section.ID, ".")
		byTopic[topic] += section.Weight
		for _, id := range section.Criteria {
			if seen[id] {
				t.Errorf("criterion %s is listed twice", id)
			}
			seen[id] = true
			if !strings.HasPrefix(id, section.ID+".") {
				t.Errorf("criterion %s is in section %s", id, section.ID)
			}
			if _, ok := Table[id]; !ok {
				notInTable = append(notInTable, id)
			}
		}
	}

	if len(seen) != wantCriteria {
		t.Errorf("got %d criteria, want %d", len(seen), wantCriteria)
	}
	if len(Table) != wantMeasured {
		t.Errorf("got %d criteria in the table, want %d", len(Table), wantMeasured)
	}
	for id := range Table {
		if !seen[id] {
			t.Errorf("criterion %s is in the table but in no section", id)
		}
	}
	if !slices.Equal(notInTable, reviewed) {
		t.Errorf("criteria without steps: got %v, want %v", notInTable, reviewed)
	}
	assertNear(t, "sum of weights", total, 1, tolerance)
	assertNear(t, "modularity", byTopic["1"], 0.45, tolerance)
	assertNear(t, "hierarchy", byTopic["2"], 0.30, tolerance)
	assertNear(t, "pattern consistency", byTopic["3"], 0.25, tolerance)
}

func TestRating(t *testing.T) {
	want := map[string]float64{"no": 0, "partial": 5, "yes": 10}
	if len(Rating) != len(want) {
		t.Errorf("got %d answers, want %d", len(Rating), len(want))
	}
	for answer, score := range want {
		if got, ok := Rating[answer]; !ok || got != score {
			t.Errorf("answer %q: got %v (known: %v), want %v", answer, got, ok, score)
		}
	}
}

// TestEvaluate_Limits compares without a tolerance: a perfect system scores 10,
// not 10.000000000000002.
func TestEvaluate_Limits(t *testing.T) {
	tests := []struct {
		name      string
		results   map[string]Result
		low, high float64
		covered   float64
		complete  bool
	}{
		{"all criteria at 10", allScored(10), 10, 10, 1, true},
		{"all criteria at 0", allScored(0), 0, 0, 1, true},
		{"no criteria", nil, 0, 10, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := Index{Low: tt.low, High: tt.high, WeightCovered: tt.covered, Complete: tt.complete}
			for range Sections {
				want.Sections = append(want.Sections, SectionScore{tt.low, tt.high, tt.complete})
			}
			if got := Evaluate(tt.results); !reflect.DeepEqual(got, want) {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

// TestEvaluate_Sections checks the averages of the worked example in issue #94, section 9.
// Section 1.1 has four of six scores, and nothing is known about 1.2 and 3.
func TestEvaluate_Sections(t *testing.T) {
	want := map[string]SectionScore{
		"1.1": {24.0 / 6, 44.0 / 6, false},
		"1.2": {0, 10, false},
		"1.3": {6.5, 6.5, true},
		"2.1": {5, 5, true},
		"2.2": {10, 10, true},
		"3":   {0, 10, false},
	}
	got := Evaluate(measure(t, codeOnly, withModel)).Sections
	if len(got) != len(Sections) {
		t.Fatalf("got %d sections, want %d", len(got), len(Sections))
	}
	for i, section := range Sections {
		if got[i] != want[section.ID] {
			t.Errorf("section %s = %+v, want %+v", section.ID, got[i], want[section.ID])
		}
	}
}

// TestEvaluate_Ranges checks both ranges of the worked example in issue #94, section 9.
func TestEvaluate_Ranges(t *testing.T) {
	const twoDecimals = 0.005
	tests := []struct {
		name               string
		raws               []map[string]float64
		low, high, covered float64
	}{
		{"code only", []map[string]float64{codeOnly}, 2.15, 9.65, 0.25},
		{"code and model", []map[string]float64{codeOnly, withModel}, 3.90, 8.23, 0.40},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Evaluate(measure(t, tt.raws...))
			assertNear(t, "low", got.Low, tt.low, twoDecimals)
			assertNear(t, "high", got.High, tt.high, twoDecimals)
			assertNear(t, "weight covered", got.WeightCovered, tt.covered, tolerance)
			if got.Complete {
				t.Error("complete, want a range")
			}
		})
	}
}

// TestEvaluate_NotApplicable uses section 2.1 (two criteria, weight 0.15) in a system
// where everything else scores 10.
func TestEvaluate_NotApplicable(t *testing.T) {
	skipped := Result{Status: NotApplicable}
	tests := []struct {
		name               string
		first, second      Result
		low, high, covered float64
	}{
		// The average is 4. Counting the skipped criterion as 0 or as 10 gives 2 or 7.
		{"leaves the average", Result{Scored, 4}, skipped, 8.5 + 0.15*4, 8.5 + 0.15*4, 1},
		{"its score is ignored", Result{Scored, 4}, Result{NotApplicable, 10}, 8.5 + 0.15*4, 8.5 + 0.15*4, 1},
		{"next to a missing one", Result{}, skipped, 8.5, 10, 0.85},
		{"whole section counts as missing", skipped, skipped, 8.5, 10, 0.85},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := allScored(10)
			results["2.1.1"], results["2.1.2"] = tt.first, tt.second
			got := Evaluate(results)
			assertNear(t, "low", got.Low, tt.low, tolerance)
			assertNear(t, "high", got.High, tt.high, tolerance)
			assertNear(t, "weight covered", got.WeightCovered, tt.covered, tolerance)
			if wantComplete := tt.covered == 1; got.Complete != wantComplete {
				t.Errorf("complete = %v, want %v", got.Complete, wantComplete)
			}
		})
	}
}

// TestEvaluate_OneMissing drops each criterion in turn: a single gap is enough to
// turn the value into a range.
func TestEvaluate_OneMissing(t *testing.T) {
	for _, section := range Sections {
		for _, id := range section.Criteria {
			results := allScored(5)
			delete(results, id)
			got := Evaluate(results)
			half := section.Weight * 5 / float64(len(section.Criteria))
			assertNear(t, id+" low", got.Low, 5-half, tolerance)
			assertNear(t, id+" high", got.High, 5+half, tolerance)
			if got.Complete {
				t.Errorf("%s is missing, but the index is complete", id)
			}
		}
	}
}
