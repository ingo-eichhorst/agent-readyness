package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/ingo-eichhorst/agent-readyness/internal/termtext"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
	"github.com/ingo-eichhorst/agent-readyness/pkg/version"
)

var verbose bool

var rootCmd = &cobra.Command{
	Use:     "ars",
	Short:   "Agent Readiness Score - analyze Go codebases for AI agent compatibility",
	Long:    "ARS analyzes Go codebases and produces a composite score measuring how well\nthe repository supports AI agent workflows. It evaluates code health,\narchitectural navigability, and testing infrastructure.",
	Version: version.Version,
}

func init() {
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "enable verbose output")
	rootCmd.SilenceErrors = true
}

// Execute runs the root command and exits with a non-zero code on error.
func Execute() {
	if code := reportError(os.Stderr, rootCmd.Execute()); code != 0 {
		os.Exit(code)
	}
}

// reportError prints err to w and returns the process exit code for it.
// rootCmd silences cobra's own printing, so this is the only place an error
// reaches the user. ExitError carries its own code; everything else is 1.
func reportError(w io.Writer, err error) int {
	if err == nil {
		return 0
	}
	fmt.Fprintf(w, "Error: %s\n", termtext.Lines(err.Error()))
	var exitErr *types.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.Code
	}
	return 1
}
