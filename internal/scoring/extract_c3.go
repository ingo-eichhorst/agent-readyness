package scoring

import (
	"fmt"
	"strings"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// cycleMembersShown limits how many members of a cycle group the evidence names.
// Groups can hold hundreds of files; the terminal lists them all with --verbose.
const cycleMembersShown = 10

// extractC3 extracts C3 (Architecture) metrics from an AnalysisResult and collects evidence.
func extractC3(ar *types.AnalysisResult) (map[string]float64, map[string]bool, map[string][]types.EvidenceItem) {
	return extractMetrics[types.C3Metrics, *types.C3Metrics](ar, "c3", func(m *types.C3Metrics) (map[string]float64, map[string][]types.EvidenceItem, []string) {
		evidence := make(map[string][]types.EvidenceItem)
		c3ModuleFanoutEvidence(evidence, m)
		c3ModulesInCyclesEvidence(evidence, m)
		c3ImportComplexityEvidence(evidence, m)
		c3DeadExportsEvidence(evidence, m)

		values := map[string]float64{
			"max_dir_depth":     float64(m.MaxDirectoryDepth),
			"module_fanout_avg": m.ModuleFanout.Avg,
			"dead_exports":      float64(len(m.DeadExports)),
		}
		// Without a value, a metric is not available.
		if _, pct, ok := m.ModulesInCycles(); ok {
			values["modules_in_cycles_pct"] = pct
		}
		if m.ImportComplexity != nil { // only Go is measured
			values["import_complexity_avg"] = m.ImportComplexity.Avg
		}
		dropUnavailable(values, m.Unavailable)

		return values, evidence, []string{"max_dir_depth", "module_fanout_avg", "modules_in_cycles_pct", "import_complexity_avg", "dead_exports"}
	})
}

// c3ModuleFanoutEvidence adds evidence for the worst module fanout.
func c3ModuleFanoutEvidence(evidence map[string][]types.EvidenceItem, m *types.C3Metrics) {
	if m.ModuleFanout.MaxEntity == "" {
		return
	}
	evidence["module_fanout_avg"] = []types.EvidenceItem{{
		FilePath:    m.ModuleFanout.MaxEntity,
		Line:        0,
		Value:       float64(m.ModuleFanout.Max),
		Description: fmt.Sprintf("highest fanout: %d references", m.ModuleFanout.Max),
	}}
}

// c3ModulesInCyclesEvidence adds evidence for the first N groups of modules that depend
// on each other, which are the largest ones.
func c3ModulesInCyclesEvidence(evidence map[string][]types.EvidenceItem, m *types.C3Metrics) {
	if len(m.CircularDeps) == 0 || m.ModuleCount == 0 {
		return
	}
	limit := capLimit(len(m.CircularDeps), evidenceTopN)
	items := make([]types.EvidenceItem, limit)
	for i := 0; i < limit; i++ {
		group := m.CircularDeps[i]
		filePath := ""
		if len(group) > 0 {
			filePath = group[0]
		}
		items[i] = types.EvidenceItem{
			FilePath:    filePath,
			Line:        0,
			Value:       float64(len(group)),
			Description: describeCycleGroup(group, m.ModuleCount),
		}
	}
	evidence["modules_in_cycles_pct"] = items
}

// describeCycleGroup says how large a group is among all modules, because a high share can
// mean only two files in a small project. It names the members in the order given, without
// arrows: the order is alphabetical and says nothing about who imports whom.
func describeCycleGroup(group []string, allModules int) string {
	shown := capLimit(len(group), cycleMembersShown)
	text := fmt.Sprintf("%d of %d modules depend on each other: %s", len(group), allModules, strings.Join(group[:shown], ", "))
	if more := len(group) - shown; more > 0 {
		text += fmt.Sprintf(" and %d more", more)
	}
	return text
}

// c3ImportComplexityEvidence adds evidence for the worst import complexity.
func c3ImportComplexityEvidence(evidence map[string][]types.EvidenceItem, m *types.C3Metrics) {
	if m.ImportComplexity == nil || m.ImportComplexity.MaxEntity == "" {
		return
	}
	evidence["import_complexity_avg"] = []types.EvidenceItem{{
		FilePath:    m.ImportComplexity.MaxEntity,
		Line:        0,
		Value:       float64(m.ImportComplexity.Max),
		Description: fmt.Sprintf("most complex imports: %d segments", m.ImportComplexity.Max),
	}}
}

// c3DeadExportsEvidence adds evidence for unused exports.
func c3DeadExportsEvidence(evidence map[string][]types.EvidenceItem, m *types.C3Metrics) {
	if len(m.DeadExports) == 0 {
		return
	}
	limit := capLimit(len(m.DeadExports), evidenceTopN)
	items := make([]types.EvidenceItem, limit)
	for i := 0; i < limit; i++ {
		de := m.DeadExports[i]
		items[i] = types.EvidenceItem{
			FilePath:    de.File,
			Line:        de.Line,
			Value:       1,
			Description: fmt.Sprintf("unused %s: %s", de.Kind, de.Name),
		}
	}
	evidence["dead_exports"] = items
}
