package c2

import (
	"maps"
	"slices"

	"github.com/ingo-eichhorst/agent-readyness/internal/parser"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// C2Analyzer implements the pipeline.Analyzer interface for C2: Semantic Explicitness.
// It dispatches to language-specific analyzers and aggregates results.
// It also implements GoAwareAnalyzer for Go-specific analysis via SetGoPackages.
type C2Analyzer struct {
	goAnalyzer *c2GoAnalyzer
	pyAnalyzer *c2PythonAnalyzer
	tsAnalyzer *c2TypeScriptAnalyzer
}

// NewC2Analyzer creates a C2Analyzer with Tree-sitter-based language analyzers.
// If tsParser is nil, only Go analysis (via SetGoPackages) is available.
func NewC2Analyzer(tsParser *parser.TreeSitterParser) *C2Analyzer {
	a := &C2Analyzer{}
	if tsParser != nil {
		a.pyAnalyzer = newC2PythonAnalyzer(tsParser)
		a.tsAnalyzer = newC2TypeScriptAnalyzer(tsParser)
	}
	return a
}

// Name returns the analyzer display name.
func (a *C2Analyzer) Name() string {
	return "C2: Semantic Explicitness"
}

// SetGoPackages stores Go-specific parsed packages for use during Analyze.
func (a *C2Analyzer) SetGoPackages(pkgs []*parser.ParsedPackage) {
	if a.goAnalyzer == nil {
		a.goAnalyzer = &c2GoAnalyzer{}
	}
	a.goAnalyzer.pkgs = pkgs
}

// Analyze runs C2 analysis on the given analysis targets.
// It dispatches to the appropriate language-specific analyzer for each target,
// then aggregates per-language results weighted by LOC.
func (a *C2Analyzer) Analyze(targets []*types.AnalysisTarget) (*types.AnalysisResult, error) {
	metrics := &types.C2Metrics{
		PerLanguage: make(map[types.Language]*types.C2LanguageMetrics),
	}

	for _, target := range targets {
		switch target.Language {
		case types.LangGo:
			if a.goAnalyzer == nil {
				continue
			}
			langMetrics, err := a.goAnalyzer.Analyze(target)
			if err != nil {
				continue
			}
			metrics.PerLanguage[types.LangGo] = langMetrics

		case types.LangPython:
			if a.pyAnalyzer == nil {
				continue
			}
			langMetrics, err := a.pyAnalyzer.Analyze(target)
			if err != nil {
				continue
			}
			metrics.PerLanguage[types.LangPython] = langMetrics

		case types.LangTypeScript:
			if a.tsAnalyzer == nil {
				continue
			}
			langMetrics, err := a.tsAnalyzer.Analyze(target)
			if err != nil {
				continue
			}
			metrics.PerLanguage[types.LangTypeScript] = langMetrics
		}
	}

	// Compute LOC-weighted aggregate across all languages
	metrics.Aggregate = aggregateC2Metrics(metrics.PerLanguage)

	return &types.AnalysisResult{
		Name:     "C2: Semantic Explicitness",
		Category: "C2",
		Metrics:  map[string]types.CategoryMetrics{"c2": metrics},
	}, nil
}

// averagedMetrics are the metrics of C2 that are averaged over the languages.
var averagedMetrics = []struct {
	name  string
	field func(*types.C2LanguageMetrics) *float64
}{
	{"type_annotation_coverage", func(m *types.C2LanguageMetrics) *float64 { return &m.TypeAnnotationCoverage }},
	{"naming_consistency", func(m *types.C2LanguageMetrics) *float64 { return &m.NamingConsistency }},
	{"magic_number_ratio", func(m *types.C2LanguageMetrics) *float64 { return &m.MagicNumberRatio }},
	{"type_strictness", func(m *types.C2LanguageMetrics) *float64 { return &m.TypeStrictness }},
	{"null_safety", func(m *types.C2LanguageMetrics) *float64 { return &m.NullSafety }},
}

// aggregateC2Metrics computes a LOC-weighted aggregate of per-language C2 metrics.
// If there is only one language, it returns that language's metrics directly.
// Returns nil if no languages have metrics.
//
// Each metric is averaged only over the languages that measure it: the 0 of a language
// that does not is no value. A metric that no language measures is unavailable.
func aggregateC2Metrics(perLang map[types.Language]*types.C2LanguageMetrics) *types.C2LanguageMetrics {
	if len(perLang) == 0 {
		return nil
	}

	// If only one language, return it directly
	if len(perLang) == 1 {
		for _, m := range perLang {
			return m
		}
	}

	agg := &types.C2LanguageMetrics{}
	for _, m := range perLang {
		agg.TotalFunctions += m.TotalFunctions
		agg.TotalIdentifiers += m.TotalIdentifiers
		agg.MagicNumberCount += m.MagicNumberCount
		agg.LOC += m.LOC
	}
	if agg.LOC == 0 {
		return nil
	}

	// The order of the sum decides its last digit, so it must not come from the map.
	languages := slices.Sorted(maps.Keys(perLang))
	for _, metric := range averagedMetrics {
		sum, loc := 0.0, 0
		for _, lang := range languages {
			if m := perLang[lang]; !m.Unavailable[metric.name] {
				sum += *metric.field(m) * float64(m.LOC)
				loc += m.LOC
			}
		}
		if loc > 0 {
			*metric.field(agg) = sum / float64(loc)
			continue
		}
		if agg.Unavailable == nil {
			agg.Unavailable = make(map[string]bool)
		}
		agg.Unavailable[metric.name] = true
	}
	return agg
}
