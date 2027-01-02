package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/internal/scoring"
)

func TestLoadProjectConfig_ValidYml(t *testing.T) {
	tmpDir := t.TempDir()

	content := `version: 1
scoring:
  weights:
    C1: 0.30
    C2: 0.20
  threshold: 7.0
languages:
  - go
  - python
`
	if err := os.WriteFile(filepath.Join(tmpDir, ".arsrc.yml"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadProjectConfig(tmpDir, "")
	if err != nil {
		t.Fatalf("LoadProjectConfig() error: %v", err)
	}

	if cfg == nil {
		t.Fatal("expected non-nil config")
	}

	if cfg.Version != 1 {
		t.Errorf("Version = %d, want 1", cfg.Version)
	}

	if cfg.Scoring.Weights["C1"] != 0.30 {
		t.Errorf("C1 weight = %v, want 0.30", cfg.Scoring.Weights["C1"])
	}

	if cfg.Scoring.Threshold != 7.0 {
		t.Errorf("Threshold = %v, want 7.0", cfg.Scoring.Threshold)
	}

	if len(cfg.Languages) != 2 {
		t.Errorf("Languages count = %d, want 2", len(cfg.Languages))
	}
}

func TestLoadProjectConfig_MissingFile(t *testing.T) {
	tmpDir := t.TempDir()

	cfg, err := LoadProjectConfig(tmpDir, "")
	if err != nil {
		t.Fatalf("LoadProjectConfig() error: %v", err)
	}
	if cfg != nil {
		t.Errorf("expected nil config for missing file, got %+v", cfg)
	}
}

func TestLoadProjectConfig_InvalidWeight(t *testing.T) {
	tmpDir := t.TempDir()

	content := `version: 1
scoring:
  weights:
    C1: -0.5
`
	if err := os.WriteFile(filepath.Join(tmpDir, ".arsrc.yml"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	_, err := LoadProjectConfig(tmpDir, "")
	if err == nil {
		t.Fatal("expected error for negative weight")
	}
}

// These weights make the composite score NaN or infinite, which JSON cannot hold.
func TestLoadProjectConfig_WeightWithoutFiniteScore(t *testing.T) {
	for _, weight := range []string{".nan", ".inf", "-.inf", "1e308"} {
		t.Run(weight, func(t *testing.T) {
			tmpDir := t.TempDir()
			content := "version: 1\nscoring:\n  weights:\n    C1: " + weight + "\n"
			if err := os.WriteFile(filepath.Join(tmpDir, ".arsrc.yml"), []byte(content), 0644); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadProjectConfig(tmpDir, ""); err == nil || !strings.Contains(err.Error(), `"C1"`) {
				t.Errorf("LoadProjectConfig() = %v, want an error about C1", err)
			}
		})
	}
}

func TestLoadProjectConfig_InvalidVersion(t *testing.T) {
	tmpDir := t.TempDir()

	content := `version: 99
`
	if err := os.WriteFile(filepath.Join(tmpDir, ".arsrc.yml"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	_, err := LoadProjectConfig(tmpDir, "")
	if err == nil {
		t.Fatal("expected error for unsupported version")
	}
}

func TestLoadProjectConfig_ExplicitPath(t *testing.T) {
	tmpDir := t.TempDir()

	content := `version: 1
scoring:
  weights:
    C6: 0.40
`
	customPath := filepath.Join(tmpDir, "custom-config.yml")
	if err := os.WriteFile(customPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadProjectConfig(tmpDir, customPath)
	if err != nil {
		t.Fatalf("LoadProjectConfig() error: %v", err)
	}

	if cfg.Scoring.Weights["C6"] != 0.40 {
		t.Errorf("C6 weight = %v, want 0.40", cfg.Scoring.Weights["C6"])
	}
}

func TestProjectConfig_ApplyToScoringConfig(t *testing.T) {
	sc := scoring.DefaultConfig()

	pc := &ProjectConfig{
		Version: 1,
		Scoring: scoringOverrides{
			Weights: map[string]float64{
				"C1": 0.50,
				"C3": 0.30,
			},
		},
	}

	pc.ApplyToScoringConfig(sc)

	if sc.Categories["C1"].Weight != 0.50 {
		t.Errorf("C1 weight = %v, want 0.50", sc.Categories["C1"].Weight)
	}
	if sc.Categories["C3"].Weight != 0.30 {
		t.Errorf("C3 weight = %v, want 0.30", sc.Categories["C3"].Weight)
	}
	// C6 should remain at default
	if sc.Categories["C6"].Weight != 0.15 {
		t.Errorf("C6 weight = %v, want 0.15 (default)", sc.Categories["C6"].Weight)
	}
}

func TestProjectConfig_YamlExtension(t *testing.T) {
	tmpDir := t.TempDir()

	content := `version: 1
scoring:
  threshold: 5.0
`
	if err := os.WriteFile(filepath.Join(tmpDir, ".arsrc.yaml"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadProjectConfig(tmpDir, "")
	if err != nil {
		t.Fatalf("LoadProjectConfig() error: %v", err)
	}

	if cfg == nil {
		t.Fatal("expected non-nil config for .arsrc.yaml")
	}

	if cfg.Scoring.Threshold != 5.0 {
		t.Errorf("Threshold = %v, want 5.0", cfg.Scoring.Threshold)
	}
}

func TestValidate_NegativeThreshold(t *testing.T) {
	cfg := &ProjectConfig{
		Version: 1,
		Scoring: scoringOverrides{
			Threshold: -1.0,
		},
	}

	if err := cfg.Validate(); err == nil {
		t.Error("expected error for negative threshold")
	}
}

// The file belongs to the scanned repository. Its text and the path of the repository must
// not steer the terminal or fake a line.
func TestLoadProjectConfig_PrintableErrors(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a\x1b[2J\nComposite 10")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Skipf("this file system does not allow the name: %v", err)
	}
	const shownDir = "a\uFFFD[2J\uFFFDComposite 10"
	for content, want := range map[string]string{
		"version: \"\\e[2J\\nx\"\n":   "parse project config |: yaml: unmarshal errors:\n  line 1: cannot unmarshal !!str `\uFFFD[2J\uFFFDx` into int",
		"version: 99\n":               "invalid project config |: unsupported config version 99",
		"architecture: {layer: []}\n": "invalid project config |: yaml: unmarshal errors:\n  line 1: field layer not found",
	} {
		file := filepath.Join(dir, ".arsrc.yml")
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := LoadProjectConfig(dir, "")
		want = strings.Replace(want, "|", strings.Replace(file, filepath.Base(dir), shownDir, 1), 1)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want %q", err, want)
		}
	}

	_, err := LoadProjectConfig(dir, filepath.Join(dir, "gone.yml"))
	if err == nil || strings.Count(err.Error(), shownDir) != 2 || strings.ContainsAny(err.Error(), "\x1b\n") {
		t.Errorf("error = %q, want the path in it printable", err)
	}
}

// The entries below never had an effect, so the file still loads. But nobody should go on
// believing that they have one, or that circular_deps is a metric.
func TestProjectConfig_Warnings(t *testing.T) {
	const (
		noEffect = `ARS does not apply the block "metrics", so its entries change nothing`
		renamed  = `"circular_deps" is now "modules_in_cycles_pct", the share of modules in cycles in percent and no longer a count`
		weights  = renamed + `. "scoring.weights" takes only categories such as C3, so the entry has no effect under either name`
	)
	for content, want := range map[string][]string{
		"version: 1\n":       nil,
		"metrics:\n":         nil,
		"metrics: {}\n":      nil,
		"metrics: {x: }\n":   {noEffect},
		"metrics: {x: {}}\n": {noEffect},
		"metrics:\n  complexity_avg: {threshold: 5}\n  modules_in_cycles_pct: {enabled: true}\n": {noEffect},
		"metrics:\n  circular_deps: {enabled: false}\n  dead_exports: {enabled: false}\n":        {noEffect + ". " + renamed},
		"scoring:\n  weights: {C3: 0.3}\n":                                                       nil,
		"scoring:\n  weights: {circular_deps: 0.5, C3: 0.3}\n":                                   {weights},
		"metrics: {circular_deps: }\nscoring: {weights: {circular_deps: 0.5}}\n":                 {noEffect + ". " + renamed, weights},
	} {
		file := filepath.Join(t.TempDir(), ".arsrc.yml")
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		cfg, err := LoadProjectConfig("", file)
		if err != nil {
			t.Fatalf("LoadProjectConfig: %v", err)
		}
		if got := cfg.Warnings(); !slices.Equal(got, want) {
			t.Errorf("%q: warnings = %q, want %q", content, got, want)
		}
	}
}
