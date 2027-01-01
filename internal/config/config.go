// Package config handles .arsrc.yml project-level configuration.
package config

import (
	"fmt"
	"iter"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"gopkg.in/yaml.v3"

	"github.com/ingo-eichhorst/agent-readyness/internal/mmi"
	"github.com/ingo-eichhorst/agent-readyness/internal/scoring"
	"github.com/ingo-eichhorst/agent-readyness/internal/termtext"
)

// maxWeight is far above any sensible weight. Near the limit of float64 the product of
// weight and score becomes infinite, and the composite score with it.
const maxWeight = 1e100

// ProjectConfig represents the .arsrc.yml configuration file.
type ProjectConfig struct {
	Version   int                        `yaml:"version"`
	Scoring   scoringOverrides           `yaml:"scoring"`
	Languages []string                   `yaml:"languages"`
	Metrics   map[string]metricOverrides `yaml:"metrics"`

	// Architecture is the intended architecture from the `architecture` block. It is nil
	// if there is none. Package mmi reads the block, see LoadProjectConfig.
	Architecture *mmi.Model `yaml:"-"`
}

// scoringOverrides contains weight and threshold overrides.
type scoringOverrides struct {
	Weights   map[string]float64 `yaml:"weights"`
	Threshold float64            `yaml:"threshold"`
}

// metricOverrides allows per-metric customization.
type metricOverrides struct {
	Enabled   *bool   `yaml:"enabled"`
	Threshold float64 `yaml:"threshold"`
}

// LoadProjectConfig loads project configuration from .arsrc.yml or .arsrc.yaml.
// If explicitPath is provided (from --config flag), that file is loaded.
// Otherwise, looks for .arsrc.yml then .arsrc.yaml in dir.
// Returns nil (no error) if no config file is found.
func LoadProjectConfig(dir string, explicitPath string) (*ProjectConfig, error) {
	var configPath string

	if explicitPath != "" {
		configPath = explicitPath
	} else {
		// Look for .arsrc.yml then .arsrc.yaml
		ymlPath := filepath.Join(dir, ".arsrc.yml")
		yamlPath := filepath.Join(dir, ".arsrc.yaml")

		if _, err := os.Stat(ymlPath); err == nil {
			configPath = ymlPath
		} else if _, err := os.Stat(yamlPath); err == nil {
			configPath = yamlPath
		} else {
			return nil, nil // No config found, use defaults
		}
	}

	shownPath := termtext.Name(configPath)
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("read project config %s: %s", shownPath, termtext.Name(err.Error()))
	}

	cfg := &ProjectConfig{}
	// Unknown keys are ignored here, so that no existing file stops working.
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse project config %s: %w", shownPath, termtext.YAMLError(err))
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid project config %s: %w", shownPath, err)
	}

	// Unknown keys in the `architecture` block are an error.
	if cfg.Architecture, err = mmi.ReadModel(data); err != nil {
		return nil, fmt.Errorf("invalid project config %s: %w", shownPath, err)
	}

	return cfg, nil
}

// Validate checks that the ProjectConfig values are valid.
func (c *ProjectConfig) Validate() error {
	if c.Version != 0 && c.Version != 1 {
		return fmt.Errorf("unsupported config version %d (expected 1)", c.Version)
	}

	// Validate weights are in range. The condition is also false for NaN, which YAML can
	// write as .nan. With several bad ones, name the same one every time.
	for _, name := range slices.Sorted(maps.Keys(c.Scoring.Weights)) {
		weight := c.Scoring.Weights[name]
		if !(weight >= 0 && weight <= maxWeight) {
			return fmt.Errorf("weight for %q must be a number from 0 to %g, got %g", name, maxWeight, weight)
		}
	}

	// Validate threshold is non-negative
	if c.Scoring.Threshold < 0 {
		return fmt.Errorf("threshold must be >= 0, got %f", c.Scoring.Threshold)
	}

	return nil
}

// RenamedMetrics returns a message for each entry that names a metric by its old name. ARS
// reads the block "metrics" but does not apply it, and "weights" is for categories, so such
// an entry never changed a score. That is why it does not end the scan.
func (c *ProjectConfig) RenamedMetrics() []string {
	var messages []string
	report := func(names iter.Seq[string], reason string) {
		for _, name := range slices.Sorted(names) {
			if renamed := scoring.RenamedMetric(name); renamed != "" {
				messages = append(messages, fmt.Sprintf("%s. %s, so the entry has no effect under either name", renamed, reason))
			}
		}
	}
	report(maps.Keys(c.Metrics), `ARS does not apply the block "metrics"`)
	report(maps.Keys(c.Scoring.Weights), `"scoring.weights" takes only categories such as C3`)
	return messages
}

// ApplyToScoringConfig applies project config overrides to a ScoringConfig.
func (c *ProjectConfig) ApplyToScoringConfig(sc *scoring.ScoringConfig) {
	if c == nil || sc == nil {
		return
	}

	// Override category weights
	for catName, weight := range c.Scoring.Weights {
		if cat, ok := sc.Categories[catName]; ok {
			cat.Weight = weight
			sc.Categories[catName] = cat
		}
	}
}
