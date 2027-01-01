package recommend

import (
	"slices"
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/internal/scoring"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// Recommendations with the same impact come by category, then by metric name.
func TestGenerate_TiesComeByName(t *testing.T) {
	breakpoints := []scoring.Breakpoint{{Value: 0, Score: 10}, {Value: 10, Score: 1}}
	metrics := []scoring.MetricThresholds{
		{Name: "zeta", Weight: 1, Breakpoints: breakpoints},
		{Name: "alpha", Weight: 1, Breakpoints: breakpoints},
	}
	cfg := &scoring.ScoringConfig{Categories: map[string]scoring.CategoryConfig{
		"C1": {Weight: 1, Metrics: metrics},
		"C2": {Weight: 1, Metrics: metrics},
	}}
	subScores := []types.SubScore{
		{MetricName: "zeta", RawValue: 10, Score: 1, Weight: 1, Available: true},
		{MetricName: "alpha", RawValue: 10, Score: 1, Weight: 1, Available: true},
	}
	scored := &types.ScoredResult{Composite: 1, Categories: []types.CategoryScore{
		{Name: "C2", Score: 1, Weight: 1, SubScores: subScores},
		{Name: "C1", Score: 1, Weight: 1, SubScores: subScores},
	}}

	var got []string
	for _, rec := range Generate(scored, cfg) {
		got = append(got, rec.Category+" "+rec.MetricName)
	}
	if want := []string{"C1 alpha", "C1 zeta", "C2 alpha", "C2 zeta"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
