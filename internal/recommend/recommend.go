package recommend

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/ingo-eichhorst/agent-readyness/internal/scoring"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// Recommendation thresholds and effort classification constants.
const (
	skipScoreThreshold = 9.0 // Metrics scoring this high need no recommendation
	effortHighGap      = 2.5 // Score gap threshold for "High" effort
	effortMediumGap    = 1.0 // Score gap threshold for "Medium" effort
	effortMaxLevel     = 2   // Maximum effort level (0=Low, 1=Medium, 2=High)
)

// Recommendation represents a single improvement recommendation.
type Recommendation struct {
	Rank             int     // 1-based rank
	Category         string  // e.g., "C1"
	MetricName       string  // e.g., "complexity_avg"
	CurrentValue     float64 // raw metric value
	CurrentScore     float64 // 1-10 metric score
	TargetValue      float64 // next breakpoint value that improves score
	TargetScore      float64 // what metric score would be at target
	ScoreImprovement float64 // estimated composite improvement
	Effort           string  // "Low", "Medium", "High"
	Summary          string  // agent-readiness framed description
	Action           string  // concrete improvement action
}

// agentImpact maps metric names to agent-readiness-focused impact descriptions.
var agentImpact = map[string]string{
	"complexity_avg":        "High complexity makes functions harder for agents to reason about and modify safely",
	"func_length_avg":       "Long functions exceed agent context windows, forcing partial understanding",
	"file_size_avg":         "Large files make it harder for agents to locate and navigate relevant code",
	"duplication_rate":      "Duplicated code means agents must find and update multiple locations",
	"afferent_coupling_avg": "High incoming coupling means agent changes risk breaking many dependents",
	"efferent_coupling_avg": "High outgoing coupling means agents must understand many dependencies",
	"max_dir_depth":         "Deep directory nesting makes project navigation harder for agents",
	"module_fanout_avg":     "High module coupling means agent changes ripple across many packages",
	"modules_in_cycles_pct": "Circular dependencies confuse agent dependency analysis",
	"import_complexity_avg": "Complex imports make it harder for agents to understand module boundaries",
	"dead_exports":          "Dead exports clutter the API surface agents must understand",
	"test_to_code_ratio":    "Low test coverage means agents cannot verify their changes",
	"coverage_percent":      "Without test coverage data, agents cannot assess change safety",
	"test_isolation":        "Non-isolated tests create flaky failures that block agent workflows",
	"assertion_density_avg": "Low assertion density means tests may pass despite broken behavior",
	"test_file_ratio":       "Few test files means agents lack verification for most code paths",
	"churn_rate":            "High code churn indicates unstable areas where agent changes are more likely to conflict",
	"temporal_coupling_pct": "Tightly coupled files force agents to understand and modify multiple files simultaneously",
	"author_fragmentation":  "Many authors per file means inconsistent patterns that confuse agent understanding",
	"commit_stability":      "Frequently changing files increase the chance of agent merge conflicts",
	"hotspot_concentration": "Concentrated changes mean agents repeatedly work in the same complex areas",
}

// actionTemplates maps metric names to concrete improvement actions.
var actionTemplates = map[string]string{
	"complexity_avg":        "Refactor functions with cyclomatic complexity > %.0f into smaller units",
	"func_length_avg":       "Break up functions longer than %.0f lines into focused helpers",
	"file_size_avg":         "Split files larger than %.0f lines into cohesive modules",
	"duplication_rate":      "Extract duplicated code blocks (currently %.1f%% duplication) into shared functions",
	"afferent_coupling_avg": "Reduce avg incoming dependencies from %.1f by introducing interfaces or facade patterns",
	"efferent_coupling_avg": "Reduce avg outgoing dependencies from %.1f by applying dependency inversion",
	"max_dir_depth":         "Flatten directory structure from depth %d to at most %d",
	"module_fanout_avg":     "Reduce avg module fan-out from %.1f by consolidating related imports",
	"modules_in_cycles_pct": "Break up circular dependencies to lower the share of modules in them from %.1f%% to %.1f%%, for example by extracting shared interfaces",
	"import_complexity_avg": "Simplify imports (avg %.1f per file) by reducing import count",
	"dead_exports":          "Remove %.0f unused exported symbols to reduce API surface",
	"test_to_code_ratio":    "Add tests to improve test-to-code ratio from %.2f to %.2f",
	"coverage_percent":      "Increase test coverage from %.0f%% to %.0f%%",
	"test_isolation":        "Improve test isolation from %.0f%% to %.0f%%",
	"assertion_density_avg": "Add meaningful assertions (current avg: %.1f per test)",
	"test_file_ratio":       "Add test files to cover more source files (current ratio: %.2f)",
	"churn_rate":            "Stabilize high-churn files (avg %.0f lines/commit) by breaking up large changes",
	"temporal_coupling_pct": "Decouple files that change together (%.1f%% coupling) by extracting shared interfaces",
	"author_fragmentation":  "Improve code ownership (avg %.1f authors/file) by assigning clear module owners",
	"commit_stability":      "Stabilize frequently changing files (median %.1f days between changes)",
	"hotspot_concentration": "Distribute changes more evenly (top 10%% of files contain %.0f%% of changes)",
}

// hardMetrics are metrics that get a +1 effort level bump because they are
// inherently harder to improve.
var hardMetrics = map[string]bool{
	"complexity_avg":   true,
	"duplication_rate": true,
}

// Generate analyzes scored results and returns up to 5 improvement
// recommendations ranked by composite score impact.
func Generate(scored *types.ScoredResult, cfg *scoring.ScoringConfig) []Recommendation {
	if cfg == nil {
		cfg = scoring.DefaultConfig()
	}
	if len(scored.Categories) == 0 {
		return nil
	}

	var candidates []Recommendation

	for _, cat := range scored.Categories {
		catCfg := getCategoryConfig(cfg, cat.Name)
		if catCfg == nil {
			continue
		}

		for _, ss := range cat.SubScores {
			if !ss.Available || ss.Score >= skipScoreThreshold {
				continue
			}

			mt := findMetric(catCfg, ss.MetricName)
			if mt == nil {
				continue
			}

			targetValue, targetScore := findTargetBreakpoint(mt.Breakpoints, ss.Score)
			if targetScore <= ss.Score {
				continue // no improvement possible
			}

			impact := simulateComposite(scored, cfg, cat.Name, ss.MetricName, targetValue) - scored.Composite
			if impact <= 0 {
				continue
			}

			effort := effortLevel(targetScore-ss.Score, ss.MetricName)

			rec := Recommendation{
				Category:         cat.Name,
				MetricName:       ss.MetricName,
				CurrentValue:     ss.RawValue,
				CurrentScore:     ss.Score,
				TargetValue:      targetValue,
				TargetScore:      targetScore,
				ScoreImprovement: impact,
				Effort:           effort,
				Summary:          buildSummary(ss.MetricName, ss.RawValue, targetValue),
				Action:           buildAction(ss.MetricName, ss.RawValue, targetValue),
			}
			candidates = append(candidates, rec)
		}
	}

	// Sort by impact descending, then by name
	slices.SortFunc(candidates, func(a, b Recommendation) int {
		return cmp.Or(
			cmp.Compare(b.ScoreImprovement, a.ScoreImprovement),
			cmp.Compare(a.Category, b.Category),
			cmp.Compare(a.MetricName, b.MetricName),
		)
	})

	// Cap at 5
	if len(candidates) > 5 {
		candidates = candidates[:5]
	}

	// Assign ranks
	for i := range candidates {
		candidates[i].Rank = i + 1
	}

	return candidates
}

// getCategoryConfig returns the CategoryConfig for a given category name.
func getCategoryConfig(cfg *scoring.ScoringConfig, name string) *scoring.CategoryConfig {
	if cfg.Categories == nil {
		return nil
	}
	cat, ok := cfg.Categories[name]
	if !ok {
		return nil
	}
	return &cat
}

// findMetric finds a MetricThresholds by name in a category config.
func findMetric(cat *scoring.CategoryConfig, name string) *scoring.MetricThresholds {
	for i := range cat.Metrics {
		if cat.Metrics[i].Name == name {
			return &cat.Metrics[i]
		}
	}
	return nil
}

// findTargetBreakpoint finds the next breakpoint that would give a higher score
// than the current score. Returns the breakpoint's value and score.
// Breakpoints are sorted by Value ascending; Score direction varies.
func findTargetBreakpoint(breakpoints []scoring.Breakpoint, currentScore float64) (float64, float64) {
	if len(breakpoints) == 0 {
		return 0, currentScore
	}

	// We need the breakpoint whose score is the next step above currentScore.
	// Collect unique score levels from breakpoints, find the next one above current.
	type target struct {
		value float64
		score float64
	}

	// Find all breakpoints with score > currentScore, pick the one with the
	// lowest score (the minimal improvement step).
	var best *target
	for _, bp := range breakpoints {
		if bp.Score > currentScore {
			if best == nil || bp.Score < best.score {
				best = &target{value: bp.Value, score: bp.Score}
			}
		}
	}

	if best == nil {
		// No breakpoint offers a higher score
		return 0, currentScore
	}

	return best.value, best.score
}

// simulateComposite deep-copies the categories, patches one sub-score with a
// simulated improvement, recomputes the category score, and returns the new
// composite score.
func simulateComposite(scored *types.ScoredResult, cfg *scoring.ScoringConfig,
	catName, metricName string, newRawValue float64) float64 {

	cats := make([]types.CategoryScore, len(scored.Categories))
	for i, c := range scored.Categories {
		cats[i] = c
		cats[i].SubScores = make([]types.SubScore, len(c.SubScores))
		copy(cats[i].SubScores, c.SubScores)
	}

	for ci := range cats {
		if cats[ci].Name != catName {
			continue
		}
		catCfg := getCategoryConfig(cfg, catName)
		if catCfg == nil {
			break
		}
		for si := range cats[ci].SubScores {
			if cats[ci].SubScores[si].MetricName != metricName {
				continue
			}
			mt := findMetric(catCfg, metricName)
			if mt == nil {
				break
			}
			cats[ci].SubScores[si].Score = scoring.Interpolate(mt.Breakpoints, newRawValue)
			cats[ci].SubScores[si].RawValue = newRawValue
		}
		// Recompute category score
		cats[ci].Score = scoring.CategoryScore(cats[ci].SubScores)
	}

	return computeComposite(cats)
}

// computeComposite calculates the weighted composite from category scores.
func computeComposite(categories []types.CategoryScore) float64 {
	totalWeight := 0.0
	weightedSum := 0.0
	for _, cat := range categories {
		if cat.Score < 0 {
			continue
		}
		weightedSum += cat.Score * cat.Weight
		totalWeight += cat.Weight
	}
	if totalWeight == 0 {
		return 0
	}
	return weightedSum / totalWeight
}

// effortLevel estimates improvement effort based on score gap and metric difficulty.
// Gap < 1.0: Low, gap < 2.5: Medium, gap >= 2.5: High.
// Hard metrics (complexity_avg, duplication_rate) get bumped up one level.
func effortLevel(scoreGap float64, metricName string) string {
	level := 0 // 0=Low, 1=Medium, 2=High
	if scoreGap >= effortHighGap {
		level = effortMaxLevel
	} else if scoreGap >= effortMediumGap {
		level = 1
	}

	if hardMetrics[metricName] {
		level++
		if level > effortMaxLevel {
			level = effortMaxLevel
		}
	}

	switch level {
	case 0:
		return "Low"
	case 1:
		return "Medium"
	default:
		return "High"
	}
}

// displayName returns a human-friendly name for a metric.
var displayNames = map[string]string{
	"complexity_avg":        "average complexity",
	"func_length_avg":       "average function length",
	"file_size_avg":         "average file size",
	"duplication_rate":      "duplication rate",
	"afferent_coupling_avg": "average afferent coupling",
	"efferent_coupling_avg": "average efferent coupling",
	"max_dir_depth":         "max directory depth",
	"module_fanout_avg":     "average module fan-out",
	"modules_in_cycles_pct": "share of modules in cycles",
	"import_complexity_avg": "average import complexity",
	"dead_exports":          "dead exports",
	"test_to_code_ratio":    "test-to-code ratio",
	"coverage_percent":      "test coverage",
	"test_isolation":        "test isolation",
	"assertion_density_avg": "average assertion density",
	"test_file_ratio":       "test file ratio",
	"churn_rate":            "code churn rate",
	"temporal_coupling_pct": "temporal coupling",
	"author_fragmentation":  "author fragmentation",
	"commit_stability":      "commit stability",
	"hotspot_concentration": "hotspot concentration",
}

// buildSummary creates an agent-readiness framed summary for a recommendation.
func buildSummary(metricName string, currentValue, targetValue float64) string {
	dn := displayNames[metricName]
	if dn == "" {
		dn = metricName
	}
	impact := agentImpact[metricName]
	if impact == "" {
		impact = "Improving this metric enhances agent effectiveness"
	}
	return fmt.Sprintf("Improve %s from %.1f to %.1f -- %s", dn, currentValue, targetValue, impact)
}

// buildAction creates a concrete improvement action string.
func buildAction(metricName string, currentValue, targetValue float64) string {
	tmpl, ok := actionTemplates[metricName]
	if !ok {
		return fmt.Sprintf("Improve %s from %.1f to %.1f", metricName, currentValue, targetValue)
	}

	switch metricName {
	case "complexity_avg", "func_length_avg", "file_size_avg":
		return fmt.Sprintf(tmpl, currentValue)
	case "duplication_rate":
		return fmt.Sprintf(tmpl, currentValue)
	case "max_dir_depth":
		return fmt.Sprintf(tmpl, int(currentValue), int(targetValue))
	case "dead_exports":
		return fmt.Sprintf(tmpl, currentValue)
	case "test_to_code_ratio":
		return fmt.Sprintf(tmpl, currentValue, targetValue)
	case "coverage_percent", "test_isolation", "modules_in_cycles_pct":
		return fmt.Sprintf(tmpl, currentValue, targetValue)
	case "afferent_coupling_avg", "efferent_coupling_avg", "module_fanout_avg", "import_complexity_avg":
		return fmt.Sprintf(tmpl, currentValue)
	case "assertion_density_avg":
		return fmt.Sprintf(tmpl, currentValue)
	case "test_file_ratio":
		return fmt.Sprintf(tmpl, currentValue)
	case "churn_rate", "hotspot_concentration":
		return fmt.Sprintf(tmpl, currentValue)
	case "temporal_coupling_pct", "author_fragmentation", "commit_stability":
		return fmt.Sprintf(tmpl, currentValue)
	default:
		return fmt.Sprintf(tmpl, currentValue, targetValue)
	}
}
