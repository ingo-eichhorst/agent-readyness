package cmd

import (
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/internal/agent"
)

func TestLLMStatusText(t *testing.T) {
	found := agent.CLIStatus{Available: true, Version: "2.1"}
	missing := agent.CLIStatus{InstallHint: "install it"}
	const disabled = "LLM features disabled (--no-llm flag)\n"

	tests := []struct {
		name    string
		noLLM   bool
		cli     agent.CLIStatus
		verbose bool
		want    string
	}{
		{"no-llm with a CLI", true, found, true, disabled},
		{"no-llm says the same without a CLI", true, missing, true, disabled},
		{"CLI found", false, found, false, "Claude CLI detected (2.1) - LLM features enabled\n"},
		{"CLI missing", false, missing, false, "Claude CLI not found - LLM features disabled\n"},
		{"CLI missing, verbose", false, missing, true, "Claude CLI not found - LLM features disabled\n  install it\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := llmStatusText(tt.noLLM, tt.cli, tt.verbose); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
