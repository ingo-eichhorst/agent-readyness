package scoring

import (
	"cmp"
	"maps"
	"slices"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// buildTopNEvidence is a generic helper that copies items, optionally sorts them,
// caps to evidenceTopN, and builds a []types.EvidenceItem slice.
// Items that less does not tell apart come by path, then by line, then in the order given.
func buildTopNEvidence[T any](
	items []T,
	less func(a, b T) bool, // nil = skip sort
	getValue func(T) float64,
	getPath func(T) string,
	getLine func(T) int, // nil = always 0
	getDesc func(T) string,
) []types.EvidenceItem {
	if len(items) == 0 {
		return []types.EvidenceItem{}
	}
	working := make([]T, len(items))
	copy(working, items)
	if getLine == nil {
		getLine = func(T) int { return 0 }
	}
	if less != nil {
		slices.SortStableFunc(working, func(a, b T) int {
			if less(a, b) {
				return -1
			}
			if less(b, a) {
				return 1
			}
			return cmp.Or(cmp.Compare(getPath(a), getPath(b)), cmp.Compare(getLine(a), getLine(b)))
		})
	}
	limit := min(evidenceTopN, len(working))
	result := make([]types.EvidenceItem, limit)
	for i := 0; i < limit; i++ {
		result[i] = types.EvidenceItem{
			FilePath:    getPath(working[i]),
			Line:        getLine(working[i]),
			Value:       getValue(working[i]),
			Description: getDesc(working[i]),
		}
	}
	return result
}

// categoryMetricsPtr is a constraint that ensures *M implements types.CategoryMetrics.
// This allows extractMetrics to perform a valid type assertion on the interface value.
type categoryMetricsPtr[M any] interface {
	types.CategoryMetrics
	*M
}

// extractMetrics is a generic helper that handles the boilerplate of type-asserting
// a metric value from ar.Metrics[key], calling a build function to produce scores
// and evidence, and ensuring all evidence keys are initialised.
// A key without a score was not measured, so the metric is not available.
func extractMetrics[M any, P categoryMetricsPtr[M]](
	ar *types.AnalysisResult,
	key string,
	build func(m P) (map[string]float64, map[string][]types.EvidenceItem, []string),
) (map[string]float64, map[string]bool, map[string][]types.EvidenceItem) {
	raw, ok := ar.Metrics[key]
	if !ok {
		return nil, nil, nil
	}
	m, ok := raw.(P)
	if !ok {
		return nil, nil, nil
	}
	scores, evidence, keys := build(m)
	ensureEvidenceKeys(evidence, keys...)
	return scores, missingKeys(scores, keys), evidence
}

// dropUnavailable removes the values of metrics that the analyzer could not measure.
func dropUnavailable(values map[string]float64, unavailable map[string]bool) {
	maps.DeleteFunc(values, func(name string, _ float64) bool { return unavailable[name] })
}

// missingKeys returns the keys without a value as a set, or nil if every key has one.
func missingKeys(values map[string]float64, keys []string) map[string]bool {
	var missing map[string]bool
	for _, key := range keys {
		if _, ok := values[key]; ok {
			continue
		}
		if missing == nil {
			missing = make(map[string]bool)
		}
		missing[key] = true
	}
	return missing
}
