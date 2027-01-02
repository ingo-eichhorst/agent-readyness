package shared

import (
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/internal/parser"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

func TestAverage(t *testing.T) {
	var average Average
	if average.Value() != 0 || average.Percent() != 0 {
		t.Errorf("without a part: %v and %v%%, want 0", average.Value(), average.Percent())
	}
	average.Add(Average{Sum: 1, Count: 3})
	average.Add(Average{}) // a language with nothing to measure
	average.Add(Average{Sum: 0, Count: 5})
	if average.Value() != 0.125 || average.Percent() != 12.5 {
		t.Errorf("got %v and %v%%, want 0.125 and 12.5%%", average.Value(), average.Percent())
	}
}

func TestRaiseMax_OrderDoesNotMatter(t *testing.T) {
	parts := []types.MetricSummary{{}, {Max: 7, MaxEntity: "b"}, {Max: 7, MaxEntity: "a"}, {Max: 7, MaxEntity: "c"}, {Max: 3, MaxEntity: "0"}}
	for first := range parts {
		for _, step := range []int{1, len(parts) - 1} {
			summary := types.MetricSummary{Avg: 2}
			for i := range parts {
				RaiseMax(&summary, parts[(first+i*step)%len(parts)])
			}
			if want := (types.MetricSummary{Avg: 2, Max: 7, MaxEntity: "a"}); summary != want {
				t.Errorf("from part %d in steps of %d: %v, want %v", first, step, summary, want)
			}
		}
	}
}

func TestSeveralLanguages(t *testing.T) {
	goPkgs := []*parser.ParsedPackage{{}}
	targets := func(languages ...types.Language) []*types.AnalysisTarget {
		var targets []*types.AnalysisTarget
		for _, language := range languages {
			targets = append(targets, &types.AnalysisTarget{Language: language})
		}
		return targets
	}
	tests := []struct {
		name    string
		goPkgs  []*parser.ParsedPackage
		targets []*types.AnalysisTarget
		want    bool
	}{
		{"nothing", nil, nil, false},
		{"Go", goPkgs, targets(types.LangGo), false},
		{"Go without a target", goPkgs, nil, false},
		{"Python", nil, targets(types.LangPython), false},
		{"Go without a target and Python", goPkgs, targets(types.LangPython), true},
		{"Python and TypeScript", nil, targets(types.LangPython, types.LangTypeScript), true},
	}
	for _, tt := range tests {
		if got := SeveralLanguages(tt.goPkgs, tt.targets); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}
