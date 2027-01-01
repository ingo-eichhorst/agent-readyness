package config

import (
	"strings"
	"testing"
)

// With several bad weights the message names the same one in every run.
func TestValidate_NamesTheFirstBadWeight(t *testing.T) {
	cfg := &ProjectConfig{Scoring: scoringOverrides{Weights: map[string]float64{"C3": -1, "C1": -1, "C2": -1}}}
	for range 50 {
		err := cfg.Validate()
		if err == nil || !strings.Contains(err.Error(), `"C1"`) {
			t.Fatalf("Validate() = %v, want an error about C1", err)
		}
	}
}
