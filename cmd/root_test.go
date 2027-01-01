package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

func TestRootCommandHasExpectedSubcommands(t *testing.T) {
	found := false
	for _, c := range rootCmd.Commands() {
		if c.Name() == "scan" {
			found = true
			break
		}
	}
	if !found {
		t.Error("root command should have 'scan' subcommand")
	}
}

func TestRootCommandMetadata(t *testing.T) {
	if rootCmd.Use != "ars" {
		t.Errorf("expected Use='ars', got %q", rootCmd.Use)
	}
	if rootCmd.Short == "" {
		t.Error("root command should have a short description")
	}
	if rootCmd.Version == "" {
		t.Error("root command should have a version set")
	}
}

func TestVerboseFlag(t *testing.T) {
	f := rootCmd.PersistentFlags().Lookup("verbose")
	if f == nil {
		t.Fatal("verbose flag not registered")
	}
	if f.Shorthand != "v" {
		t.Errorf("verbose shorthand should be 'v', got %q", f.Shorthand)
	}
	if f.DefValue != "false" {
		t.Errorf("verbose default should be 'false', got %q", f.DefValue)
	}
}

func TestSilenceErrors(t *testing.T) {
	if !rootCmd.SilenceErrors {
		t.Error("root command should have SilenceErrors=true")
	}
}

func TestExecute_HelpDoesNotPanic(t *testing.T) {
	// Execute with --help to exercise the Execute path without os.Exit
	rootCmd.SetArgs([]string{"--help"})
	rootCmd.SetOut(&bytes.Buffer{})
	rootCmd.SetErr(&bytes.Buffer{})
	// rootCmd.Execute() returns nil for --help; we just ensure no panic
	_ = rootCmd.Execute()
}

// rootCmd sets SilenceErrors, so cobra prints nothing itself. Whatever run
// does not print, the user never sees.
func TestReportError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantCode int
		wantOut  string
	}{
		{
			name:     "success prints nothing",
			err:      nil,
			wantCode: 0,
			wantOut:  "",
		},
		{
			name:     "plain error",
			err:      errors.New("directory not found: /nope"),
			wantCode: 1,
			wantOut:  "Error: directory not found: /nope\n",
		},
		{
			name:     "threshold keeps its exit code",
			err:      &types.ExitError{Code: 2, Message: "Score 5.5 is below threshold 8.0"},
			wantCode: 2,
			wantOut:  "Error: Score 5.5 is below threshold 8.0\n",
		},
		{
			name:     "wrapped exit error keeps its exit code",
			err:      fmt.Errorf("scan: %w", &types.ExitError{Code: 2, Message: "too low"}),
			wantCode: 2,
			wantOut:  "Error: scan: too low\n",
		},
		{
			name:     "the suggestion of cobra for a mistyped command",
			err:      errors.New("unknown command \"scann\" for \"ars\"\n\nDid you mean this?\n\tscan\n"),
			wantCode: 1,
			wantOut:  "Error: unknown command \"scann\" for \"ars\"\n\nDid you mean this?\n    scan\n\n",
		},
		{
			name:     "control characters are replaced, lines and spaces stay",
			err:      errors.New("no project in: b\x1b[2J  ü\u202e\nSupported: Go"),
			wantCode: 1,
			wantOut:  "Error: no project in: b\uFFFD[2J  ü\uFFFD\nSupported: Go\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stderr bytes.Buffer
			if got := reportError(&stderr, tt.err); got != tt.wantCode {
				t.Errorf("exit code = %d, want %d", got, tt.wantCode)
			}
			if got := stderr.String(); got != tt.wantOut {
				t.Errorf("stderr = %q, want %q", got, tt.wantOut)
			}
		})
	}
}
