package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadConfig(t *testing.T, content string) (*ProjectConfig, error) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".arsrc.yml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return LoadProjectConfig(dir, "")
}

func TestLoadProjectConfig_Architecture(t *testing.T) {
	cfg, err := loadConfig(t, `version: 1
scoring:
  weights: {C1: 0.3}
architecture:
  layers:
    - {name: all, match: ["/**"]}
`)
	if err != nil {
		t.Fatalf("LoadProjectConfig: %v", err)
	}
	if cfg.Architecture == nil || cfg.Scoring.Weights["C1"] != 0.3 {
		t.Errorf("got %+v, want an architecture and the weight", cfg)
	}
}

// Unknown keys are an error in the architecture block only. Files that ARS has accepted so
// far must keep working, with or without the block.
func TestLoadProjectConfig_UnknownKeys(t *testing.T) {
	const old = "version: 1\nllm: {enabled: true}\nscoring: {weights: {C1: 0.3}, tiers: [1, 2]}\nnotes: {a: 1, a: !!int x}\n"
	cfg, err := loadConfig(t, old)
	if err != nil || cfg.Architecture != nil {
		t.Errorf("without the block: %+v, %v, want no architecture and no error", cfg, err)
	}
	if cfg, err = loadConfig(t, old+"architecture: {ignore_cycles: []}\n"); err != nil || cfg.Architecture == nil {
		t.Errorf("with the block: %+v, %v, want an architecture", cfg, err)
	}
	_, err = loadConfig(t, old+"architecture: {layer: []}\n")
	if err == nil || !strings.Contains(err.Error(), ".arsrc.yml: yaml: unmarshal errors:\n  line 5: field layer not found") {
		t.Errorf("error = %v, want the unknown key with its line", err)
	}
}
