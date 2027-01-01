package scoring

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// badMetrics is a test-only type that satisfies CategoryMetrics but is not
// a valid metrics struct, used to test type assertion failure handling.
type badMetrics struct{}

func (*badMetrics) IsCategoryMetrics() {}

// --- Interpolate tests ---

func TestInterpolate_LowerIsBetter(t *testing.T) {
	// Complexity-style: low values score high
	bp := []Breakpoint{
		{Value: 1, Score: 10},
		{Value: 5, Score: 8},
		{Value: 10, Score: 6},
		{Value: 20, Score: 3},
		{Value: 40, Score: 1},
	}

	tests := []struct {
		name  string
		value float64
		want  float64
	}{
		{"clamp below first", 0, 10.0},
		{"exact first", 1, 10.0},
		{"midpoint 1-5", 3, 9.0},
		{"exact second", 5, 8.0},
		{"midpoint 5-10", 7.5, 7.0},
		{"exact third", 10, 6.0},
		{"midpoint 10-20", 15, 4.5},
		{"exact fourth", 20, 3.0},
		{"midpoint 20-40", 30, 2.0},
		{"exact last", 40, 1.0},
		{"clamp above last", 50, 1.0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Interpolate(bp, tt.value)
			if math.Abs(got-tt.want) > 0.01 {
				t.Errorf("Interpolate(%v) = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}

func TestInterpolate_HigherIsBetter(t *testing.T) {
	// Coverage-style: high values score high
	bp := []Breakpoint{
		{Value: 0, Score: 1},
		{Value: 30, Score: 4},
		{Value: 50, Score: 6},
		{Value: 70, Score: 8},
		{Value: 90, Score: 10},
	}

	tests := []struct {
		name  string
		value float64
		want  float64
	}{
		{"zero coverage", 0, 1.0},
		{"low coverage", 15, 2.5},
		{"mid coverage", 50, 6.0},
		{"good coverage", 80, 9.0},
		{"perfect coverage", 100, 10.0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Interpolate(bp, tt.value)
			if math.Abs(got-tt.want) > 0.01 {
				t.Errorf("Interpolate(%v) = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}

func TestInterpolate_EmptyBreakpoints(t *testing.T) {
	got := Interpolate(nil, 5.0)
	if got != 5.0 {
		t.Errorf("Interpolate(nil, 5) = %v, want 5.0", got)
	}

	got = Interpolate([]Breakpoint{}, 5.0)
	if got != 5.0 {
		t.Errorf("Interpolate([], 5) = %v, want 5.0", got)
	}
}

func TestInterpolate_SingleBreakpoint(t *testing.T) {
	bp := []Breakpoint{{Value: 5, Score: 7}}
	tests := []struct {
		name  string
		value float64
		want  float64
	}{
		{"below", 3, 7.0},
		{"exact", 5, 7.0},
		{"above", 10, 7.0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Interpolate(bp, tt.value)
			if math.Abs(got-tt.want) > 0.01 {
				t.Errorf("Interpolate(%v) = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}

// --- computeComposite tests ---

func TestComputeComposite_AllTens(t *testing.T) {
	cats := []types.CategoryScore{
		{Name: "C1", Score: 10, Weight: 0.25},
		{Name: "C3", Score: 10, Weight: 0.20},
		{Name: "C6", Score: 10, Weight: 0.15},
	}
	s := &Scorer{Config: DefaultConfig()}
	got := s.computeComposite(cats)
	if math.Abs(got-10.0) > 0.01 {
		t.Errorf("computeComposite(all 10s) = %v, want 10.0", got)
	}
}

func TestComputeComposite_Mixed(t *testing.T) {
	cats := []types.CategoryScore{
		{Name: "C1", Score: 8, Weight: 0.25},
		{Name: "C3", Score: 6, Weight: 0.20},
		{Name: "C6", Score: 7, Weight: 0.15},
	}
	s := &Scorer{Config: DefaultConfig()}
	got := s.computeComposite(cats)
	// (8*0.25 + 6*0.20 + 7*0.15) / 0.60 = (2.0 + 1.2 + 1.05) / 0.60 = 4.25 / 0.60 = 7.0833...
	want := 7.0833
	if math.Abs(got-want) > 0.01 {
		t.Errorf("computeComposite(mixed) = %v, want ~%v", got, want)
	}
}

func TestComputeComposite_SingleCategory(t *testing.T) {
	cats := []types.CategoryScore{
		{Name: "C1", Score: 8, Weight: 0.25},
	}
	s := &Scorer{Config: DefaultConfig()}
	got := s.computeComposite(cats)
	if math.Abs(got-8.0) > 0.01 {
		t.Errorf("computeComposite(single C1=8) = %v, want 8.0", got)
	}
}

func TestComputeComposite_Empty(t *testing.T) {
	s := &Scorer{Config: DefaultConfig()}
	got := s.computeComposite(nil)
	if got != 0 {
		t.Errorf("computeComposite(nil) = %v, want 0", got)
	}
}

func TestComputeComposite_SkipsNegativeScore(t *testing.T) {
	cats := []types.CategoryScore{
		{Name: "C1", Score: 8, Weight: 0.25},
		{Name: "C3", Score: -1, Weight: 0.20}, // unavailable
		{Name: "C6", Score: 6, Weight: 0.15},
	}
	s := &Scorer{Config: DefaultConfig()}
	got := s.computeComposite(cats)
	// (8*0.25 + 6*0.15) / (0.25 + 0.15) = (2.0 + 0.9) / 0.40 = 7.25
	want := 7.25
	if math.Abs(got-want) > 0.01 {
		t.Errorf("computeComposite(skip negative) = %v, want %v", got, want)
	}
}

// --- classifyTier tests ---

func TestClassifyTier(t *testing.T) {
	s := &Scorer{Config: DefaultConfig()}

	tests := []struct {
		name  string
		score float64
		want  string
	}{
		{"perfect", 10.0, "Agent-Ready"},
		{"boundary 8.0", 8.0, "Agent-Ready"},
		{"just below 8.0", 7.99, "Agent-Assisted"},
		{"boundary 6.0", 6.0, "Agent-Assisted"},
		{"just below 6.0", 5.99, "Agent-Limited"},
		{"boundary 4.0", 4.0, "Agent-Limited"},
		{"just below 4.0", 3.99, "Agent-Hostile"},
		{"minimum", 1.0, "Agent-Hostile"},
		{"near zero", 0.5, "Agent-Hostile"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := s.classifyTier(tt.score)
			if got != tt.want {
				t.Errorf("classifyTier(%v) = %q, want %q", tt.score, got, tt.want)
			}
		})
	}
}

// --- CategoryScore tests ---

func TestCategoryScore_AllAvailable(t *testing.T) {
	subs := []types.SubScore{
		{MetricName: "a", Score: 8, Weight: 0.5, Available: true},
		{MetricName: "b", Score: 6, Weight: 0.5, Available: true},
	}
	got := CategoryScore(subs)
	// (8*0.5 + 6*0.5) / 1.0 = 7.0
	if math.Abs(got-7.0) > 0.01 {
		t.Errorf("CategoryScore = %v, want 7.0", got)
	}
}

// TestWeightedAverages_PerfectScoresStayOnScale verifies that rounding does not lift
// the average of perfect scores above the scale, for the weights of every category.
func TestWeightedAverages_PerfectScoresStayOnScale(t *testing.T) {
	cfg := DefaultConfig()
	var categories []types.CategoryScore
	for name, category := range cfg.Categories {
		var subs []types.SubScore
		for _, metric := range category.Metrics {
			subs = append(subs, types.SubScore{MetricName: metric.Name, Score: 10, Weight: metric.Weight, Available: true})
		}
		got := CategoryScore(subs)
		if got > 10 || got < 9.999999 {
			t.Errorf("CategoryScore(%s, all 10s) = %v, want 10", name, got)
		}
		categories = append(categories, types.CategoryScore{Name: name, Score: 10, Weight: category.Weight})
	}
	if got := (&Scorer{Config: cfg}).computeComposite(categories); got > 10 {
		t.Errorf("computeComposite(all 10s) = %v, want 10", got)
	}
}

func TestCategoryScore_SkipUnavailable(t *testing.T) {
	subs := []types.SubScore{
		{MetricName: "a", Score: 8, Weight: 0.5, Available: true},
		{MetricName: "b", Score: 0, Weight: 0.5, Available: false},
	}
	got := CategoryScore(subs)
	// Only 'a' contributes: 8*0.5 / 0.5 = 8.0
	if math.Abs(got-8.0) > 0.01 {
		t.Errorf("CategoryScore = %v, want 8.0", got)
	}
}

func TestCategoryScore_Empty(t *testing.T) {
	got := CategoryScore(nil)
	if got != -1.0 {
		t.Errorf("CategoryScore(nil) = %v, want -1.0", got)
	}
}

func TestCategoryScore_AllUnavailable(t *testing.T) {
	subs := []types.SubScore{
		{MetricName: "a", Score: 0, Weight: 0.5, Available: false},
		{MetricName: "b", Score: 0, Weight: 0.5, Available: false},
	}
	got := CategoryScore(subs)
	if got != -1.0 {
		t.Errorf("CategoryScore(all unavailable) = %v, want -1.0", got)
	}
}

// --- Helper tests ---

func TestAvgMapValues(t *testing.T) {
	tests := []struct {
		name string
		m    map[string]int
		want float64
	}{
		{"nil map", nil, 0},
		{"empty map", map[string]int{}, 0},
		{"single entry", map[string]int{"a": 6}, 6.0},
		{"multiple entries", map[string]int{"a": 2, "b": 4, "c": 6}, 4.0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := avgMapValues(tt.m)
			if math.Abs(got-tt.want) > 0.01 {
				t.Errorf("avgMapValues(%v) = %v, want %v", tt.m, got, tt.want)
			}
		})
	}
}

func TestFindMetric(t *testing.T) {
	metrics := []MetricThresholds{
		{Name: "complexity_avg", Weight: 0.25},
		{Name: "func_length_avg", Weight: 0.20},
	}

	t.Run("found", func(t *testing.T) {
		got := findMetric(metrics, "complexity_avg")
		if got == nil {
			t.Fatal("expected non-nil")
		}
		if got.Name != "complexity_avg" {
			t.Errorf("got name %q, want complexity_avg", got.Name)
		}
	})

	t.Run("not found", func(t *testing.T) {
		got := findMetric(metrics, "nonexistent")
		if got != nil {
			t.Errorf("expected nil, got %v", got)
		}
	})
}

// --- Score C1 tests (via Score method) ---

func makeHealthyC1() *types.AnalysisResult {
	return &types.AnalysisResult{
		Name:     "code-health",
		Category: "C1",
		Metrics: map[string]types.CategoryMetrics{
			"c1": &types.C1Metrics{
				CyclomaticComplexity: types.MetricSummary{Avg: 3.0, Max: 8},
				FunctionLength:       types.MetricSummary{Avg: 12.0, Max: 30},
				FileSize:             types.MetricSummary{Avg: 100.0, Max: 250},
				AfferentCoupling:     map[string]int{"pkg/a": 1, "pkg/b": 3},
				EfferentCoupling:     map[string]int{"pkg/a": 2},
				DuplicationRate:      2.0,
			},
		},
	}
}

// scoreCategory is a test helper that scores a single analysis result and returns the category score.
func scoreCategory(s *Scorer, ar *types.AnalysisResult) types.CategoryScore {
	result, _ := s.Score([]*types.AnalysisResult{ar})
	if len(result.Categories) == 0 {
		catCfg := s.Config.Categories[ar.Category]
		return types.CategoryScore{Name: ar.Category, Weight: catCfg.Weight}
	}
	return result.Categories[0]
}

func TestScoreC1_Healthy(t *testing.T) {
	s := &Scorer{Config: DefaultConfig()}
	ar := makeHealthyC1()
	got := scoreCategory(s, ar)

	if got.Name != "C1" {
		t.Errorf("name = %q, want C1", got.Name)
	}
	if got.Weight != 0.25 {
		t.Errorf("weight = %v, want 0.25", got.Weight)
	}
	if len(got.SubScores) != 8 {
		t.Fatalf("subscore count = %d, want 8", len(got.SubScores))
	}
	// With low complexity (3.0) and small files, the score should be high (>7)
	if got.Score < 7.0 {
		t.Errorf("healthy C1 score = %v, want > 7.0", got.Score)
	}

	// Verify all sub-scores are available
	for _, ss := range got.SubScores {
		if !ss.Available {
			t.Errorf("sub-score %q should be available", ss.MetricName)
		}
	}
}

func TestScoreC1_PoorCodebase(t *testing.T) {
	s := &Scorer{Config: DefaultConfig()}
	ar := &types.AnalysisResult{
		Name:     "code-health",
		Category: "C1",
		Metrics: map[string]types.CategoryMetrics{
			"c1": &types.C1Metrics{
				CyclomaticComplexity: types.MetricSummary{Avg: 25.0, Max: 60},
				FunctionLength:       types.MetricSummary{Avg: 70.0, Max: 200},
				FileSize:             types.MetricSummary{Avg: 600.0, Max: 1500},
				AfferentCoupling:     map[string]int{"a": 12, "b": 8},
				EfferentCoupling:     map[string]int{"a": 15, "b": 5},
				DuplicationRate:      20.0,
			},
		},
	}
	got := scoreCategory(s, ar)
	if got.Score > 4.0 {
		t.Errorf("poor C1 score = %v, want < 4.0", got.Score)
	}
}

// Coupling and import complexity are measured in Go only. Without Go they drop out of the
// average, and the other metrics share their weight.
func TestScore_NotMeasuredIsNotAvailable(t *testing.T) {
	c1 := &types.C1Metrics{
		CyclomaticComplexity: types.MetricSummary{Avg: 10},
		FunctionLength:       types.MetricSummary{Avg: 30},
		FileSize:             types.MetricSummary{Avg: 300, Max: 900},
		LargeFilePct:         15,
		DuplicationRate:      8,
		AfferentCoupling:     nil,
		EfferentCoupling:     map[string]int{},
	}
	c3 := &types.C3Metrics{
		MaxDirectoryDepth: 5,
		ModuleFanout:      types.MetricSummary{Avg: 6},
		CircularDeps:      [][]string{{"a", "b"}},
		ModuleCount:       20,
		DeadExports:       make([]types.DeadExport, 15),
	}
	tests := []struct {
		category string
		metrics  map[string]types.CategoryMetrics
		missing  []string
	}{
		{"C1", map[string]types.CategoryMetrics{"c1": c1}, []string{"afferent_coupling_avg", "efferent_coupling_avg"}},
		{"C3", map[string]types.CategoryMetrics{"c3": c3}, []string{"import_complexity_avg"}},
	}
	for _, tt := range tests {
		t.Run(tt.category, func(t *testing.T) {
			s := &Scorer{Config: DefaultConfig()}
			got := scoreCategory(s, &types.AnalysisResult{Category: tt.category, Metrics: tt.metrics})

			var missing []string
			var sum, weight float64
			for _, ss := range got.SubScores {
				if ss.Evidence == nil {
					t.Errorf("%s: evidence is nil, want an empty list", ss.MetricName)
				}
				if ss.Available {
					sum += ss.Score * ss.Weight
					weight += ss.Weight
					continue
				}
				missing = append(missing, ss.MetricName)
				if ss.Score != 0 || ss.RawValue != 0 || len(ss.Evidence) != 0 {
					t.Errorf("%s = %+v, want no value, score or evidence", ss.MetricName, ss)
				}
			}
			if !slices.Equal(missing, tt.missing) {
				t.Errorf("not available: %v, want %v", missing, tt.missing)
			}
			if want := sum / weight; math.Abs(got.Score-want) > 1e-9 {
				t.Errorf("category score = %v, want %v, the average of the measured metrics", got.Score, want)
			}
		})
	}
}

// A measured zero is a good value, not a missing one.
func TestScore_MeasuredZeroIsAvailable(t *testing.T) {
	s := &Scorer{Config: DefaultConfig()}
	for category, metrics := range map[string]map[string]types.CategoryMetrics{
		"C1": {"c1": &types.C1Metrics{AfferentCoupling: map[string]int{"app": 0}, EfferentCoupling: map[string]int{"app": 0}}},
		"C3": {"c3": &types.C3Metrics{ModuleCount: 1, ImportComplexity: &types.MetricSummary{}}},
	} {
		got := scoreCategory(s, &types.AnalysisResult{Category: category, Metrics: metrics})
		for _, ss := range got.SubScores {
			if !ss.Available || ss.RawValue != 0 {
				t.Errorf("%s = %+v, want 0 and available", ss.MetricName, ss)
			}
			if strings.Contains(ss.MetricName, "coupling") || ss.MetricName == "import_complexity_avg" {
				if ss.Score != ScoreExcellent {
					t.Errorf("%s scores %v, want %v", ss.MetricName, ss.Score, ScoreExcellent)
				}
			}
		}
	}
}

func TestScoreC1_InvalidMetricsType(t *testing.T) {
	s := &Scorer{Config: DefaultConfig()}
	ar := &types.AnalysisResult{
		Name:     "code-health",
		Category: "C1",
		Metrics:  map[string]types.CategoryMetrics{"c1": &badMetrics{}},
	}
	got := scoreCategory(s, ar)
	// Should return zero-value CategoryScore on type assertion failure
	if got.Score != 0 {
		t.Errorf("invalid metrics type score = %v, want 0", got.Score)
	}
}

func TestScoreC1_CouplingAverage(t *testing.T) {
	s := &Scorer{Config: DefaultConfig()}
	ar := &types.AnalysisResult{
		Name:     "code-health",
		Category: "C1",
		Metrics: map[string]types.CategoryMetrics{
			"c1": &types.C1Metrics{
				CyclomaticComplexity: types.MetricSummary{Avg: 5.0},
				FunctionLength:       types.MetricSummary{Avg: 15.0},
				FileSize:             types.MetricSummary{Avg: 150.0},
				AfferentCoupling:     map[string]int{"a": 2, "b": 4, "c": 6},
				EfferentCoupling:     map[string]int{"a": 3, "b": 9},
				DuplicationRate:      3.0,
			},
		},
	}
	got := scoreCategory(s, ar)

	for _, ss := range got.SubScores {
		if ss.MetricName == "afferent_coupling_avg" {
			// avg of {2,4,6} = 4.0
			if math.Abs(ss.RawValue-4.0) > 0.01 {
				t.Errorf("afferent_coupling_avg raw = %v, want 4.0", ss.RawValue)
			}
		}
		if ss.MetricName == "efferent_coupling_avg" {
			// avg of {3,9} = 6.0
			if math.Abs(ss.RawValue-6.0) > 0.01 {
				t.Errorf("efferent_coupling_avg raw = %v, want 6.0", ss.RawValue)
			}
		}
	}
}

// --- C1 file size penalty floor tests ---

func TestScoreC1_FileSizeFloor_Applied(t *testing.T) {
	s := &Scorer{Config: DefaultConfig()}
	// Even with excellent other metrics, 1030 avg LOC/file triggers the floor.
	// Without floor the score would be ~8.65; with floor it must be <= FileSizeFloorCap.
	ar := &types.AnalysisResult{
		Name:     "code-health",
		Category: "C1",
		Metrics: map[string]types.CategoryMetrics{
			"c1": &types.C1Metrics{
				CyclomaticComplexity: types.MetricSummary{Avg: 1.0},    // perfect
				FunctionLength:       types.MetricSummary{Avg: 3.0},    // perfect
				FileSize:             types.MetricSummary{Avg: 1030.0}, // critical: 1030 avg LOC/file
				AfferentCoupling:     map[string]int{},
				EfferentCoupling:     map[string]int{},
				DuplicationRate:      0.0,
			},
		},
	}
	got := scoreCategory(s, ar)
	if got.Score > FileSizeFloorCap {
		t.Errorf("C1 score with 1030 avg LOC/file = %v, want <= %v (file size floor cap)", got.Score, FileSizeFloorCap)
	}
}

func TestScoreC1_FileSizeFloor_NotApplied(t *testing.T) {
	s := &Scorer{Config: DefaultConfig()}
	// 400 avg LOC/file scores ~4.5 on file_size_avg, above FileSizeFloorThreshold (2.0).
	// The floor must not apply; C1 should exceed FileSizeFloorCap.
	ar := &types.AnalysisResult{
		Name:     "code-health",
		Category: "C1",
		Metrics: map[string]types.CategoryMetrics{
			"c1": &types.C1Metrics{
				CyclomaticComplexity: types.MetricSummary{Avg: 1.0},   // perfect
				FunctionLength:       types.MetricSummary{Avg: 3.0},   // perfect
				FileSize:             types.MetricSummary{Avg: 400.0}, // moderate: ~4.5 score
				AfferentCoupling:     map[string]int{},
				EfferentCoupling:     map[string]int{},
				DuplicationRate:      0.0,
			},
		},
	}
	got := scoreCategory(s, ar)
	if got.Score <= FileSizeFloorCap {
		t.Errorf("C1 score with 400 avg LOC/file = %v, want > %v (no floor applied)", got.Score, FileSizeFloorCap)
	}
}

// --- scoreC3 tests ---

func TestScoreC3_Healthy(t *testing.T) {
	s := &Scorer{Config: DefaultConfig()}
	ar := &types.AnalysisResult{
		Name:     "architecture",
		Category: "C3",
		Metrics: map[string]types.CategoryMetrics{
			"c3": &types.C3Metrics{
				MaxDirectoryDepth: 3,
				ModuleFanout:      types.MetricSummary{Avg: 2.5},
				CircularDeps:      nil,
				ModuleCount:       10,
				ImportComplexity:  &types.MetricSummary{Avg: 1.5},
				DeadExports:       nil,
			},
		},
	}
	got := scoreCategory(s, ar)
	if got.Name != "C3" {
		t.Errorf("name = %q, want C3", got.Name)
	}
	if got.Weight != 0.20 {
		t.Errorf("weight = %v, want 0.20", got.Weight)
	}
	if len(got.SubScores) != 5 {
		t.Fatalf("subscore count = %d, want 5", len(got.SubScores))
	}
	if got.Score < 7.0 {
		t.Errorf("healthy C3 score = %v, want > 7.0", got.Score)
	}
}

func TestScoreC3_PoorArchitecture(t *testing.T) {
	s := &Scorer{Config: DefaultConfig()}
	ar := &types.AnalysisResult{
		Name:     "architecture",
		Category: "C3",
		Metrics: map[string]types.CategoryMetrics{
			"c3": &types.C3Metrics{
				MaxDirectoryDepth: 8,
				ModuleFanout:      types.MetricSummary{Avg: 12.0},
				CircularDeps:      [][]string{{"a", "b"}, {"c", "d"}, {"e", "f"}, {"g", "h"}},
				ModuleCount:       20,
				ImportComplexity:  &types.MetricSummary{Avg: 7.0},
				DeadExports: []types.DeadExport{
					{Name: "a"}, {Name: "b"}, {Name: "c"}, {Name: "d"}, {Name: "e"},
					{Name: "f"}, {Name: "g"}, {Name: "h"}, {Name: "i"}, {Name: "j"},
					{Name: "k"}, {Name: "l"}, {Name: "m"}, {Name: "n"}, {Name: "o"},
					{Name: "p"}, {Name: "q"}, {Name: "r"}, {Name: "s"}, {Name: "t"},
					{Name: "u"}, {Name: "v"}, {Name: "w"}, {Name: "x"}, {Name: "y"},
					{Name: "z"}, {Name: "aa"}, {Name: "bb"}, {Name: "cc"}, {Name: "dd"},
					{Name: "ee"}, {Name: "ff"}, {Name: "gg"}, {Name: "hh"}, {Name: "ii"},
				},
			},
		},
	}
	got := scoreCategory(s, ar)
	if got.Score > 4.0 {
		t.Errorf("poor C3 score = %v, want < 4.0", got.Score)
	}
}

func TestScoreC3_MetricExtraction(t *testing.T) {
	s := &Scorer{Config: DefaultConfig()}
	ar := &types.AnalysisResult{
		Name:     "architecture",
		Category: "C3",
		Metrics: map[string]types.CategoryMetrics{
			"c3": &types.C3Metrics{
				MaxDirectoryDepth: 5,
				ModuleFanout:      types.MetricSummary{Avg: 4.0},
				CircularDeps:      [][]string{{"a", "b"}, {"c", "d"}},
				ModuleCount:       16,
				ImportComplexity:  &types.MetricSummary{Avg: 3.0},
				DeadExports:       []types.DeadExport{{Name: "x"}, {Name: "y"}, {Name: "z"}},
			},
		},
	}
	got := scoreCategory(s, ar)

	expected := map[string]float64{
		"max_dir_depth":         5.0,
		"module_fanout_avg":     4.0,
		"modules_in_cycles_pct": 25.0,
		"import_complexity_avg": 3.0,
		"dead_exports":          3.0,
	}

	for _, ss := range got.SubScores {
		want, ok := expected[ss.MetricName]
		if !ok {
			t.Errorf("unexpected metric %q", ss.MetricName)
			continue
		}
		if math.Abs(ss.RawValue-want) > 0.01 {
			t.Errorf("%s raw = %v, want %v", ss.MetricName, ss.RawValue, want)
		}
	}
}

// --- scoreC6 tests ---

func TestScoreC6_Healthy(t *testing.T) {
	s := &Scorer{Config: DefaultConfig()}
	ar := &types.AnalysisResult{
		Name:     "testing",
		Category: "C6",
		Metrics: map[string]types.CategoryMetrics{
			"c6": &types.C6Metrics{
				TestFileCount:    20,
				SourceFileCount:  25,
				TestToCodeRatio:  0.9,
				CoveragePercent:  75.0,
				TestIsolation:    85.0,
				AssertionDensity: types.MetricSummary{Avg: 3.5},
			},
		},
	}
	got := scoreCategory(s, ar)
	if got.Name != "C6" {
		t.Errorf("name = %q, want C6", got.Name)
	}
	if got.Weight != 0.15 {
		t.Errorf("weight = %v, want 0.15", got.Weight)
	}
	if len(got.SubScores) != 5 {
		t.Fatalf("subscore count = %d, want 5", len(got.SubScores))
	}
	if got.Score < 7.0 {
		t.Errorf("healthy C6 score = %v, want > 7.0", got.Score)
	}
	// All sub-scores should be available
	for _, ss := range got.SubScores {
		if !ss.Available {
			t.Errorf("sub-score %q should be available", ss.MetricName)
		}
	}
}

func TestScoreC6_MissingCoverage(t *testing.T) {
	s := &Scorer{Config: DefaultConfig()}
	ar := &types.AnalysisResult{
		Name:     "testing",
		Category: "C6",
		Metrics: map[string]types.CategoryMetrics{
			"c6": &types.C6Metrics{
				TestFileCount:    10,
				SourceFileCount:  20,
				TestToCodeRatio:  0.5,
				CoveragePercent:  -1, // unavailable
				TestIsolation:    60.0,
				AssertionDensity: types.MetricSummary{Avg: 2.0},
			},
		},
	}
	got := scoreCategory(s, ar)

	// Coverage sub-score should be marked unavailable
	for _, ss := range got.SubScores {
		if ss.MetricName == "coverage_percent" {
			if ss.Available {
				t.Error("coverage_percent should be Available=false when CoveragePercent == -1")
			}
		} else {
			if !ss.Available {
				t.Errorf("%q should be available", ss.MetricName)
			}
		}
	}

	// Score should still be valid (weight redistributed)
	if got.Score < 1.0 || got.Score > 10.0 {
		t.Errorf("score with missing coverage = %v, want between 1 and 10", got.Score)
	}
}

// Isolation and assertion density cannot be measured if nothing runs. They must
// not count as zero, as they do for a test file without assertions.
func TestScoreC6_OnlyTypeDefinitionTests(t *testing.T) {
	tests := []struct {
		name          string
		typeTestFiles int
		want          bool
	}{
		{"all tests are type definitions", 2, false},
		{"one test file runs", 1, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &Scorer{Config: DefaultConfig()}
			got := scoreCategory(s, &types.AnalysisResult{
				Category: "C6",
				Metrics: map[string]types.CategoryMetrics{
					"c6": &types.C6Metrics{
						TestFileCount:               2,
						TypeDefinitionTestFileCount: tt.typeTestFiles,
						SourceFileCount:             2,
						TestToCodeRatio:             0.5,
						CoveragePercent:             -1,
					},
				},
			})

			for _, ss := range got.SubScores {
				switch ss.MetricName {
				case "test_isolation", "assertion_density_avg":
					if ss.Available != tt.want {
						t.Errorf("%s available = %v, want %v", ss.MetricName, ss.Available, tt.want)
					}
				case "test_to_code_ratio", "test_file_ratio":
					if !ss.Available {
						t.Errorf("%s should be available", ss.MetricName)
					}
				}
			}
		})
	}
}

func TestScoreC6_ZeroSourceFiles(t *testing.T) {
	s := &Scorer{Config: DefaultConfig()}
	ar := &types.AnalysisResult{
		Name:     "testing",
		Category: "C6",
		Metrics: map[string]types.CategoryMetrics{
			"c6": &types.C6Metrics{
				TestFileCount:    0,
				SourceFileCount:  0,
				TestToCodeRatio:  0,
				CoveragePercent:  -1,
				TestIsolation:    0,
				AssertionDensity: types.MetricSummary{Avg: 0},
			},
		},
	}
	// Must not panic on zero division
	got := scoreCategory(s, ar)

	for _, ss := range got.SubScores {
		if ss.MetricName == "test_file_ratio" {
			if ss.RawValue != 0 {
				t.Errorf("test_file_ratio with 0 source files = %v, want 0", ss.RawValue)
			}
		}
	}
}

func TestScoreC6_TestFileRatio(t *testing.T) {
	s := &Scorer{Config: DefaultConfig()}
	ar := &types.AnalysisResult{
		Name:     "testing",
		Category: "C6",
		Metrics: map[string]types.CategoryMetrics{
			"c6": &types.C6Metrics{
				TestFileCount:    15,
				SourceFileCount:  20,
				TestToCodeRatio:  0.8,
				CoveragePercent:  70.0,
				TestIsolation:    80.0,
				AssertionDensity: types.MetricSummary{Avg: 3.0},
			},
		},
	}
	got := scoreCategory(s, ar)

	for _, ss := range got.SubScores {
		if ss.MetricName == "test_file_ratio" {
			// 15/20 = 0.75
			if math.Abs(ss.RawValue-0.75) > 0.01 {
				t.Errorf("test_file_ratio raw = %v, want 0.75", ss.RawValue)
			}
		}
	}
}

// --- scoreC2 tests ---

func TestScoreC2_GoMetrics(t *testing.T) {
	s := &Scorer{Config: DefaultConfig()}
	ar := &types.AnalysisResult{
		Name:     "semantic-explicitness",
		Category: "C2",
		Metrics: map[string]types.CategoryMetrics{
			"c2": &types.C2Metrics{
				Aggregate: &types.C2LanguageMetrics{
					TypeAnnotationCoverage: 100,
					NamingConsistency:      92,
					MagicNumberRatio:       3.5,
					TypeStrictness:         1,
					NullSafety:             65,
				},
			},
		},
	}
	got := scoreCategory(s, ar)

	if got.Name != "C2" {
		t.Errorf("name = %q, want C2", got.Name)
	}
	if got.Weight != 0.10 {
		t.Errorf("weight = %v, want 0.10", got.Weight)
	}
	if len(got.SubScores) != 5 {
		t.Fatalf("subscore count = %d, want 5", len(got.SubScores))
	}
	// TypeAnnotationCoverage=100 -> 10, NamingConsistency=92 -> ~7.4, MagicNumberRatio=3.5 -> ~8.7,
	// TypeStrictness=1 -> 10, NullSafety=65 -> ~7.0
	// Expected weighted average should be high
	if got.Score < 7.0 {
		t.Errorf("C2 score with good Go metrics = %v, want > 7.0", got.Score)
	}

	// Verify all sub-scores are available
	for _, ss := range got.SubScores {
		if !ss.Available {
			t.Errorf("sub-score %q should be available", ss.MetricName)
		}
	}
}

func TestScoreC2_NilAggregate(t *testing.T) {
	s := &Scorer{Config: DefaultConfig()}
	ar := &types.AnalysisResult{
		Name:     "semantic-explicitness",
		Category: "C2",
		Metrics: map[string]types.CategoryMetrics{
			"c2": &types.C2Metrics{
				Aggregate: nil,
			},
		},
	}
	got := scoreCategory(s, ar)
	if got.Score != 0 {
		t.Errorf("C2 score with nil aggregate = %v, want 0", got.Score)
	}
}

// --- Score (full round-trip) tests ---

func TestScore_FullRoundTrip(t *testing.T) {
	s := &Scorer{Config: DefaultConfig()}
	results := []*types.AnalysisResult{
		makeHealthyC1(),
		{
			Name:     "architecture",
			Category: "C3",
			Metrics: map[string]types.CategoryMetrics{
				"c3": &types.C3Metrics{
					MaxDirectoryDepth: 3,
					ModuleFanout:      types.MetricSummary{Avg: 2.0},
					CircularDeps:      nil,
					ModuleCount:       10,
					ImportComplexity:  &types.MetricSummary{Avg: 1.5},
					DeadExports:       nil,
				},
			},
		},
		{
			Name:     "testing",
			Category: "C6",
			Metrics: map[string]types.CategoryMetrics{
				"c6": &types.C6Metrics{
					TestFileCount:    20,
					SourceFileCount:  25,
					TestToCodeRatio:  0.8,
					CoveragePercent:  70.0,
					TestIsolation:    80.0,
					AssertionDensity: types.MetricSummary{Avg: 3.0},
				},
			},
		},
	}

	got, err := s.Score(results)
	if err != nil {
		t.Fatalf("Score() error: %v", err)
	}

	// Should have 3 category scores
	if len(got.Categories) != 3 {
		t.Fatalf("categories count = %d, want 3", len(got.Categories))
	}

	// Composite should be valid
	if got.Composite < 1.0 || got.Composite > 10.0 {
		t.Errorf("composite = %v, want between 1 and 10", got.Composite)
	}

	// Tier should be non-empty
	if got.Tier == "" {
		t.Error("tier should not be empty")
	}

	// With healthy metrics, should score well
	if got.Composite < 6.0 {
		t.Errorf("healthy composite = %v, want > 6.0", got.Composite)
	}

	// Verify category names
	names := map[string]bool{}
	for _, cat := range got.Categories {
		names[cat.Name] = true
	}
	for _, want := range []string{"C1", "C3", "C6"} {
		if !names[want] {
			t.Errorf("missing category %s", want)
		}
	}
}

func TestScore_EmptyResults(t *testing.T) {
	s := &Scorer{Config: DefaultConfig()}
	got, err := s.Score(nil)
	if err != nil {
		t.Fatalf("Score(nil) error: %v", err)
	}
	if len(got.Categories) != 0 {
		t.Errorf("categories count = %d, want 0", len(got.Categories))
	}
}

func TestScore_UnknownCategory(t *testing.T) {
	s := &Scorer{Config: DefaultConfig()}
	results := []*types.AnalysisResult{
		{Name: "unknown", Category: "C99", Metrics: map[string]types.CategoryMetrics{}},
	}
	// Unknown categories should be silently skipped
	got, err := s.Score(results)
	if err != nil {
		t.Fatalf("Score() error: %v", err)
	}
	if len(got.Categories) != 0 {
		t.Errorf("categories count = %d, want 0 (unknown skipped)", len(got.Categories))
	}
}

// --- extractC7 tests ---

func TestExtractC7_ReturnsAllMetrics(t *testing.T) {
	ar := &types.AnalysisResult{
		Metrics: map[string]types.CategoryMetrics{
			"c7": &types.C7Metrics{
				Available:                      true,
				OverallScore:                   75.0,
				TaskExecutionConsistency:       8,
				CodeBehaviorComprehension:      7,
				CrossFileNavigation:            6,
				IdentifierInterpretability:     7,
				DocumentationAccuracyDetection: 5,
			},
		},
	}

	rawValues, unavailable, _ := extractC7(ar)

	if unavailable != nil {
		t.Errorf("expected no unavailable metrics, got %v", unavailable)
	}

	expectedKeys := []string{
		"task_execution_consistency",
		"code_behavior_comprehension",
		"cross_file_navigation",
		"identifier_interpretability",
		"documentation_accuracy_detection",
	}

	for _, key := range expectedKeys {
		val, ok := rawValues[key]
		if !ok {
			t.Errorf("missing key %q in rawValues", key)
			continue
		}
		if val == 0 {
			t.Errorf("key %q has value 0, expected non-zero", key)
		}
	}

	// Verify specific values
	if rawValues["code_behavior_comprehension"] != 7.0 {
		t.Errorf("code_behavior_comprehension = %v, want 7.0", rawValues["code_behavior_comprehension"])
	}
	if rawValues["task_execution_consistency"] != 8.0 {
		t.Errorf("task_execution_consistency = %v, want 8.0", rawValues["task_execution_consistency"])
	}
	if rawValues["cross_file_navigation"] != 6.0 {
		t.Errorf("cross_file_navigation = %v, want 6.0", rawValues["cross_file_navigation"])
	}
	if rawValues["identifier_interpretability"] != 7.0 {
		t.Errorf("identifier_interpretability = %v, want 7.0", rawValues["identifier_interpretability"])
	}
	if rawValues["documentation_accuracy_detection"] != 5.0 {
		t.Errorf("documentation_accuracy_detection = %v, want 5.0", rawValues["documentation_accuracy_detection"])
	}

	// Verify count: exactly 5 keys
	if len(rawValues) != 5 {
		t.Errorf("expected 5 keys, got %d", len(rawValues))
	}
}

func TestExtractC7_UnavailableMarksAllMetrics(t *testing.T) {
	ar := &types.AnalysisResult{
		Metrics: map[string]types.CategoryMetrics{
			"c7": &types.C7Metrics{
				Available: false,
			},
		},
	}

	_, unavailable, _ := extractC7(ar)

	expectedUnavailable := []string{
		"task_execution_consistency",
		"code_behavior_comprehension",
		"cross_file_navigation",
		"identifier_interpretability",
		"documentation_accuracy_detection",
	}

	for _, key := range expectedUnavailable {
		if !unavailable[key] {
			t.Errorf("expected %q in unavailable set", key)
		}
	}

	// Verify count: exactly 5 unavailable
	if len(unavailable) != 5 {
		t.Errorf("expected 5 unavailable metrics, got %d", len(unavailable))
	}
}

func TestScoreC7_NonZeroSubScores(t *testing.T) {
	s := &Scorer{Config: DefaultConfig()}
	ar := &types.AnalysisResult{
		Name:     "agent-evaluation",
		Category: "C7",
		Metrics: map[string]types.CategoryMetrics{
			"c7": &types.C7Metrics{
				Available:                      true,
				OverallScore:                   75.0,
				TaskExecutionConsistency:       8,
				CodeBehaviorComprehension:      7,
				CrossFileNavigation:            6,
				IdentifierInterpretability:     7,
				DocumentationAccuracyDetection: 5,
			},
		},
	}
	got := scoreCategory(s, ar)

	if got.Name != "C7" {
		t.Errorf("name = %q, want C7", got.Name)
	}
	if got.Weight != 0.10 {
		t.Errorf("weight = %v, want 0.10", got.Weight)
	}
	if len(got.SubScores) != 5 {
		t.Fatalf("subscore count = %d, want 5", len(got.SubScores))
	}

	// All 5 MECE metrics should produce non-zero scores
	nonZero := 0
	for _, ss := range got.SubScores {
		if ss.Score > 0 {
			nonZero++
		}
	}
	if nonZero != 5 {
		t.Errorf("expected 5 non-zero sub-scores, got %d", nonZero)
	}

	// Category score should be non-zero (this was the original bug)
	if got.Score <= 0 {
		t.Errorf("C7 category score = %v, want > 0 (was the original bug)", got.Score)
	}

	// With values 5-8, score should be reasonable (not near zero or max)
	if got.Score < 4.0 || got.Score > 9.0 {
		t.Errorf("C7 score = %v, want between 4.0 and 9.0 for mid-range inputs", got.Score)
	}
}

// --- Evidence extraction tests ---

func TestExtractEvidence_AllCategories(t *testing.T) {
	tests := []struct {
		name     string
		category string
		ar       *types.AnalysisResult
		// metrics that should have non-empty evidence (file-level violations)
		nonEmptyMetrics []string
		// metrics that should have empty (but non-nil) evidence
		emptyMetrics []string
		// total expected metric keys in evidence map
		totalKeys int
	}{
		{
			name:     "C1 - Code Health with violations",
			category: "C1",
			ar: &types.AnalysisResult{
				Name:     "code-health",
				Category: "C1",
				Metrics: map[string]types.CategoryMetrics{
					"c1": &types.C1Metrics{
						CyclomaticComplexity: types.MetricSummary{Avg: 30.0, Max: 50, MaxEntity: "pkg/big.go"},
						FunctionLength:       types.MetricSummary{Avg: 100.0, Max: 300, MaxEntity: "pkg/big.go"},
						FileSize:             types.MetricSummary{Avg: 800.0, Max: 2000, MaxEntity: "pkg/huge.go"},
						LargeFilePct:         60.0,
						AfferentCoupling:     map[string]int{"pkg/core": 10, "pkg/util": 5},
						EfferentCoupling:     map[string]int{"pkg/core": 8, "pkg/db": 12},
						DuplicationRate:      15.0,
						DuplicatedBlocks: []types.DuplicateBlock{
							{FileA: "a.go", StartA: 10, EndA: 20, FileB: "b.go", StartB: 30, EndB: 40, LineCount: 10},
						},
						Functions: []types.FunctionMetric{
							{Name: "bigFunc", File: "pkg/big.go", Line: 1, Complexity: 30, LineCount: 100},
							{Name: "anotherFunc", File: "pkg/other.go", Line: 50, Complexity: 20, LineCount: 80},
						},
					},
				},
			},
			nonEmptyMetrics: []string{"complexity_avg", "func_length_avg", "file_size_avg", "max_file_size", "large_file_pct", "afferent_coupling_avg", "efferent_coupling_avg", "duplication_rate"},
			emptyMetrics:    []string{},
			totalKeys:       8,
		},
		{
			name:     "C2 - Semantic Explicitness with aggregate",
			category: "C2",
			ar: &types.AnalysisResult{
				Name:     "semantic-explicitness",
				Category: "C2",
				Metrics: map[string]types.CategoryMetrics{
					"c2": &types.C2Metrics{
						Aggregate: &types.C2LanguageMetrics{
							TypeAnnotationCoverage: 50.0,
							NamingConsistency:      60.0,
							MagicNumberRatio:       15.0,
							TypeStrictness:         0,
							NullSafety:             30.0,
						},
					},
				},
			},
			// C2 currently returns empty evidence for all metrics (no file-level detail)
			nonEmptyMetrics: []string{},
			emptyMetrics:    []string{"type_annotation_coverage", "naming_consistency", "magic_number_ratio", "type_strictness", "null_safety"},
			totalKeys:       5,
		},
		{
			name:     "C3 - Architecture with violations",
			category: "C3",
			ar: &types.AnalysisResult{
				Name:     "architecture",
				Category: "C3",
				Metrics: map[string]types.CategoryMetrics{
					"c3": &types.C3Metrics{
						MaxDirectoryDepth: 8,
						ModuleFanout:      types.MetricSummary{Avg: 10.0, Max: 25, MaxEntity: "pkg/hub"},
						CircularDeps:      [][]string{{"a", "b"}, {"c", "d"}},
						ModuleCount:       20,
						ImportComplexity:  &types.MetricSummary{Avg: 5.0, Max: 12, MaxEntity: "pkg/deep/nested"},
						DeadExports: []types.DeadExport{
							{Name: "UnusedFunc", File: "pkg/unused.go", Line: 10, Kind: "func"},
							{Name: "UnusedType", File: "pkg/unused.go", Line: 20, Kind: "type"},
						},
					},
				},
			},
			nonEmptyMetrics: []string{"module_fanout_avg", "modules_in_cycles_pct", "import_complexity_avg", "dead_exports"},
			emptyMetrics:    []string{"max_dir_depth"},
			totalKeys:       5,
		},
		{
			name:     "C4 - Documentation (binary metrics produce empty evidence)",
			category: "C4",
			ar: &types.AnalysisResult{
				Name:     "documentation",
				Category: "C4",
				Metrics: map[string]types.CategoryMetrics{
					"c4": &types.C4Metrics{
						ReadmeWordCount:     200,
						CommentDensity:      10.0,
						APIDocCoverage:      50.0,
						ChangelogPresent:    true,
						ExamplesPresent:     false,
						ContributingPresent: true,
						DiagramsPresent:     false,
					},
				},
			},
			// C4 has all empty evidence -- binary/count metrics, no file-level detail
			nonEmptyMetrics: []string{},
			emptyMetrics:    []string{"readme_word_count", "comment_density", "api_doc_coverage", "changelog_present", "examples_present", "contributing_present", "diagrams_present"},
			totalKeys:       7,
		},
		{
			name:     "C5 - Temporal Dynamics with hotspots",
			category: "C5",
			ar: &types.AnalysisResult{
				Name:     "temporal",
				Category: "C5",
				Metrics: map[string]types.CategoryMetrics{
					"c5": &types.C5Metrics{
						Available:            true,
						ChurnRate:            50.0,
						TemporalCouplingPct:  10.0,
						AuthorFragmentation:  3.0,
						CommitStability:      5.0,
						HotspotConcentration: 40.0,
						TopHotspots: []types.FileChurn{
							{Path: "pkg/hot.go", TotalChanges: 100, CommitCount: 50, AuthorCount: 5},
							{Path: "pkg/warm.go", TotalChanges: 60, CommitCount: 30, AuthorCount: 3},
						},
						CoupledPairs: []types.CoupledPair{
							{FileA: "pkg/a.go", FileB: "pkg/b.go", Coupling: 85.0, SharedCommits: 20},
						},
					},
				},
			},
			nonEmptyMetrics: []string{"churn_rate", "temporal_coupling_pct", "author_fragmentation", "hotspot_concentration"},
			emptyMetrics:    []string{"commit_stability"},
			totalKeys:       5,
		},
		{
			name:     "C6 - Testing with violations",
			category: "C6",
			ar: &types.AnalysisResult{
				Name:     "testing",
				Category: "C6",
				Metrics: map[string]types.CategoryMetrics{
					"c6": &types.C6Metrics{
						TestFileCount:    5,
						SourceFileCount:  20,
						TestToCodeRatio:  0.3,
						CoveragePercent:  30.0,
						TestIsolation:    50.0,
						AssertionDensity: types.MetricSummary{Avg: 1.0},
						TestFunctions: []types.TestFunctionMetric{
							{Name: "TestA", File: "pkg/a_test.go", Line: 10, AssertionCount: 0, HasExternalDep: true},
							{Name: "TestB", File: "pkg/b_test.go", Line: 20, AssertionCount: 1, HasExternalDep: false},
						},
					},
				},
			},
			nonEmptyMetrics: []string{"test_isolation", "assertion_density_avg"},
			emptyMetrics:    []string{"test_to_code_ratio", "coverage_percent", "test_file_ratio"},
			totalKeys:       5,
		},
		{
			name:     "C7 - Agent Evaluation (score-based, no file-level evidence)",
			category: "C7",
			ar: &types.AnalysisResult{
				Name:     "agent-evaluation",
				Category: "C7",
				Metrics: map[string]types.CategoryMetrics{
					"c7": &types.C7Metrics{
						Available:                      true,
						TaskExecutionConsistency:       7,
						CodeBehaviorComprehension:      6,
						CrossFileNavigation:            5,
						IdentifierInterpretability:     8,
						DocumentationAccuracyDetection: 4,
					},
				},
			},
			// C7 is score-based: all evidence arrays are present but empty
			nonEmptyMetrics: []string{},
			emptyMetrics:    []string{"task_execution_consistency", "code_behavior_comprehension", "cross_file_navigation", "identifier_interpretability", "documentation_accuracy_detection"},
			totalKeys:       5,
		},
	}

	extractors := map[string]metricExtractor{
		"C1": extractC1,
		"C2": extractC2,
		"C3": extractC3,
		"C4": extractC4,
		"C5": extractC5,
		"C6": extractC6,
		"C7": extractC7,
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			extractor := extractors[tt.category]
			_, _, evidence := extractor(tt.ar)

			// Evidence map must be non-nil
			if evidence == nil {
				t.Fatal("evidence map must not be nil")
			}

			// Verify total number of metric keys
			if len(evidence) != tt.totalKeys {
				t.Errorf("evidence map has %d keys, want %d; keys: %v", len(evidence), tt.totalKeys, evidenceKeys(evidence))
			}

			// Verify non-empty evidence metrics
			for _, metricKey := range tt.nonEmptyMetrics {
				items, ok := evidence[metricKey]
				if !ok {
					t.Errorf("evidence missing key %q", metricKey)
					continue
				}
				if items == nil {
					t.Errorf("evidence[%q] is nil, want non-nil slice", metricKey)
					continue
				}
				if len(items) == 0 {
					t.Errorf("evidence[%q] is empty, want non-empty for violated metric", metricKey)
					continue
				}
				// Validate each evidence item has required fields
				for i, item := range items {
					if item.FilePath == "" {
						t.Errorf("evidence[%q][%d].FilePath is empty", metricKey, i)
					}
					if item.Description == "" {
						t.Errorf("evidence[%q][%d].Description is empty", metricKey, i)
					}
				}
			}

			// Verify empty evidence metrics: non-nil but len == 0
			for _, metricKey := range tt.emptyMetrics {
				items, ok := evidence[metricKey]
				if !ok {
					t.Errorf("evidence missing key %q", metricKey)
					continue
				}
				if items == nil {
					t.Errorf("evidence[%q] is nil, want empty slice []EvidenceItem{}", metricKey)
					continue
				}
				if len(items) != 0 {
					t.Errorf("evidence[%q] has %d items, want 0 for metric without file-level violations", metricKey, len(items))
				}
			}
		})
	}
}

// evidenceKeys returns the keys of an evidence map for diagnostic output.
func evidenceKeys(evidence map[string][]types.EvidenceItem) []string {
	keys := make([]string, 0, len(evidence))
	for k := range evidence {
		keys = append(keys, k)
	}
	return keys
}

// --- Custom config test ---

func TestScoreC1_CustomConfig(t *testing.T) {
	// Create a config with very different C1 complexity breakpoints
	customCfg := DefaultConfig()
	// Replace complexity_avg breakpoints: now {1->1, 5->5, 10->10}
	// With default config, complexity 3.0 -> interpolates between (1,10) and (5,8) -> ~9.0
	// With custom config, complexity 3.0 -> interpolates between (1,1) and (5,5) -> 3.0
	c1 := customCfg.Categories["C1"]
	for i, m := range c1.Metrics {
		if m.Name == "complexity_avg" {
			c1.Metrics[i].Breakpoints = []Breakpoint{
				{Value: 1, Score: 1},
				{Value: 5, Score: 5},
				{Value: 10, Score: 10},
			}
			break
		}
	}
	customCfg.Categories["C1"] = c1

	defaultScorer := &Scorer{Config: DefaultConfig()}
	customScorer := &Scorer{Config: customCfg}

	ar := makeHealthyC1() // complexity avg = 3.0

	defaultResult := scoreCategory(defaultScorer, ar)
	customResult := scoreCategory(customScorer, ar)

	// Find the complexity sub-score in each
	var defaultComplexityScore, customComplexityScore float64
	for _, ss := range defaultResult.SubScores {
		if ss.MetricName == "complexity_avg" {
			defaultComplexityScore = ss.Score
		}
	}
	for _, ss := range customResult.SubScores {
		if ss.MetricName == "complexity_avg" {
			customComplexityScore = ss.Score
		}
	}

	// They must differ -- proves config wiring works
	if math.Abs(defaultComplexityScore-customComplexityScore) < 0.5 {
		t.Errorf("custom config should produce different complexity score: default=%v custom=%v",
			defaultComplexityScore, customComplexityScore)
	}

	// Overall category scores should also differ
	if math.Abs(defaultResult.Score-customResult.Score) < 0.1 {
		t.Errorf("custom config should produce different C1 score: default=%v custom=%v",
			defaultResult.Score, customResult.Score)
	}
}

// --- C5 Staleness Factor tests ---

func TestC5StalenessFactor_NoThreshold(t *testing.T) {
	// Repos under 18 months should have factor 1.0 (no penalty)
	for _, months := range []float64{0, 6, 12, 17, 18} {
		got := c5StalenessFactor(months)
		if got != 1.0 {
			t.Errorf("c5StalenessFactor(%v) = %v, want 1.0", months, got)
		}
	}
}

func TestC5StalenessFactor_Progressive(t *testing.T) {
	// After 18 months, factor should progressively decrease
	prev := 1.0
	for _, months := range []float64{24, 36, 60, 72, 120} {
		got := c5StalenessFactor(months)
		if got >= prev {
			t.Errorf("c5StalenessFactor(%v) = %v, should be less than %v", months, got, prev)
		}
		if got <= 0 {
			t.Errorf("c5StalenessFactor(%v) = %v, should be positive", months, got)
		}
		prev = got
	}
}

func TestC5StalenessFactor_ExtremeAge(t *testing.T) {
	// Very old repos should have factor near 0.10 (clamped at last breakpoint)
	got := c5StalenessFactor(200)
	if got != 0.10 {
		t.Errorf("c5StalenessFactor(200) = %v, want 0.10 (clamped)", got)
	}
}

func TestScoreMetrics_MultiplierConvention(t *testing.T) {
	// Verify that _multiplier in rawValues is applied as a post-hoc multiplier
	catConfig := CategoryConfig{
		Name:   "Test",
		Weight: 1.0,
		Metrics: []MetricThresholds{
			{
				Name:   "metric_a",
				Weight: 1.0,
				Breakpoints: []Breakpoint{
					{Value: 0, Score: 10},
					{Value: 100, Score: 1},
				},
			},
		},
	}

	rawValues := map[string]float64{
		"metric_a": 0, // raw value 0 → score 10
	}
	evidence := map[string][]types.EvidenceItem{}

	// Without multiplier: score should be 10
	_, scoreNoMult := scoreMetrics(catConfig, rawValues, nil, evidence)
	if math.Abs(scoreNoMult-10.0) > 0.01 {
		t.Errorf("score without multiplier = %v, want 10.0", scoreNoMult)
	}

	// With multiplier 0.5: score should be 5
	rawWithMult := map[string]float64{
		"metric_a":    0,
		"_multiplier": 0.5,
	}
	_, scoreWithMult := scoreMetrics(catConfig, rawWithMult, nil, evidence)
	if math.Abs(scoreWithMult-5.0) > 0.01 {
		t.Errorf("score with multiplier 0.5 = %v, want 5.0", scoreWithMult)
	}

	// With multiplier 1.0: should NOT apply (only applies when < 1.0)
	rawMult1 := map[string]float64{
		"metric_a":    0,
		"_multiplier": 1.0,
	}
	_, scoreMult1 := scoreMetrics(catConfig, rawMult1, nil, evidence)
	if math.Abs(scoreMult1-10.0) > 0.01 {
		t.Errorf("score with multiplier 1.0 = %v, want 10.0 (no change)", scoreMult1)
	}
}

func TestC5Score_StalenessReducesScore(t *testing.T) {
	// End-to-end: a stale C5 result should score lower than a fresh one
	s := &Scorer{Config: DefaultConfig()}

	freshC5 := &types.AnalysisResult{
		Name:     "temporal",
		Category: "C5",
		Metrics: map[string]types.CategoryMetrics{
			"c5": &types.C5Metrics{
				Available:            true,
				ChurnRate:            80,
				TemporalCouplingPct:  5,
				AuthorFragmentation:  1.5,
				CommitStability:      14,
				HotspotConcentration: 40,
				RepoStalenessMonths:  3, // fresh repo
			},
		},
	}

	staleC5 := &types.AnalysisResult{
		Name:     "temporal",
		Category: "C5",
		Metrics: map[string]types.CategoryMetrics{
			"c5": &types.C5Metrics{
				Available:            true,
				ChurnRate:            80,
				TemporalCouplingPct:  5,
				AuthorFragmentation:  1.5,
				CommitStability:      14,
				HotspotConcentration: 40,
				RepoStalenessMonths:  120, // 10 years old
			},
		},
	}

	freshResult, err := s.Score([]*types.AnalysisResult{freshC5})
	if err != nil {
		t.Fatalf("Score(fresh) error: %v", err)
	}
	staleResult, err := s.Score([]*types.AnalysisResult{staleC5})
	if err != nil {
		t.Fatalf("Score(stale) error: %v", err)
	}

	freshScore := freshResult.Categories[0].Score
	staleScore := staleResult.Categories[0].Score

	if staleScore >= freshScore {
		t.Errorf("stale C5 score (%v) should be less than fresh (%v)", staleScore, freshScore)
	}

	// 10-year-old repo should score very low (factor ~0.10)
	if staleScore > 3.0 {
		t.Errorf("10-year stale C5 score = %v, want < 3.0", staleScore)
	}

	// Fresh repo should be unaffected (factor 1.0)
	if freshScore < 5.0 {
		t.Errorf("fresh C5 score = %v, want > 5.0", freshScore)
	}
}

// cycleShare scores C3 for a project with this many modules in one group, and returns the
// metric modules_in_cycles_pct.
func cycleShare(t *testing.T, inCycles, modules int) types.SubScore {
	t.Helper()
	m := &types.C3Metrics{ModuleCount: modules}
	if inCycles > 0 {
		m.CircularDeps = [][]string{make([]string, inCycles)}
	}
	s := &Scorer{Config: DefaultConfig()}
	got := scoreCategory(s, &types.AnalysisResult{Category: "C3", Metrics: map[string]types.CategoryMetrics{"c3": m}})
	for _, ss := range got.SubScores {
		if ss.MetricName == "modules_in_cycles_pct" {
			return ss
		}
	}
	t.Fatal("C3 has no metric modules_in_cycles_pct")
	return types.SubScore{}
}

// TestScoreC3_ModulesInCycles holds the table in the v4 section of
// .specs/research/benchmark_scoring_calibration.md with the scores of its column "Share of
// modules in cycles".
func TestScoreC3_ModulesInCycles(t *testing.T) {
	for _, tt := range []struct {
		repo              string
		inCycles, modules int
		pct, score        float64
	}{
		{"VLMEvalKit", 146, 166, 88.0, 1.0},
		{"superjson", 6, 12, 50.0, 1.0},
		{"kysely", 68, 316, 21.5, 1.4},
		{"tqdm", 2, 45, 4.4, 8.2},
		{"rich", 53, 127, 41.7, 1.0},
		{"fast-check", 9, 361, 2.5, 9.0},
		{"typer", 8, 350, 2.3, 9.1},
		{"date-fns", 2, 1263, 0.2, 9.9},
		{"no cycles", 0, 5, 0, 10},
	} {
		got := cycleShare(t, tt.inCycles, tt.modules)
		if !got.Available || math.Abs(got.RawValue-tt.pct) > 0.05 || math.Abs(got.Score-tt.score) > 0.05 {
			t.Errorf("%s: %+v, want %v%% with score %v", tt.repo, got, tt.pct, tt.score)
		}
	}

	if got := cycleShare(t, 0, 0); got.Available || got.Score != 0 || got.Evidence == nil || len(got.Evidence) != 0 {
		t.Errorf("without modules: %+v, want not available and an empty list as evidence", got)
	}
}

func TestDescribeCycleGroup(t *testing.T) {
	members := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"}
	tests := []struct {
		name  string
		group []string
		want  string
	}{
		{"small group is listed in full", members[:2], "2 of 40 modules depend on each other: a, b"},
		{"limit itself is listed in full", members[:10], "10 of 40 modules depend on each other: a, b, c, d, e, f, g, h, i, j"},
		{"large group is cut", members, "12 of 40 modules depend on each other: a, b, c, d, e, f, g, h, i, j and 2 more"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := describeCycleGroup(tt.group, 40); got != tt.want {
				t.Errorf("describeCycleGroup() = %q, want %q", got, tt.want)
			}
		})
	}
}
