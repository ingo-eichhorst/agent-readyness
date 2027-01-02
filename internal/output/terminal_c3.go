package output

import (
	"fmt"
	"io"

	"github.com/fatih/color"

	"github.com/ingo-eichhorst/agent-readyness/internal/termtext"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// C3 metric color thresholds.
const (
	c3DirDepthGreen     = 4
	c3DirDepthYellow    = 7
	c3FanoutGreen       = 5.0
	c3FanoutYellow      = 10.0
	c3InCyclesGreen     = 5.0  // percent, scores 8
	c3InCyclesYellow    = 10.0 // percent, scores 6
	c3DeadExportsGreen  = 5
	c3DeadExportsYellow = 20
)

func renderC3(w io.Writer, ar *types.AnalysisResult, verbose bool) {
	bold := color.New(color.Bold)

	raw, ok := ar.Metrics["c3"]
	if !ok {
		return
	}
	m, ok := raw.(*types.C3Metrics)
	if !ok {
		return
	}

	fmt.Fprintln(w)
	bold.Fprintln(w, "C3: Architecture")
	fmt.Fprintln(w, "────────────────────────────────────────")

	dd := colorForInt(m.MaxDirectoryDepth, c3DirDepthGreen, c3DirDepthYellow)
	dd.Fprintf(w, "  Max directory depth: %d\n", m.MaxDirectoryDepth)
	fmt.Fprintf(w, "  Avg directory depth: %.1f\n", m.AvgDirectoryDepth)

	if m.Unavailable["module_fanout_avg"] {
		fmt.Fprintln(w, "  Avg module fanout:   n/a (no source files)")
	} else {
		fo := colorForFloat(m.ModuleFanout.Avg, c3FanoutGreen, c3FanoutYellow)
		fo.Fprintf(w, "  Avg module fanout:   %.1f\n", m.ModuleFanout.Avg)
	}

	if inCycles, pct, ok := m.ModulesInCycles(); ok {
		cc := colorForFloat(pct, c3InCyclesGreen, c3InCyclesYellow)
		cc.Fprintf(w, "  Modules in cycles:   %.1f%% (%d of %d)\n", pct, inCycles, m.ModuleCount)
	} else {
		fmt.Fprintln(w, "  Modules in cycles:   n/a")
	}

	deadCount := len(m.DeadExports)
	dc := colorForInt(deadCount, c3DeadExportsGreen, c3DeadExportsYellow)
	dc.Fprintf(w, "  Dead exports:        %d\n", deadCount)

	// Verbose: coupling details + dead exports
	if verbose {
		if len(m.CircularDeps) > 0 {
			fmt.Fprintln(w)
			bold.Fprintln(w, "  Circular dependencies:")
			for i, group := range m.CircularDeps {
				fmt.Fprintf(w, "    %d. %s\n", i+1, formatCycleGroup(group))
			}
		}

		if deadCount > 0 {
			fmt.Fprintln(w)
			bold.Fprintln(w, "  Dead exports:")
			for _, de := range m.DeadExports {
				fmt.Fprintf(w, "    %s %s.%s  (%s:%d)\n",
					de.Kind, termtext.Name(de.Package), termtext.Name(de.Name), termtext.Name(de.File), de.Line)
			}
		}
	}
}
