package c2

import (
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// Floating point sums depend on the order of their parts. With these values the last
// digit of the naming consistency differs between orders of the three languages.
func TestAggregateC2Metrics_SameLastDigitInEveryRun(t *testing.T) {
	perLang := map[types.Language]*types.C2LanguageMetrics{
		types.LangGo:         {LOC: 100, NamingConsistency: 85.1},
		types.LangPython:     {LOC: 333, NamingConsistency: 90.7},
		types.LangTypeScript: {LOC: 517, NamingConsistency: 77.3},
	}

	first := aggregateC2Metrics(perLang).NamingConsistency
	for range 200 {
		if got := aggregateC2Metrics(perLang).NamingConsistency; got != first {
			t.Fatalf("NamingConsistency = %v, and %v before", got, first)
		}
	}
}
