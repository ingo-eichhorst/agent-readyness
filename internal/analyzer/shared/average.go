package shared

import (
	"github.com/ingo-eichhorst/agent-readyness/internal/parser"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// Average is a sum and the number of things it is spread over, for example lines and files.
// Each language of a project adds its part, and the division comes last. So the result is the
// average over all things, a language with nothing to measure does not count, and the order of
// the languages cannot change the last digit.
type Average struct {
	Sum   int
	Count int
}

// Add adds the part of another language.
func (a *Average) Add(other Average) {
	a.Sum += other.Sum
	a.Count += other.Count
}

// Value returns the average, or 0 if there is nothing to measure.
func (a Average) Value() float64 {
	if a.Count == 0 {
		return 0
	}
	return float64(a.Sum) / float64(a.Count)
}

// Percent returns the average as a percentage, for a sum that is a part of the count.
func (a Average) Percent() float64 {
	return a.Value() * 100
}

// RaiseMax takes over the maximum of another language if it is higher. Of two equal ones it
// takes the one whose name comes first, so that the order of the languages does not matter.
func RaiseMax(summary *types.MetricSummary, other types.MetricSummary) {
	if other.Max > summary.Max || other.Max == summary.Max && other.MaxEntity < summary.MaxEntity {
		summary.Max, summary.MaxEntity = other.Max, other.MaxEntity
	}
}

// SeveralLanguages tells if the analyzed code has more than one language. Go can come as
// packages without a target, if it has nothing but tests or generated files.
func SeveralLanguages(goPkgs []*parser.ParsedPackage, targets []*types.AnalysisTarget) bool {
	languages := make(map[types.Language]bool)
	if len(goPkgs) > 0 {
		languages[types.LangGo] = true
	}
	for _, target := range targets {
		languages[target.Language] = true
	}
	return len(languages) > 1
}
